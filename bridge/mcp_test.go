package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func init() { mcpProbeEnabled = false }

func TestMcpCatalogSkipsDisabled(t *testing.T) {
	home := t.TempDir()
	cwd := filepath.Join(home, "proj")
	if err := os.MkdirAll(filepath.Join(home, ".cursor"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"mcpServers":{"demo":{"command":"echo","args":["hi"]},"off":{"command":"true"}}}`
	if err := os.WriteFile(filepath.Join(home, ".cursor", "mcp.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	slug := projectSlug(cwd)
	dir := filepath.Join(home, ".cursor", "projects", slug)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mcp-disabled.json"), []byte(`["off"]`), 0o644); err != nil {
		t.Fatal(err)
	}
	items := mcpItems(home, cwd)
	if len(items) != 1 || items[0].Name != "demo" || items[0].Kind != "mcp" || items[0].Server != "demo" {
		t.Fatalf("items=%#v", items)
	}
	payload := mcpPayload(home, cwd)
	if len(payload) != 1 {
		t.Fatalf("payload=%#v", payload)
	}
	raw, _ := json.Marshal(payload[0])
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got["name"] != "demo" || got["command"] != "echo" {
		t.Fatalf("server=%v", got)
	}
}
