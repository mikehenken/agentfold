package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoopbackHealthWithoutToken(t *testing.T) {
	srv := NewServer(NewSessionStore(), "secret", true)
	req := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	req.RemoteAddr = "127.0.0.1:4242"
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rr.Code, rr.Body.String())
	}
	var health map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &health); err != nil {
		t.Fatal(err)
	}
	if health["agentLoggedIn"] != false || health["agentLoginKnown"] != true || health["mock"] != true {
		t.Fatalf("health=%v", health)
	}
}

func TestHealthUnauthorized(t *testing.T) {
	srv := NewServer(NewSessionStore(), "secret", true)
	req := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("code=%d", rr.Code)
	}
}

func TestCreateSessionAndPromptMock(t *testing.T) {
	srv := NewServer(NewSessionStore(), "secret", true)
	body, _ := json.Marshal(map[string]string{"cwd": "/tmp", "mode": "ask"})
	req := httptest.NewRequest(http.MethodPost, "/v1/sessions", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer secret")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("create code=%d body=%s", rr.Code, rr.Body.String())
	}
	var sess Session
	if err := json.Unmarshal(rr.Body.Bytes(), &sess); err != nil {
		t.Fatal(err)
	}

	pbody, _ := json.Marshal(map[string]string{"text": "Reply with exactly: OK-AF"})
	req2 := httptest.NewRequest(http.MethodPost, "/v1/sessions/"+sess.ID+"/prompt", bytes.NewReader(pbody))
	req2.Header.Set("Authorization", "Bearer secret")
	rr2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr2, req2)
	if rr2.Code != 200 {
		t.Fatalf("prompt code=%d", rr2.Code)
	}
}

func TestSessionListOmitsTranscript(t *testing.T) {
	store := NewSessionStore()
	sess := store.Create("local", "/tmp", "agent")
	store.Append(sess.ID, TranscriptEvent{Type: "user", Text: "hello"})
	srv := NewServer(store, "secret", true)
	req := httptest.NewRequest(http.MethodGet, "/v1/sessions", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	var list []Session
	if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Title != "hello" || len(list[0].Events) != 0 {
		t.Fatalf("list=%#v", list)
	}
}

func TestArchiveSession(t *testing.T) {
	store := NewSessionStore()
	sess := store.Create("local", "/tmp", "agent")
	store.SetStatus(sess.ID, "running")
	srv := NewServer(store, "secret", true)
	req := httptest.NewRequest(http.MethodPost, "/v1/sessions/"+sess.ID+"/archive", bytes.NewReader([]byte(`{"archived":true}`)))
	req.Header.Set("Authorization", "Bearer secret")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("archive code=%d body=%s", rr.Code, rr.Body.String())
	}
	got := store.Get(sess.ID)
	if got == nil || !got.Archived || got.Status == "running" {
		t.Fatalf("stored %#v", got)
	}
	req = httptest.NewRequest(http.MethodPost, "/v1/sessions/"+sess.ID+"/archive", bytes.NewReader([]byte(`{"archived":false}`)))
	req.Header.Set("Authorization", "Bearer secret")
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 || store.Get(sess.ID).Archived {
		t.Fatalf("unarchive code=%d archived=%v", rr.Code, store.Get(sess.ID).Archived)
	}
}

func TestDeleteSessionRoute(t *testing.T) {
	store := NewSessionStore()
	keep := store.Create("local", "/tmp", "agent")
	gone := store.Create("local", "/tmp", "agent")
	srv := NewServer(store, "secret", true)
	req := httptest.NewRequest(http.MethodPost, "/v1/sessions/"+gone.ID+"/delete", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("delete code=%d body=%s", rr.Code, rr.Body.String())
	}
	if store.Get(gone.ID) != nil || store.Get(keep.ID) == nil {
		t.Fatal("route deleted the wrong chat")
	}
	req = httptest.NewRequest(http.MethodPost, "/v1/sessions/"+gone.ID+"/delete", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("second delete code=%d", rr.Code)
	}
}

func TestSecondGetDoesNotRecomputeLargeDiff(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", dir)
	t.Setenv("AGENTFOLD_CHATS", t.TempDir())
	t.Cleanup(func() {
		numstatHook = nil
		lineDiffHook = nil
	})

	store := NewSessionStore()
	created := store.Create("local", dir, "agent")
	lines := make([]DiffLine, 90)
	for i := range lines {
		lines[i] = DiffLine{Kind: "add", Text: "alpha"}
	}
	store.mu.Lock()
	sess := store.byID[created.ID]
	sess.Title = "Stored counts"
	sess.Added = 12
	sess.Removed = 4
	sess.Changes = 1
	sess.AcpSessionID = "open-test-parent"
	sess.DiffFiles = []DiffFile{{
		Path:   "big.go",
		Status: "modified",
		Patch:  strings.Repeat("+ PATCHLINE\n", 2500),
	}}
	sess.Perms = []PermissionRequest{{ID: "p1", Summary: "Write notes.md"}}
	sess.Events = []TranscriptEvent{
		{Type: "edit", Text: "big.go", Edit: &FileEdit{Path: "big.go", Status: "modified", Added: 400, Removed: 400, Lines: lines}},
		{Type: "tool", Output: strings.Repeat("x", 9000)},
		{Type: "activity", Kind: "subagent", Text: "Notes worker", ChildSession: "child-1", Status: "generalPurpose"},
	}
	store.mu.Unlock()

	srv := NewServer(store, "secret", true)
	get := func() (Session, []byte) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/v1/sessions/"+created.ID, nil)
		req.Header.Set("Authorization", "Bearer secret")
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, req)
		if rr.Code != 200 {
			t.Fatalf("code=%d body=%s", rr.Code, rr.Body.String())
		}
		var got Session
		if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got, rr.Body.Bytes()
	}
	check := func(got Session, body []byte) {
		t.Helper()
		if got.Title != "Stored counts" || got.Added != 12 || got.Removed != 4 || got.Changes != 1 {
			t.Fatalf("counts title=%q added=%d removed=%d changes=%d", got.Title, got.Added, got.Removed, got.Changes)
		}
		if bytes.Contains(body, []byte("PATCHLINE")) {
			t.Fatal("open payload included the diff patch")
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(body, &raw); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"events", "permissions", "children", "title", "added", "removed", "changes"} {
			if _, ok := raw[key]; !ok {
				t.Fatalf("missing %s", key)
			}
		}
		if len(got.Perms) != 1 || got.Perms[0].Summary != "Write notes.md" {
			t.Fatalf("permissions %+v", got.Perms)
		}
		if len(got.Children) != 1 || got.Children[0].ID != "child-1" || got.Children[0].Title != "Notes worker" {
			t.Fatalf("children %+v", got.Children)
		}
		var edit *FileEdit
		var output string
		for i := range got.Events {
			ev := &got.Events[i]
			if ev.Edit != nil {
				edit = ev.Edit
			}
			if ev.Type == "tool" {
				output = ev.Output
			}
		}
		if edit == nil || edit.Added != 400 || edit.Removed != 400 {
			t.Fatalf("edit recomputed: %+v", edit)
		}
		if len(edit.Lines) == 0 || len(edit.Lines) >= 90 {
			t.Fatalf("edit lines=%d", len(edit.Lines))
		}
		if len(output) != 8000 {
			t.Fatalf("output len=%d", len(output))
		}
	}

	first, firstBody := get()
	check(first, firstBody)

	recomputed := ""
	numstatHook = func(string) (map[string][2]int, bool) {
		recomputed = "numstat"
		return map[string][2]int{"big.go": {0, 0}}, true
	}
	lineDiffHook = func([]string, []string) ([]DiffLine, int, int) {
		recomputed = "lineDiff"
		return nil, 0, 0
	}
	second, secondBody := get()
	if recomputed != "" {
		t.Fatalf("second GET recomputed %s", recomputed)
	}
	check(second, secondBody)
}

func TestListKeepsDiffCountsWhenGitFails(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", dir)
	t.Setenv("AGENTFOLD_CHATS", t.TempDir())
	store := NewSessionStore()
	healthy := store.Create("local", dir, "agent")
	inflated := store.Create("local", dir, "agent")
	lines := make([]DiffLine, 80)
	for i := range lines {
		lines[i] = DiffLine{Kind: "add", Text: "alpha"}
	}
	store.mu.Lock()
	keep := store.byID[healthy.ID]
	keep.Added = 5
	keep.Removed = 2
	keep.Changes = 1
	keep.DiffFiles = []DiffFile{{Path: "notes.go", Status: "modified", Added: 5, Removed: 2, Patch: "+a\n-b\n"}}
	bad := store.byID[inflated.ID]
	bad.Added = 1059
	bad.Removed = 1058
	bad.Changes = 1
	bad.Events = []TranscriptEvent{{
		Type: "edit",
		Edit: &FileEdit{Path: filepath.Join(dir, "inflated.go"), Status: "modified", Added: 1059, Removed: 1058, Lines: lines},
	}}
	store.mu.Unlock()

	srv := NewServer(store, "secret", true)
	req := httptest.NewRequest(http.MethodGet, "/v1/sessions", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("code=%d body=%s", rr.Code, rr.Body.String())
	}
	var list []Session
	if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	got := map[string]Session{}
	for _, sess := range list {
		got[sess.ID] = sess
	}
	h := got[healthy.ID]
	if h.Added != 5 || h.Removed != 2 || h.Changes != 1 {
		t.Fatalf("healthy +%d −%d changes %d", h.Added, h.Removed, h.Changes)
	}
	inf := got[inflated.ID]
	if inf.Added != 1 || inf.Removed != 0 || inf.Changes != 1 {
		t.Fatalf("git failure zeroed inflated counts +%d −%d changes %d", inf.Added, inf.Removed, inf.Changes)
	}
}

func TestRefuseBrowserOrigin(t *testing.T) {
	srv := NewServer(NewSessionStore(), "secret", true)
	req := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Origin", "https://evil.example")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("code=%d", rr.Code)
	}
}
