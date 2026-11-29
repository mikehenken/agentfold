package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenChildSession(t *testing.T) {
	root := t.TempDir()
	acp := t.TempDir()
	t.Setenv("AGENTFOLD_CHATS", root)
	t.Setenv("AGENTFOLD_ACP", acp)
	child := "11111111-1111-1111-1111-111111111111"
	dir := filepath.Join(root, "ws", child)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"isSubagent":true,"hasConversation":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `
import json, sqlite3, sys
path, agent, parent = sys.argv[1:]
con = sqlite3.connect(path)
con.execute("create table meta (key text, value text)")
payload = json.dumps({
    "agentId": agent,
    "name": "New Agent",
    "subagentInfo": {"parentAgentId": parent, "typeName": "generalPurpose", "toolCallId": "call-1"},
})
con.execute("insert into meta values ('0', ?)", (payload.encode().hex(),))
con.commit()
`
	db := filepath.Join(dir, "store.db")
	if out, err := exec.Command("python3", "-c", script, db, child, "parent-acp").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	kids := childrenOf("parent-acp")
	if len(kids) != 1 || kids[0].ID != child || kids[0].Type != "generalPurpose" {
		t.Fatalf("%+v", kids)
	}
	store := NewSessionStore()
	parent := &Session{ID: "local-parent", AcpSessionID: "parent-acp", Cwd: filepath.Join(root, "project")}
	store.putNew(parent)
	if !childOf(parent, child) {
		t.Fatal("not linked")
	}
	got, err := ensureChildSession(store, parent, child)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != child || got.Cwd != parent.Cwd || got.AcpSessionID != child {
		t.Fatalf("%+v", got)
	}
	again, err := ensureChildSession(store, parent, child)
	if err != nil || again.ID != child {
		t.Fatal(err)
	}
}

func TestAttachChildrenFromEvents(t *testing.T) {
	t.Setenv("AGENTFOLD_CHATS", t.TempDir())
	sess := &Session{
		ID:           "local",
		AcpSessionID: "no-such-parent",
		Events: []TranscriptEvent{
			{Type: "activity", Kind: "subagent", ToolID: "call-a\nfc_a", Text: "Fix the crash", Status: "completed"},
			{Type: "activity", Kind: "subagent", ToolID: "call-b", Text: "Read the logs", Status: "in_progress"},
			{Type: "activity", Kind: "execute", Text: "ls"},
		},
	}
	attachChildren(sess)
	if len(sess.Children) != 2 {
		t.Fatalf("%+v", sess.Children)
	}
	if sess.Children[0].ID != "" || sess.Children[0].Title != "Fix the crash" || sess.Children[0].Type != "completed" {
		t.Fatalf("first %+v", sess.Children[0])
	}
	if sess.Children[1].ID != "" || sess.Children[1].Title != "Read the logs" || sess.Children[1].Type != "in_progress" {
		t.Fatalf("second %+v", sess.Children[1])
	}
}

func TestAttachChildrenDedupesDiskMatch(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AGENTFOLD_CHATS", root)
	child := "22222222-2222-2222-2222-222222222222"
	dir := filepath.Join(root, "ws", child)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"isSubagent":true,"hasConversation":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `
import json, sqlite3, sys
path, agent, parent = sys.argv[1:]
con = sqlite3.connect(path)
con.execute("create table meta (key text, value text)")
payload = json.dumps({
    "agentId": agent,
    "name": "Fix the crash",
    "subagentInfo": {"parentAgentId": parent, "typeName": "generalPurpose", "toolCallId": "call-1"},
})
con.execute("insert into meta values ('0', ?)", (payload.encode().hex(),))
con.commit()
`
	db := filepath.Join(dir, "store.db")
	if out, err := exec.Command("python3", "-c", script, db, child, "parent-acp").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	sess := &Session{
		ID:           "local",
		AcpSessionID: "parent-acp",
		Events: []TranscriptEvent{
			{Type: "activity", Kind: "subagent", ToolID: "call-1\nfc_extra", Text: "Fix the crash", Status: "completed"},
			{Type: "activity", Kind: "subagent", ToolID: "call-2", Text: "Only in the transcript", Status: "in_progress"},
		},
	}
	attachChildren(sess)
	if len(sess.Children) != 2 {
		t.Fatalf("%+v", sess.Children)
	}
	if sess.Children[0].ID != child {
		t.Fatalf("disk child %+v", sess.Children[0])
	}
	if sess.Children[1].ID != "" || sess.Children[1].Title != "Only in the transcript" {
		t.Fatalf("event child %+v", sess.Children[1])
	}
	if sess.Events[0].ChildSession != child {
		t.Fatalf("event was not linked: %+v", sess.Events[0])
	}
}

func TestAttachChildrenNewestFirst(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AGENTFOLD_CHATS", root)
	older := "33333333-3333-3333-3333-333333333333"
	newer := "44444444-4444-4444-4444-444444444444"
	olderAt := int64(1_700_000_000_000)
	newerAt := int64(1_700_000_005_000)
	writeSubagent(t, root, older, "parent-acp", "Older task", "call-old", olderAt)
	writeSubagent(t, root, newer, "parent-acp", "Newer task", "call-new", newerAt)
	sess := &Session{
		ID:           "local",
		AcpSessionID: "parent-acp",
		Events: []TranscriptEvent{
			{Type: "activity", Kind: "subagent", ToolID: "call-missing", Text: "No clock", Status: "in_progress"},
		},
	}
	attachChildren(sess)
	if len(sess.Children) != 3 {
		t.Fatalf("%+v", sess.Children)
	}
	if sess.Children[0].ID != newer || !sess.Children[0].UpdatedAt.Equal(time.UnixMilli(newerAt)) {
		t.Fatalf("newest %+v", sess.Children[0])
	}
	if sess.Children[1].ID != older || !sess.Children[1].UpdatedAt.Equal(time.UnixMilli(olderAt)) {
		t.Fatalf("older %+v", sess.Children[1])
	}
	if !sess.Children[0].UpdatedAt.After(sess.Children[1].UpdatedAt) {
		t.Fatalf("order %+v then %+v", sess.Children[0].UpdatedAt, sess.Children[1].UpdatedAt)
	}
	if sess.Children[2].Title != "No clock" || !sess.Children[2].UpdatedAt.IsZero() {
		t.Fatalf("missing time %+v", sess.Children[2])
	}
	timed, err := json.Marshal(sess.Children[0])
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		UpdatedAt time.Time `json:"updatedAt"`
	}
	if err := json.Unmarshal(timed, &parsed); err != nil {
		t.Fatal(err)
	}
	if !parsed.UpdatedAt.Equal(time.UnixMilli(newerAt)) {
		t.Fatalf("updatedAt %s", timed)
	}
	missing, err := json.Marshal(sess.Children[2])
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(missing, &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["updatedAt"]; ok {
		t.Fatalf("unknown time should be omitted: %s", missing)
	}
}

func writeSubagent(t *testing.T, root, id, parent, name, tool string, updatedAtMs int64) {
	t.Helper()
	dir := filepath.Join(root, "ws", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta, err := json.Marshal(map[string]any{
		"isSubagent":      true,
		"hasConversation": true,
		"updatedAtMs":     updatedAtMs,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), meta, 0o644); err != nil {
		t.Fatal(err)
	}
	script := `
import json, sqlite3, sys
path, agent, parent, name, tool = sys.argv[1:]
con = sqlite3.connect(path)
con.execute("create table meta (key text, value text)")
payload = json.dumps({
    "agentId": agent,
    "name": name,
    "subagentInfo": {"parentAgentId": parent, "typeName": "generalPurpose", "toolCallId": tool},
})
con.execute("insert into meta values ('0', ?)", (payload.encode().hex(),))
con.commit()
`
	db := filepath.Join(dir, "store.db")
	if out, err := exec.Command("python3", "-c", script, db, id, parent, name, tool).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
}
