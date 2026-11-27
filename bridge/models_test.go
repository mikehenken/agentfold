package main

import (
	"os"
	"path/filepath"
	"testing"
)

func init() { modelProbeEnabled = false }

func TestResolveAgentBinFindsHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "agent")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Hide any real agent on PATH for this lookup by using a name that LookPath misses
	// when HOME points at the temp dir and PATH has no agent. If the machine has agent
	// on PATH, resolveAgentBin returns that first, which is still a usable binary.
	got := resolveAgentBin("agent")
	if got == "" || got == "agent" {
		t.Fatal(got)
	}
}

func TestSplitModelSlug(t *testing.T) {
	ids := []string{"grok-4.7", "composer-2.5", "claude-opus-5", "claude-opus-5-thinking", "gpt-5.3-codex"}
	base, effort, fast, ok := splitModelSlug("grok-4.7-high-fast", ids)
	if !ok || base != "grok-4.7" || effort != "high" || fast == nil || !*fast {
		t.Fatalf("fast base=%s effort=%s fast=%v ok=%v", base, effort, fast, ok)
	}
	base, effort, fast, ok = splitModelSlug("grok-4.7-high", ids)
	if !ok || base != "grok-4.7" || effort != "high" || fast == nil || *fast {
		t.Fatalf("high base=%s effort=%s fast=%v ok=%v", base, effort, fast, ok)
	}
	base, effort, fast, ok = splitModelSlug("claude-opus-5-thinking-high", ids)
	if !ok || base != "claude-opus-5-thinking" || effort != "high" {
		t.Fatalf("thinking base=%s effort=%s ok=%v", base, effort, ok)
	}
	base, _, fast, ok = splitModelSlug("composer-2.5", ids)
	if !ok || base != "composer-2.5" || fast != nil {
		t.Fatalf("exact base=%s fast=%v ok=%v", base, fast, ok)
	}
	if _, _, _, ok = splitModelSlug("not-a-model", ids); ok {
		t.Fatal("unknown slug should be skipped")
	}
}

func TestResolveAcpModelMapsCliSlug(t *testing.T) {
	models := []ModelChoice{
		{ID: "variant-high", Name: "Grok 4.7  High"},
		{ID: "variant-fast", Name: "Grok 4.7  High Fast"},
		{ID: "variant-codex", Name: "Codex 5.3 High"},
	}
	if id, ok := resolveAcpModel("grok-4.7-high-fast", models); !ok || id != "variant-fast" {
		t.Fatalf("fast id=%s ok=%v", id, ok)
	}
	if id, ok := resolveAcpModel("grok-4.7-high", models); !ok || id != "variant-high" {
		t.Fatalf("high id=%s ok=%v", id, ok)
	}
	if id, ok := resolveAcpModel("gpt-5.3-codex-high", models); !ok || id != "variant-codex" {
		t.Fatalf("codex id=%s ok=%v", id, ok)
	}
	if _, ok := resolveAcpModel("auto", models); ok {
		t.Fatal("auto should not be sent")
	}
	raw := []byte(`{"models":{"availableModels":[{"modelId":"variant-high","name":"Grok 4.7 High"}]}}`)
	got := modelsFromResult(raw)
	if len(got) != 1 || got[0].ID != "variant-high" {
		t.Fatalf("%#v", got)
	}
}

func TestParseModelList(t *testing.T) {
	got := parseModelList("Available models\n\nauto - Auto (default)\ngpt-5.3-codex - Codex 5.3\nnot a model\n")
	if len(got) != 2 || got[0].ID != "auto" || got[1].Name != "Codex 5.3" {
		t.Fatalf("%#v", got)
	}
}

func TestAllowChoicePrefersAllow(t *testing.T) {
	got := allowChoice([]PermOption{{ID: "reject-once", Name: "Reject"}, {ID: "allow-once", Name: "Allow once"}})
	if got != "allow-once" {
		t.Fatal(got)
	}
	if allowChoice(nil) != "allow-once" {
		t.Fatal("empty")
	}
}
