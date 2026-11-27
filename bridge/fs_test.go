package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListDirsHidesHiddenAndMarksProjects(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(filepath.Join(home, "code", "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "code", "app", "go.mod"), []byte("module app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "code", "notes.txt"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "code", ".hidden"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".secret"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	// UserHomeDir follows HOME on this platform.
	got, err := listDirs(home)
	if err != nil {
		t.Fatal(err)
	}
	if got.Path != home {
		t.Fatalf("path %s", got.Path)
	}
	names := map[string]bool{}
	for _, d := range got.Dirs {
		names[d.Name] = d.Project
	}
	if _, ok := names[".secret"]; ok {
		t.Fatal("hidden dir listed")
	}
	if !names["code"] && len(got.Dirs) == 0 {
		t.Fatalf("dirs %#v", got.Dirs)
	}
	child, err := listDirs(filepath.Join(home, "code"))
	if err != nil {
		t.Fatal(err)
	}
	if len(child.Dirs) != 1 || child.Dirs[0].Name != "app" || !child.Dirs[0].Project {
		t.Fatalf("child %#v", child.Dirs)
	}
	if child.Parent != home {
		t.Fatalf("parent %s", child.Parent)
	}
	if len(child.Files) != 1 || child.Files[0].Name != "notes.txt" || !child.Files[0].File {
		t.Fatalf("files %#v", child.Files)
	}
}

func TestReadFileTextGuards(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	note := filepath.Join(home, "notes.md")
	if err := os.WriteFile(note, []byte("# Hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readFileText(note)
	if err != nil || got.Text != "# Hi\n" || got.Name != "notes.md" {
		t.Fatalf("got %#v err %v", got, err)
	}
	bin := filepath.Join(home, "blob.bin")
	if err := os.WriteFile(bin, []byte{0, 1, 2}, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readFileText(bin); err == nil {
		t.Fatal("binary preview")
	}
	if _, err := readFileText("/etc/passwd"); err == nil {
		t.Fatal("outside path")
	}
}
