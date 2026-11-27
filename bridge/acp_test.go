package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEncodeRequestIncrementsID(t *testing.T) {
	c := NewAcpCodec()
	b1, id1 := c.EncodeRequest("initialize", map[string]any{"protocolVersion": 1})
	b2, id2 := c.EncodeRequest("authenticate", map[string]any{"methodId": "cursor_login"})
	if id1 != 1 || id2 != 2 {
		t.Fatalf("ids = %d,%d want 1,2", id1, id2)
	}
	if !strings.HasSuffix(string(b1), "\n") || !strings.HasSuffix(string(b2), "\n") {
		t.Fatal("messages must be newline-delimited")
	}
	var msg map[string]any
	if err := json.Unmarshal(b1[:len(b1)-1], &msg); err != nil {
		t.Fatal(err)
	}
	if msg["method"] != "initialize" || msg["jsonrpc"] != "2.0" {
		t.Fatalf("bad envelope: %#v", msg)
	}
}

func TestParseSessionUpdate(t *testing.T) {
	line := `{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s1","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"hi"}}}}`
	msg, err := ParseAcpLine([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	if msg.Method != "session/update" {
		t.Fatalf("method=%s", msg.Method)
	}
	u, err := ParseSessionUpdate(msg)
	if err != nil {
		t.Fatal(err)
	}
	if u.SessionID != "s1" || u.Kind != "agent_message_chunk" || u.Text != "hi" {
		t.Fatalf("update=%#v", u)
	}
}

func TestParseToolCallFileDiff(t *testing.T) {
	line := `{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s1","update":{"sessionUpdate":"tool_call_update","toolCallId":"c1","title":"Edit AppState.kt","kind":"edit","status":"completed","content":[{"type":"diff","path":"app/AppState.kt","oldText":"fun a() {}\n","newText":"fun a() {}\nfun b() {}\n"}]}}}`
	msg, err := ParseAcpLine([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	u, err := ParseSessionUpdate(msg)
	if err != nil {
		t.Fatal(err)
	}
	if u.ToolID != "c1" || len(u.Edits) != 1 {
		t.Fatalf("update=%#v", u)
	}
	ed := u.Edits[0]
	if ed.Path != "app/AppState.kt" || ed.Status != "modified" || ed.Added != 1 {
		t.Fatalf("edit=%#v", ed)
	}
}

func TestParseShellToolCall(t *testing.T) {
	line := `{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s1","update":{"sessionUpdate":"tool_call","toolCallId":"sh1","title":"` + "`ls -la`" + `","kind":"execute","status":"pending","rawInput":{"command":"ls -la"}}}}`
	msg, err := ParseAcpLine([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	u, err := ParseSessionUpdate(msg)
	if err != nil {
		t.Fatal(err)
	}
	if u.Kind != "tool_call" || u.ToolKind != "execute" || u.Status != "pending" || u.Command != "ls -la" || u.ToolID != "sh1" {
		t.Fatalf("update=%#v", u)
	}
}

func TestParseShellOutput(t *testing.T) {
	line := `{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s1","update":{"sessionUpdate":"tool_call_update","toolCallId":"sh1","status":"completed","kind":"execute","rawOutput":{"exitCode":0,"stdout":"a.kt\n","stderr":""}}}}`
	msg, err := ParseAcpLine([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	u, err := ParseSessionUpdate(msg)
	if err != nil {
		t.Fatal(err)
	}
	if u.Status != "completed" || u.Output != "a.kt\n" || u.ToolID != "sh1" {
		t.Fatalf("update=%#v", u)
	}
}

func TestParseTodoUpdate(t *testing.T) {
	line := `{"jsonrpc":"2.0","method":"cursor/update_todos","params":{"toolCallId":"t1","merge":true,"todos":[{"id":"1","content":"Fix cards","status":"in_progress"},{"id":"2","content":"Install","status":"pending"}]}}`
	msg, err := ParseAcpLine([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	u, err := ParseTodoUpdate(msg)
	if err != nil {
		t.Fatal(err)
	}
	if u.Kind != "todo" || u.ToolID != "t1" || !u.MergeTodos || len(u.Todos) != 2 || u.Todos[0].Status != "in_progress" {
		t.Fatalf("update=%#v", u)
	}
}

func TestNewFileDiffIsAllAdds(t *testing.T) {
	ed := BuildFileEdit("c1", "Notes.kt", "", "fun x() {}\nfun y() {}\n")
	if ed.Status != "added" || ed.Added != 2 || ed.Removed != 0 {
		t.Fatalf("edit=%#v", ed)
	}
	if len(ed.Lines) != 2 || ed.Lines[0].Kind != "add" {
		t.Fatalf("lines=%#v", ed.Lines)
	}
}

func TestParseAskQuestion(t *testing.T) {
	raw := []byte(`{"jsonrpc":"2.0","id":3,"method":"cursor/ask_question","params":{"title":"Pick one","questions":[{"id":"q1","prompt":"Ship?","allowMultiple":false,"options":[{"id":"yes","label":"Yes"},{"id":"no","label":"No"}]}]}}`)
	msg, err := ParseAcpLine(raw)
	if err != nil {
		t.Fatal(err)
	}
	p, rpc, err := ParseClientRequest(msg)
	if err != nil || rpc != 3 || p.Method != "ask_question" || p.Questions[0].Options[1].Label != "No" {
		t.Fatalf("rpc=%d prompt=%#v err=%v", rpc, p, err)
	}
	p.Outcome = "answered"
	p.Answers = []AskAnswer{{QuestionID: "q1", SelectedOptionIDs: []string{"yes"}}}
	res := PromptResult(p, "")
	out := res["outcome"].(map[string]any)
	if out["outcome"] != "answered" {
		t.Fatalf("result=%#v", res)
	}
}

func TestParseCreatePlan(t *testing.T) {
	raw := []byte(`{"jsonrpc":"2.0","id":4,"method":"cursor/create_plan","params":{"name":"Ship","overview":"Do it","plan":"1. Go","todos":[{"id":"t","content":"Go","status":"pending"}]}}`)
	msg, err := ParseAcpLine(raw)
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := ParseClientRequest(msg)
	if err != nil || p.Name != "Ship" || p.Plan != "1. Go" || len(p.Todos) != 1 {
		t.Fatalf("prompt=%#v err=%v", p, err)
	}
}

func TestParseTaskAsSubagent(t *testing.T) {
	start := `{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s1","update":{"sessionUpdate":"tool_call","toolCallId":"t1","title":"Task: Read the logs","kind":"other","status":"in_progress","rawInput":{"_toolName":"task","prompt":"Read the logs","description":"Read the logs","subagentType":"generalPurpose"}}}}`
	msg, err := ParseAcpLine([]byte(start))
	if err != nil {
		t.Fatal(err)
	}
	u, err := ParseSessionUpdate(msg)
	if err != nil {
		t.Fatal(err)
	}
	if u.ToolKind != "subagent" || u.Text != "Read the logs" || u.Command != "Read the logs" || u.ToolID != "t1" || u.ChildSession != "" {
		t.Fatalf("start=%#v", u)
	}
	follow := `{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s1","update":{"sessionUpdate":"tool_call_update","toolCallId":"t1","kind":"other","status":"completed","rawOutput":{"durationMs":12,"isBackground":false}}}}`
	msg, err = ParseAcpLine([]byte(follow))
	if err != nil {
		t.Fatal(err)
	}
	u, err = ParseSessionUpdate(msg)
	if err != nil {
		t.Fatal(err)
	}
	if u.ToolKind != "subagent" || u.Status != "completed" || u.ToolID != "t1" {
		t.Fatalf("follow=%#v", u)
	}
}

func TestParseCustomTaskNotice(t *testing.T) {
	raw := []byte(`{"jsonrpc":"2.0","id":3,"method":"cursor/task","params":{"toolCallId":"t1","description":"Read the logs","prompt":"Read the logs","subagentType":{"custom":"generalPurpose"}}}`)
	msg, err := ParseAcpLine(raw)
	if err != nil {
		t.Fatal(err)
	}
	u, err := ParseExtensionNotice(msg)
	if err != nil || u.Kind != "task" || u.ToolKind != "subagent" || u.Text != "Read the logs" || u.Command != "Read the logs" {
		t.Fatalf("update=%#v err=%v", u, err)
	}
	plain := []byte(`{"jsonrpc":"2.0","id":4,"method":"cursor/task","params":{"toolCallId":"t2","description":"","prompt":"Look around","subagentType":"explore"}}`)
	msg, err = ParseAcpLine(plain)
	if err != nil {
		t.Fatal(err)
	}
	u, err = ParseExtensionNotice(msg)
	if err != nil || u.Text != "explore" || u.ToolKind != "subagent" {
		t.Fatalf("plain=%#v err=%v", u, err)
	}
}

func TestParseSubagentSpawnUsesToolCallID(t *testing.T) {
	raw := []byte(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s1","update":{"sessionUpdate":"subagent_spawned","subagentSessionId":"agent-1.1","name":"generalPurpose","task":"Read the logs","_meta":{"cursor":{"toolCallId":"t1","agentId":"agent-1"}}}}}`)
	msg, err := ParseAcpLine(raw)
	if err != nil {
		t.Fatal(err)
	}
	u, err := ParseSessionUpdate(msg)
	if err != nil {
		t.Fatal(err)
	}
	if u.Kind != "subagent_spawned" || u.ToolID != "t1" || u.ChildSession != "" || u.Command != "Read the logs" || u.Status != "in_progress" {
		t.Fatalf("spawn=%#v", u)
	}
}

func TestParseImageNotice(t *testing.T) {
	raw := []byte(`{"jsonrpc":"2.0","id":5,"method":"cursor/generate_image","params":{"toolCallId":"g1","description":"A cat","filePath":"/tmp/cat.png"}}`)
	msg, err := ParseAcpLine(raw)
	if err != nil {
		t.Fatal(err)
	}
	u, err := ParseExtensionNotice(msg)
	if err != nil || u.Kind != "image" || u.Command != "/tmp/cat.png" || u.Status != "completed" {
		t.Fatalf("update=%#v err=%v", u, err)
	}
}

func TestParsePermissionOptions(t *testing.T) {
	raw := []byte(`{"jsonrpc":"2.0","id":9,"method":"session/request_permission","params":{"toolCall":{"title":"Which approach?"},"options":[{"optionId":"a","name":"Ship it"},{"optionId":"__ask_question_skip__","name":"Skip"}]}}`)
	msg, err := ParseAcpLine(raw)
	if err != nil {
		t.Fatal(err)
	}
	summary, options, id := ParsePermission(msg)
	if id != 9 || summary != "Which approach?" || len(options) != 2 || options[0].ID != "a" || options[1].Name != "Skip" {
		t.Fatalf("summary=%q id=%d options=%#v", summary, id, options)
	}
}

func TestPermissionResponseShape(t *testing.T) {
	c := NewAcpCodec()
	b := c.EncodeResponse(7, PermissionResult("allow-once"))
	var msg map[string]any
	if err := json.Unmarshal(b[:len(b)-1], &msg); err != nil {
		t.Fatal(err)
	}
	res := msg["result"].(map[string]any)
	out := res["outcome"].(map[string]any)
	if out["outcome"] != "selected" || out["optionId"] != "allow-once" {
		t.Fatalf("result=%#v", res)
	}
}
