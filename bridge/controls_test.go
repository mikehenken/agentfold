package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDecorateAndApproval(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	st := NewSessionStore()
	sess := st.Create("local", home, "agent")
	if !st.SetApproval(sess.ID, "auto") {
		t.Fatal("auto")
	}
	if st.SetApproval(sess.ID, "yolo") {
		t.Fatal("junk approval")
	}
	if got := st.Get(sess.ID); got.Approval != "auto" {
		t.Fatalf("approval %s", got.Approval)
	}
	st.SetMultitask(sess.ID, true)
	st.SetExtraDirs(sess.ID, []string{home})
	got := st.Get(sess.ID)
	if !got.Multitask || len(got.ExtraDirs) != 1 || got.ExtraDirs[0] != home {
		t.Fatalf("%#v", got)
	}
	got.ExtraDirs[0] = "nope"
	if st.Get(sess.ID).ExtraDirs[0] == "nope" {
		t.Fatal("extra dirs alias")
	}
	text := decoratePrompt(st.Get(sess.ID), "ship it")
	if !strings.Contains(text, "parallel subagents") || !strings.Contains(text, home) || !strings.HasSuffix(text, "ship it") {
		t.Fatalf("%s", text)
	}
	plain := decoratePrompt(nil, "ship it")
	if plain != "ship it" {
		t.Fatal(plain)
	}
}

func TestSanitizeWorktreeName(t *testing.T) {
	if sanitizeWorktreeName("../etc/passwd") != "etcpasswd" {
		t.Fatal(sanitizeWorktreeName("../etc/passwd"))
	}
	if sanitizeWorktreeName("..") != "" {
		t.Fatal("dots")
	}
	if sanitizeWorktreeName("My Feature!") != "MyFeature" {
		t.Fatal(sanitizeWorktreeName("My Feature!"))
	}
}

func TestAddWorktree(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	repo := filepath.Join(home, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t.t",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t.t",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", args, out)
		}
	}
	run("init")
	if err := os.WriteFile(filepath.Join(repo, "README"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "README")
	run("commit", "-m", "init")
	dest, err := addWorktree(repo, "Feature One!")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(dest) != "repo-FeatureOne" {
		t.Fatal(dest)
	}
	if _, err := os.Stat(filepath.Join(dest, "README")); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(home, "plain")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := addWorktree(plain, "x"); err == nil {
		t.Fatal("expected a non-repo error")
	}
}

func TestTrailingPartialUTF8(t *testing.T) {
	if trailingPartialUTF8([]byte("plain")) != 0 {
		t.Fatal("ascii")
	}
	if trailingPartialUTF8([]byte{0xE2, 0x82}) != 2 {
		t.Fatal("split euro")
	}
	if trailingPartialUTF8([]byte{0xE2, 0x82, 0xAC}) != 0 {
		t.Fatal("whole euro")
	}
}

func TestShellResize(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(NewSessionStore(), "", true)
	req := httptest.NewRequest(http.MethodPost, "/v1/shells", strings.NewReader(`{"cwd":"`+home+`"}`))
	req.RemoteAddr = "127.0.0.1:9"
	rec := httptest.NewRecorder()
	s.shells(rec, req)
	if rec.Code == 400 && strings.Contains(rec.Body.String(), "terminal device") {
		t.Skip("no pty")
	}
	if rec.Code != 200 {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	defer s.terms.close(created.ID)
	resize := httptest.NewRequest(http.MethodPost, "/v1/shells/"+created.ID, strings.NewReader(`{"cols":40,"rows":12}`))
	resize.RemoteAddr = "127.0.0.1:9"
	resized := httptest.NewRecorder()
	s.shells(resized, resize)
	if resized.Code != 200 {
		t.Fatalf("resize %d %s", resized.Code, resized.Body.String())
	}
	bad := httptest.NewRequest(http.MethodPost, "/v1/shells/"+created.ID, strings.NewReader(`{"cols":1,"rows":1}`))
	bad.RemoteAddr = "127.0.0.1:9"
	rejected := httptest.NewRecorder()
	s.shells(rejected, bad)
	if rejected.Code != 400 {
		t.Fatalf("expected reject, got %d", rejected.Code)
	}
}

func TestLatestDiffSummary(t *testing.T) {
	files := latestDiffs([]DiffFile{
		{Path: "a.go", Patch: "old", Added: 1},
		{Path: "b.go", Added: 2, Removed: 1},
		{Path: "a.go", Patch: "+line\n", Added: 4, Removed: 1},
	})
	if len(files) != 2 || files[0].Path != "a.go" || files[0].Patch != "+line\n" || files[0].Added != 4 {
		t.Fatalf("%+v", files)
	}
	sess := &Session{DiffFiles: files}
	stampDiffSummary(sess)
	if sess.Changes != 2 || sess.Added != 6 || sess.Removed != 2 {
		t.Fatalf("summary %+v", sess)
	}
	add, del := (DiffFile{Patch: "+++ header\n+kept\n---\n-gone\n"}).lineCounts()
	if add != 1 || del != 1 {
		t.Fatalf("counts %d %d", add, del)
	}
}

func TestShellRejectsRemote(t *testing.T) {
	s := NewServer(NewSessionStore(), "", true)
	req := httptest.NewRequest(http.MethodPost, "/v1/shells", strings.NewReader(`{"cwd":"/tmp"}`))
	req.RemoteAddr = "10.1.2.3:9"
	rec := httptest.NewRecorder()
	s.shells(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("code %d body %s", rec.Code, rec.Body.String())
	}
}

func TestAccountUsesAgentBin(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-agent")
	body := "#!/bin/sh\necho signed-in-test\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	s := NewServer(NewSessionStore(), "", true)
	s.AgentBin = script
	req := httptest.NewRequest(http.MethodGet, "/v1/account", nil)
	rec := httptest.NewRecorder()
	s.account(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "signed-in-test") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestStartAgentExtraArgs(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "agent-double")
	out := filepath.Join(dir, "args")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + out + "'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := StartAgent(script, dir, "--auto-review")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	deadline := time.Now().Add(2 * time.Second)
	var got []byte
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(out)
		if err == nil && len(b) > 0 {
			got = b
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if string(got) != "--auto-review\nacp\n" {
		t.Fatalf("%q", got)
	}
}
