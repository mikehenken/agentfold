package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestEnvPairsAcceptsAMapOrAList(t *testing.T) {
	pairs := envPairs(json.RawMessage(`{"TOKEN":"secret-value"}`))
	if len(pairs) != 1 || pairs[0].Name != "TOKEN" || pairs[0].Value != "secret-value" {
		t.Fatalf("map parse = %#v", pairs)
	}
	listed := envPairs(json.RawMessage(`[{"name":"A","value":"B"}]`))
	if len(listed) != 1 || listed[0].Name != "A" || listed[0].Value != "B" {
		t.Fatalf("list parse = %#v", listed)
	}
	if got := envPairs(nil); len(got) != 0 {
		t.Fatalf("empty = %#v", got)
	}
	if got := envPairs(json.RawMessage(`"nope"`)); len(got) != 0 {
		t.Fatalf("invalid = %#v", got)
	}
}

func TestMcpStatusLabel(t *testing.T) {
	cases := map[string]string{
		"ready":                   "Ready",
		"requires authentication": "Needs login",
		"requires_authentication": "Needs login",
		"disabled":                "Disabled",
		"unapproved":              "Not approved",
		"":                        "Checking connection",
		"custom":                  "custom",
	}
	for in, want := range cases {
		if got := mcpStatusLabel(in); got != want {
			t.Errorf("mcpStatusLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSortStrings(t *testing.T) {
	in := []string{"zeta", "alpha", "mu"}
	sortStrings(in)
	want := []string{"alpha", "mu", "zeta"}
	for i := range want {
		if in[i] != want[i] {
			t.Fatalf("sorted = %#v", in)
		}
	}
}

func TestTodoStatusAcceptsNamesAndCodes(t *testing.T) {
	if got := todoStatus(nil); got != "pending" {
		t.Fatalf("empty = %s", got)
	}
	if got := todoStatus(json.RawMessage(`"completed"`)); got != "completed" {
		t.Fatalf("name = %s", got)
	}
	if got := todoStatus(json.RawMessage(`"nope"`)); got != "pending" {
		t.Fatalf("unknown name = %s", got)
	}
	if got := todoStatus(json.RawMessage(`2`)); got != "in_progress" {
		t.Fatalf("code = %s", got)
	}
	if got := todoStatus(json.RawMessage(`9`)); got != "pending" {
		t.Fatalf("unknown code = %s", got)
	}
}

func TestTodosRunStatus(t *testing.T) {
	if got := todosRunStatus(nil); got != "pending" {
		t.Fatalf("empty = %s", got)
	}
	running := []TodoItem{{Status: "completed"}, {Status: "in_progress"}}
	if got := todosRunStatus(running); got != "in_progress" {
		t.Fatalf("running = %s", got)
	}
	done := []TodoItem{{Status: "completed"}, {Status: "cancelled"}}
	if got := todosRunStatus(done); got != "completed" {
		t.Fatalf("done = %s", got)
	}
	waiting := []TodoItem{{Status: "completed"}, {Status: "pending"}}
	if got := todosRunStatus(waiting); got != "pending" {
		t.Fatalf("waiting = %s", got)
	}
}

func TestItoa(t *testing.T) {
	if itoa(0) != "0" || itoa(7) != "7" || itoa(42) != "42" || itoa(1000) != "1000" {
		t.Fatalf("itoa failed: %s %s %s %s", itoa(0), itoa(7), itoa(42), itoa(1000))
	}
}

func TestBytesTrimDropsTrailingSpace(t *testing.T) {
	got := string(bytesTrim([]byte("abc \r\n")))
	if got != "abc" {
		t.Fatalf("trim = %q", got)
	}
}

func TestEnsureTokenReadsAndCreates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	if err := os.WriteFile(path, []byte("already\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ensureToken(path)
	if err != nil || got != "already" {
		t.Fatalf("read = %q %v", got, err)
	}
	missing := filepath.Join(dir, "new", "token")
	created, err := ensureToken(missing)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(created) {
		t.Fatal("created token is not 32 hex characters")
	}
}

func TestTurnTextKeepsOnlyTheLatestAssistantChunks(t *testing.T) {
	sess := &Session{Events: []TranscriptEvent{
		{Type: "assistant_chunk", Text: "old"},
		{Type: "user", Text: "go"},
		{Type: "assistant_chunk", Text: "new "},
		{Type: "tool", Text: "skip"},
		{Type: "assistant_chunk", Text: "answer"},
	}}
	if got := turnText(sess); got != "new answer" {
		t.Fatalf("turn = %q", got)
	}
}

func TestDefaultBrowseIsAnAllowedDirectory(t *testing.T) {
	got := defaultBrowse()
	info, err := os.Stat(got)
	if err != nil || !info.IsDir() || !pathAllowed(got) {
		t.Fatalf("default browse %q is not an allowed directory (%v)", got, err)
	}
}
