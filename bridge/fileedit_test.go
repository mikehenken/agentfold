package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSmallEditInLargeFileCountsOneLine(t *testing.T) {
	oldLines := make([]string, 800)
	for i := range oldLines {
		oldLines[i] = fmt.Sprintf("line %d stays", i)
	}
	newLines := append([]string(nil), oldLines...)
	newLines[400] = "line 400 changed"
	ed := BuildFileEdit("t", "session.go", strings.Join(oldLines, "\n")+"\n", strings.Join(newLines, "\n")+"\n")
	if ed.Added != 1 || ed.Removed != 1 {
		t.Fatalf("added=%d removed=%d, want 1 and 1", ed.Added, ed.Removed)
	}
	adds, dels := 0, 0
	for _, ln := range ed.Lines {
		switch ln.Kind {
		case "add":
			adds++
		case "del":
			dels++
		}
	}
	if adds != 1 || dels != 1 || len(ed.Lines) > 20 {
		t.Fatalf("lines=%d adds=%d dels=%d", len(ed.Lines), adds, dels)
	}
}

func TestInsertInLargeFileIsOnlyAnAdd(t *testing.T) {
	oldLines := make([]string, 600)
	for i := range oldLines {
		oldLines[i] = fmt.Sprintf("row %d", i)
	}
	newLines := make([]string, 0, len(oldLines)+1)
	newLines = append(newLines, oldLines[:10]...)
	newLines = append(newLines, "inserted")
	newLines = append(newLines, oldLines[10:]...)
	_, added, removed := lineDiff(oldLines, newLines)
	if added != 1 || removed != 0 {
		t.Fatalf("added=%d removed=%d", added, removed)
	}
}

func TestRepairUsesLengthDeltaWhenFolderIsNotGit(t *testing.T) {
	dir := t.TempDir()
	lines := make([]DiffLine, 80)
	for i := range lines {
		lines[i] = DiffLine{Kind: "add", Text: "alpha"}
	}
	ed := &FileEdit{Path: filepath.Join(dir, "session.go"), Status: "modified", Added: 1059, Removed: 1058, Lines: lines}
	sess := &Session{Cwd: dir, Events: []TranscriptEvent{{Type: "edit", Edit: ed}}}
	repairSessionCounts(sess)
	if sess.Events[0].Edit.Added != 1 || sess.Events[0].Edit.Removed != 0 {
		t.Fatalf("counts +%d −%d, want +1 −0", sess.Events[0].Edit.Added, sess.Events[0].Edit.Removed)
	}
}

func TestInflatedLengthBecomesNetChange(t *testing.T) {
	lines := make([]DiffLine, 80)
	for i := range lines {
		lines[i] = DiffLine{Kind: "add", Text: "same"}
	}
	sess := &Session{
		Cwd: t.TempDir(),
		Events: []TranscriptEvent{
			{Type: "edit", Edit: &FileEdit{Path: "session.go", Status: "modified", Added: 1059, Removed: 1058, Lines: lines}},
			{Type: "edit", Edit: &FileEdit{Path: "session.go", Status: "modified", Added: 1066, Removed: 1059, Lines: lines}},
			{Type: "edit", Edit: &FileEdit{Path: "notes.go", Status: "modified", Added: 40, Removed: 2, Lines: []DiffLine{{Kind: "del", Text: "a"}, {Kind: "add", Text: "b"}}}},
		},
	}
	repairSessionCounts(sess)
	if sess.Events[0].Edit.Added != 1 || sess.Events[0].Edit.Removed != 0 {
		t.Fatalf("first +%d −%d", sess.Events[0].Edit.Added, sess.Events[0].Edit.Removed)
	}
	if sess.Events[1].Edit.Added != 7 || sess.Events[1].Edit.Removed != 0 {
		t.Fatalf("second +%d −%d", sess.Events[1].Edit.Added, sess.Events[1].Edit.Removed)
	}
	if sess.Events[2].Edit.Added != 40 || sess.Events[2].Edit.Removed != 2 {
		t.Fatalf("real edit was changed +%d −%d", sess.Events[2].Edit.Added, sess.Events[2].Edit.Removed)
	}
	if sess.Added != 47 || sess.Removed != 2 {
		t.Fatalf("summary +%d −%d", sess.Added, sess.Removed)
	}
}

func TestRepairInflatedEditUsesGitNumstat(t *testing.T) {
	dir := t.TempDir()
	body := strings.Repeat("alpha\n", 200)
	if err := os.WriteFile(filepath.Join(dir, "session.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v %s", strings.Join(args, " "), err, out)
		}
	}
	git("init")
	git("add", "session.go")
	git("commit", "-m", "base")
	changed := strings.Replace(body, "alpha\n", "beta\n", 1)
	if err := os.WriteFile(filepath.Join(dir, "session.go"), []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	lines := make([]DiffLine, 80)
	for i := range lines {
		lines[i] = DiffLine{Kind: "add", Text: "alpha"}
	}
	sess := &Session{
		Cwd: dir,
		Events: []TranscriptEvent{
			{Type: "edit", Edit: &FileEdit{Path: filepath.Join(dir, "session.go"), Status: "modified", Added: 200, Removed: 200, Lines: lines}},
			{Type: "edit", Edit: &FileEdit{Path: filepath.Join(dir, "session.go"), Status: "modified", Added: 200, Removed: 199, Lines: lines}},
		},
	}
	repairSessionCounts(sess)
	first, second := sess.Events[0].Edit, sess.Events[1].Edit
	if first.Added != 0 || first.Removed != 0 {
		t.Fatalf("older card still counted +%d −%d", first.Added, first.Removed)
	}
	if second.Added != 1 || second.Removed != 1 {
		t.Fatalf("latest card +%d −%d, want +1 −1", second.Added, second.Removed)
	}
	dels := 0
	for _, ln := range second.Lines {
		if ln.Kind == "del" {
			dels++
		}
	}
	if dels == 0 {
		t.Fatal("repaired patch has no deletions")
	}
	if sess.Added != 1 || sess.Removed != 1 {
		t.Fatalf("summary +%d −%d", sess.Added, sess.Removed)
	}
}
