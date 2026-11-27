package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestContentBlocksImageAndFile(t *testing.T) {
	img := ContentBlocks("look", []Attachment{{Name: "a.png", Mime: "image/png", Data: "aGVsbG8="}})
	if len(img) != 2 {
		t.Fatalf("len=%d", len(img))
	}
	second := img[1].(map[string]any)
	if second["type"] != "image" || second["mimeType"] != "image/png" {
		t.Fatalf("block=%#v", second)
	}
	file := ContentBlocks("", []Attachment{{Name: "n.txt", Mime: "text/plain", Data: "aGk="}})
	block := file[0].(map[string]any)
	if block["type"] != "text" || !strings.Contains(block["text"].(string), "hi") {
		t.Fatalf("file block=%#v", block)
	}
}

func TestAgentProcHandshakeAndPrompt(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-agent")
	body := `#!/usr/bin/env python3
import json, sys
for line in sys.stdin:
    line=line.strip()
    if not line:
        continue
    msg=json.loads(line)
    method=msg.get("method")
    i=msg.get("id")
    if method=="initialize":
        print(json.dumps({"jsonrpc":"2.0","id":i,"result":{"protocolVersion":1}}), flush=True)
    elif method=="authenticate":
        print(json.dumps({"jsonrpc":"2.0","id":i,"result":{}}), flush=True)
    elif method=="session/new":
        print(json.dumps({"jsonrpc":"2.0","id":i,"result":{"sessionId":"abc"}}), flush=True)
    elif method=="session/prompt":
        print(json.dumps({"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"abc","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"OK-AF"}}}}), flush=True)
        print(json.dumps({"jsonrpc":"2.0","id":i,"result":{"stopReason":"end_turn"}}), flush=True)
    elif method=="session/cancel":
        print(json.dumps({"jsonrpc":"2.0","id":i,"result":{}}), flush=True)
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := StartAgent(script, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	var got string
	p.OnUpdate = func(u SessionUpdate) { got += u.Text }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sid, err := p.Handshake(ctx, dir, "ask")
	if err != nil {
		t.Fatal(err)
	}
	if sid != "abc" {
		t.Fatalf("sid=%s", sid)
	}
	if err := p.Prompt(ctx, sid, "hi"); err != nil {
		t.Fatal(err)
	}
	if got != "OK-AF" {
		t.Fatalf("got %q", got)
	}
}

func TestAgentProcResumeSkipsReplay(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-agent")
	body := `#!/usr/bin/env python3
import json, sys
for line in sys.stdin:
    line=line.strip()
    if not line:
        continue
    msg=json.loads(line)
    method=msg.get("method")
    i=msg.get("id")
    if method=="initialize":
        print(json.dumps({"jsonrpc":"2.0","id":i,"result":{"protocolVersion":1}}), flush=True)
    elif method=="authenticate":
        print(json.dumps({"jsonrpc":"2.0","id":i,"result":{}}), flush=True)
    elif method=="session/load":
        print(json.dumps({"jsonrpc":"2.0","method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"REPLAY"}}}}), flush=True)
        print(json.dumps({"jsonrpc":"2.0","id":i,"result":{"sessionId":msg["params"]["sessionId"]}}), flush=True)
    elif method=="session/prompt":
        print(json.dumps({"jsonrpc":"2.0","method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"NEXT"}}}}), flush=True)
        print(json.dumps({"jsonrpc":"2.0","id":i,"result":{"stopReason":"end_turn"}}), flush=True)
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := StartAgent(script, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	var got string
	p.OnUpdate = func(u SessionUpdate) { got += u.Text }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sid, err := p.Resume(ctx, "sess-old", dir)
	if err != nil {
		t.Fatal(err)
	}
	if sid != "sess-old" {
		t.Fatalf("sid=%s", sid)
	}
	if err := p.Prompt(ctx, sid, "continue"); err != nil {
		t.Fatal(err)
	}
	if got != "NEXT" {
		t.Fatalf("got %q", got)
	}
}
