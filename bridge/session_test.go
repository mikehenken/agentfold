package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func writeBlobDB(path string, blobs [][]byte) error {
	cmd := exec.Command("python3", "-c", `
import sqlite3, sys
con = sqlite3.connect(sys.argv[1])
con.execute("CREATE TABLE blobs (id TEXT, data BLOB)")
for i, line in enumerate(sys.stdin.buffer.read().split(b"\n---\n")):
    if line:
        con.execute("INSERT INTO blobs VALUES (?, ?)", (str(i), line))
con.commit()
`, path)
	var in []byte
	for i, b := range blobs {
		if i > 0 {
			in = append(in, []byte("\n---\n")...)
		}
		in = append(in, b...)
	}
	cmd.Stdin = bytes.NewReader(in)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w", out, err)
	}
	return nil
}

func TestUpsertActivityReplacesSameTool(t *testing.T) {
	s := NewSessionStore()
	sess := s.Create("local", "/tmp", "agent")
	s.UpsertActivity(sess.ID, TranscriptEvent{
		Type: "activity", Kind: "execute", ToolID: "sh1", Status: "in_progress", Command: "ls", Text: "ls",
	}, false)
	s.UpsertActivity(sess.ID, TranscriptEvent{
		Type: "activity", Kind: "execute", ToolID: "sh1", Status: "completed", Output: "ok",
	}, false)
	got := s.Get(sess.ID)
	if got == nil || len(got.Events) != 1 {
		t.Fatalf("events=%v", got)
	}
	ev := got.Events[0]
	if ev.Command != "ls" || ev.Output != "ok" || ev.Status != "completed" {
		t.Fatalf("event=%#v", ev)
	}
}

func TestUpsertEditDropsPendingActivity(t *testing.T) {
	s := NewSessionStore()
	sess := s.Create("local", "/tmp", "agent")
	s.UpsertActivity(sess.ID, TranscriptEvent{
		Type: "activity", Kind: "edit", ToolID: "c1", Status: "in_progress", Text: "Edit App.kt", Command: "App.kt",
	}, false)
	s.UpsertEdit(sess.ID, BuildFileEdit("c1", "App.kt", "a\n", "b\n"))
	got := s.Get(sess.ID)
	activities, edits := 0, 0
	for _, ev := range got.Events {
		if ev.Type == "activity" {
			activities++
		}
		if ev.Type == "edit" {
			edits++
		}
	}
	if activities != 0 || edits != 1 {
		t.Fatalf("activities=%d edits=%d events=%#v", activities, edits, got.Events)
	}
}

func TestImageJoinsFileChanges(t *testing.T) {
	s := NewSessionStore()
	sess := s.Create("local", t.TempDir(), "agent")
	s.UpsertEdit(sess.ID, FileEdit{
		Path: "main.go", Status: "modified", Added: 2, Removed: 1,
		Lines: []DiffLine{{Kind: "add", Text: "a"}, {Kind: "del", Text: "b"}},
	})
	s.UpsertActivity(sess.ID, TranscriptEvent{
		Kind: "image", ToolID: "img1", Command: "/tmp/cat.png", Status: "completed",
	}, false)
	s.UpsertActivity(sess.ID, TranscriptEvent{
		Kind: "image", ToolID: "img1", Command: "/tmp/cat.png", Status: "completed", Image: "abc",
	}, false)
	got := s.Get(sess.ID)
	if got == nil {
		t.Fatal("missing session")
	}
	files := latestDiffs(got.DiffFiles)
	if len(files) != 2 || files[0].Path != "main.go" || files[1].Path != "/tmp/cat.png" || files[1].Status != "image" {
		t.Fatalf("files %+v", files)
	}
	if got.Changes != 2 || got.Added != 2 || got.Removed != 1 {
		t.Fatalf("summary changes=%d added=%d removed=%d", got.Changes, got.Added, got.Removed)
	}
}

func TestCreateAndListSessions(t *testing.T) {
	s := NewSessionStore()
	sess := s.Create("local", "/home/termux/code", "agent")
	if sess.ID == "" || sess.Status != "running" {
		t.Fatalf("bad session %#v", sess)
	}
	list := s.List()
	if len(list) != 1 || list[0].ID != sess.ID {
		t.Fatalf("list=%#v", list)
	}
}

func TestAppendTranscriptAndResume(t *testing.T) {
	s := NewSessionStore()
	sess := s.Create("local", "/tmp", "ask")
	s.Append(sess.ID, TranscriptEvent{Type: "user", Text: "hi", At: time.Now()})
	s.Append(sess.ID, TranscriptEvent{Type: "assistant", Text: "hello", At: time.Now()})
	got := s.Get(sess.ID)
	if got == nil || len(got.Events) != 2 {
		t.Fatalf("events=%v", got)
	}
	s.SetStatus(sess.ID, "done")
	if s.Get(sess.ID).Status != "done" {
		t.Fatal("status not updated")
	}
}

func TestArchiveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenSessionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	keep := s.Create("local", "/tmp", "agent")
	gone := s.Create("local", "/tmp", "agent")
	if got := s.SetArchived(gone.ID, true); got == nil || !got.Archived {
		t.Fatalf("archive %#v", got)
	}
	if s.Get(keep.ID).Archived {
		t.Fatal("archived the other chat")
	}
	again, err := OpenSessionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Get(gone.ID).Archived || again.Get(keep.ID).Archived {
		t.Fatal("archive did not survive reload")
	}
	if back := s.SetArchived(gone.ID, false); back == nil || back.Archived {
		t.Fatalf("unarchive %#v", back)
	}
}

func TestDeleteSessionLeavesTheOther(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenSessionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	keep := s.Create("local", "/tmp", "agent")
	gone := s.Create("local", "/tmp", "agent")
	if !s.Delete(gone.ID) {
		t.Fatal("delete returned false")
	}
	if s.Get(gone.ID) != nil || s.Get(keep.ID) == nil {
		t.Fatal("delete removed the wrong chat")
	}
	if _, err := os.Stat(filepath.Join(dir, gone.ID+".json")); !os.IsNotExist(err) {
		t.Fatalf("session file still present: %v", err)
	}
	again, err := OpenSessionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if again.Get(gone.ID) != nil || again.Get(keep.ID) == nil {
		t.Fatal("delete did not survive reload")
	}
	if s.Delete(gone.ID) {
		t.Fatal("second delete succeeded")
	}
}

func TestSessionsReloadFromDisk(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenSessionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	sess := s.Create("local", "/tmp/proj", "agent")
	s.Append(sess.ID, TranscriptEvent{Type: "user", Text: "keep me", At: time.Now()})
	s.SetAcpID(sess.ID, "acp-123")
	s.SetStatus(sess.ID, "running")

	again, err := OpenSessionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := again.Get(sess.ID)
	if got == nil || got.Title != "keep me" || len(got.Events) != 1 || got.AcpSessionID != "acp-123" {
		t.Fatalf("reloaded %#v", got)
	}
	if got.Status == "running" {
		t.Fatal("interrupted session should not stay running")
	}
	list := again.List()
	if len(list) != 1 || list[0].ID != sess.ID {
		t.Fatalf("list %#v", list)
	}
}

func TestImportDeviceAcpSessions(t *testing.T) {
	root := t.TempDir()
	id := "11111111-2222-3333-4444-555555555555"
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	meta := []byte(`{"schemaVersion":1,"cwd":"/tmp/proj","title":"Saved chat"}`)
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), meta, 0o600); err != nil {
		t.Fatal(err)
	}
	blob := []byte(`{"role":"user","content":[{"type":"text","text":"<timestamp>t</timestamp>\n<user_query>\nhello device\n</user_query>"}]}`)
	reply := []byte(`{"role":"assistant","content":[{"type":"reasoning","text":"hidden"},{"type":"text","text":"hi back"}]}`)
	if err := writeBlobDB(filepath.Join(dir, "store.db"), [][]byte{blob, reply}); err != nil {
		t.Fatal(err)
	}

	store := NewSessionStore()
	n, err := ImportAcpSessions(store, root)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("imported %d", n)
	}
	got := store.Get(id)
	if got == nil || got.AcpSessionID != id || got.Title != "Saved chat" || got.Cwd != "/tmp/proj" {
		t.Fatalf("session %#v", got)
	}
	if len(got.Events) != 2 || got.Events[0].Text != "hello device" || got.Events[1].Text != "hi back" {
		t.Fatalf("events %#v", got.Events)
	}
	n2, err := ImportAcpSessions(store, root)
	if err != nil || n2 != 0 {
		t.Fatalf("second import n=%d err=%v", n2, err)
	}
}

func TestImportCursorChatsNotStartedHere(t *testing.T) {
	chats := t.TempDir()
	acp := t.TempDir()
	id := "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	dir := filepath.Join(chats, "workspacehash", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	meta := []byte(`{"schemaVersion":1,"cwd":"/tmp/proj","hasConversation":true,"createdAtMs":1790000000000,"updatedAtMs":1790000005000}`)
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), meta, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "prompt_history.json"), []byte(`["fix the build"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	blob := []byte(`{"role":"user","content":[{"type":"text","text":"<user_query>\nfix the build\n</user_query>"}]}`)
	reply := []byte(`{"role":"assistant","content":[{"type":"text","text":"done"}]}`)
	if err := writeBlobDB(filepath.Join(dir, "store.db"), [][]byte{blob, reply}); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(chats, "workspacehash", "bbbbbbbb-bbbb-4ccc-8ddd-eeeeeeeeeeee")
	if err := os.MkdirAll(empty, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(empty, "meta.json"), []byte(`{"cwd":"/tmp/proj","hasConversation":false}`), 0o600); err != nil {
		t.Fatal(err)
	}

	store := NewSessionStore()
	n, err := ImportCursorChats(store, chats, acp)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("imported %d", n)
	}
	got := store.Get(id)
	if got == nil || got.Title != "fix the build" || got.AcpSessionID != id || got.Cwd != "/tmp/proj" {
		t.Fatalf("session %#v", got)
	}
	if len(got.Events) != 2 || got.Events[0].Type != "user" || got.Events[1].Text != "done" {
		t.Fatalf("events %#v", got.Events)
	}
	link := filepath.Join(acp, id, "store.db")
	if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("store link missing: %v %#v", err, st)
	}
	n2, err := ImportCursorChats(store, chats, acp)
	if err != nil || n2 != 0 {
		t.Fatalf("second import n=%d err=%v", n2, err)
	}
}

func TestPermissionRecord(t *testing.T) {
	s := NewSessionStore()
	sess := s.Create("local", "/tmp", "agent")
	req := s.AddPermission(sess.ID, "edit file", nil)
	if req.ID == "" {
		t.Fatal("empty permission id")
	}
	ok := s.ResolvePermission(sess.ID, req.ID, "allow-once")
	if !ok {
		t.Fatal("resolve failed")
	}
	pending := s.PendingPermissions(sess.ID)
	if len(pending) != 0 {
		t.Fatalf("still pending %#v", pending)
	}
}

func TestThoughtChunksCollapse(t *testing.T) {
	s := NewSessionStore()
	sess := s.Create("local", "/tmp", "agent")
	s.Append(sess.ID, TranscriptEvent{Type: "tool", Kind: "agent_thought_chunk", Text: "Look"})
	s.Append(sess.ID, TranscriptEvent{Type: "tool", Kind: "agent_thought_chunk", Text: " at the file"})
	s.Append(sess.ID, TranscriptEvent{Type: "activity", Kind: "execute", Text: "ls", Command: "ls"})
	got := s.Get(sess.ID)
	if len(got.Events) != 2 {
		t.Fatalf("events=%d %#v", len(got.Events), got.Events)
	}
	if got.Events[0].Text != "Look at the file" {
		t.Fatalf("thought %q", got.Events[0].Text)
	}
}
