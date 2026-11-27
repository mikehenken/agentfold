package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanCatalogReadsSkill(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".agents", "skills", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: demo\ndescription: A sample skill\n---\n# Demo\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	skills, agents := ScanCatalog(home, "")
	found := false
	for _, s := range skills {
		if s.Name == "demo" && s.Description == "A sample skill" && s.Kind == "skill" {
			found = true
		}
	}
	if !found {
		t.Fatalf("skills=%#v", skills)
	}
	if len(agents) < 3 {
		t.Fatalf("expected builtin subagents, got %#v", agents)
	}
}
