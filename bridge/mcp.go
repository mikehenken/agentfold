package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type acpPair struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type mcpTool struct {
	Name string
	Args string
}

var mcpProbeEnabled = true

var mcpCache struct {
	sync.Mutex
	at      time.Time
	status  map[string]string
	tools   map[string][]mcpTool
	running bool
}

func projectSlug(cwd string) string {
	var b strings.Builder
	dash := false
	for _, r := range cwd {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if ok {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

func readMcpFile(path string) map[string]json.RawMessage {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var doc struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return nil
	}
	return doc.Servers
}

func disabledMCP(home, cwd string) map[string]bool {
	out := map[string]bool{}
	if cwd == "" {
		cwd = home
	}
	slug := projectSlug(cwd)
	if slug == "" {
		return out
	}
	b, err := os.ReadFile(filepath.Join(home, ".cursor", "projects", slug, "mcp-disabled.json"))
	if err != nil {
		return out
	}
	var names []string
	if json.Unmarshal(b, &names) != nil {
		return out
	}
	for _, n := range names {
		out[n] = true
	}
	return out
}

func configuredMCP(home, cwd string) map[string]json.RawMessage {
	merged := map[string]json.RawMessage{}
	for name, raw := range readMcpFile(filepath.Join(home, ".cursor", "mcp.json")) {
		merged[name] = raw
	}
	if cwd != "" {
		for name, raw := range readMcpFile(filepath.Join(cwd, ".cursor", "mcp.json")) {
			merged[name] = raw
		}
	}
	off := disabledMCP(home, cwd)
	for name := range off {
		delete(merged, name)
	}
	return merged
}

func envPairs(raw json.RawMessage) []acpPair {
	if len(raw) == 0 || string(raw) == "null" {
		return []acpPair{}
	}
	var asMap map[string]string
	if json.Unmarshal(raw, &asMap) == nil && asMap != nil {
		out := make([]acpPair, 0, len(asMap))
		for k, v := range asMap {
			out = append(out, acpPair{Name: k, Value: v})
		}
		return out
	}
	var asList []acpPair
	if json.Unmarshal(raw, &asList) == nil && asList != nil {
		return asList
	}
	return []acpPair{}
}

func mcpPayload(home, cwd string) []any {
	servers := configuredMCP(home, cwd)
	out := make([]any, 0, len(servers))
	for name, raw := range servers {
		var cfg struct {
			Command string          `json:"command"`
			Args    []string        `json:"args"`
			Env     json.RawMessage `json:"env"`
			URL     string          `json:"url"`
			Type    string          `json:"type"`
			Headers json.RawMessage `json:"headers"`
		}
		if json.Unmarshal(raw, &cfg) != nil {
			continue
		}
		if cfg.Args == nil {
			cfg.Args = []string{}
		}
		if cfg.Command != "" {
			out = append(out, map[string]any{
				"name":    name,
				"command": cfg.Command,
				"args":    cfg.Args,
				"env":     envPairs(cfg.Env),
			})
			continue
		}
		if cfg.URL != "" {
			kind := cfg.Type
			if kind != "sse" {
				kind = "http"
			}
			out = append(out, map[string]any{
				"type":    kind,
				"name":    name,
				"url":     cfg.URL,
				"headers": envPairs(cfg.Headers),
			})
		}
	}
	return out
}

func mcpServersFor(cwd string) []any {
	home, err := os.UserHomeDir()
	if err != nil {
		return []any{}
	}
	return mcpPayload(home, cwd)
}

func mcpItems(home, cwd string) []CatalogItem {
	servers := configuredMCP(home, cwd)
	mcpCache.Lock()
	status := mcpCache.status
	tools := mcpCache.tools
	mcpCache.Unlock()
	var items []CatalogItem
	names := make([]string, 0, len(servers))
	for name := range servers {
		names = append(names, name)
	}
	sortStrings(names)
	for _, name := range names {
		st := "configured"
		if status != nil && status[name] != "" {
			st = status[name]
		}
		list := tools[name]
		if len(list) == 0 {
			items = append(items, CatalogItem{
				Name:        name,
				Description: mcpStatusLabel(st),
				Kind:        "mcp",
				Server:      name,
				Status:      st,
			})
			continue
		}
		for _, tool := range list {
			items = append(items, CatalogItem{
				Name:        tool.Name,
				Description: tool.Args,
				Kind:        "mcp",
				Server:      name,
				Status:      st,
			})
		}
	}
	if items == nil {
		items = []CatalogItem{}
	}
	return items
}

func mcpStatusLabel(status string) string {
	switch strings.ToLower(status) {
	case "ready":
		return "Ready"
	case "configured":
		return "Checking connection"
	case "requires_authentication", "requires authentication":
		return "Needs login"
	case "disabled":
		return "Disabled"
	case "unapproved":
		return "Not approved"
	case "":
		return "Checking connection"
	default:
		return status
	}
}

func sortStrings(in []string) {
	for i := 1; i < len(in); i++ {
		j := i
		for j > 0 && in[j] < in[j-1] {
			in[j], in[j-1] = in[j-1], in[j]
			j--
		}
	}
}

func scheduleMcpProbe(home, cwd string) {
	if !mcpProbeEnabled {
		return
	}
	mcpCache.Lock()
	defer mcpCache.Unlock()
	if mcpCache.running || time.Since(mcpCache.at) < 45*time.Second {
		return
	}
	mcpCache.running = true
	go func() {
		defer func() {
			mcpCache.Lock()
			mcpCache.running = false
			mcpCache.at = time.Now()
			mcpCache.Unlock()
		}()
		refreshMcp(home, cwd)
	}()
}

func refreshMcp(home, cwd string) {
	bin := resolveAgentBin("agent")
	if _, err := os.Stat(bin); err != nil {
		return
	}
	if cwd == "" {
		cwd = home
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "mcp", "list")
	cmd.Dir = cwd
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return
	}
	status := map[string]string{}
	var ready []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		id, st, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		id = strings.TrimSpace(id)
		st = strings.TrimSpace(st)
		if id == "" || strings.Contains(id, " ") {
			continue
		}
		status[id] = st
		if strings.EqualFold(st, "ready") {
			ready = append(ready, id)
		}
	}
	tools := map[string][]mcpTool{}
	for _, id := range ready {
		tools[id] = listMcpTools(bin, cwd, id)
	}
	mcpCache.Lock()
	mcpCache.status = status
	mcpCache.tools = tools
	mcpCache.Unlock()
}

func listMcpTools(bin, cwd, id string) []mcpTool {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "mcp", "list-tools", id)
	cmd.Dir = cwd
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return nil
	}
	var tools []mcpTool
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		line = strings.TrimPrefix(line, "- ")
		name := line
		args := ""
		if i := strings.LastIndex(line, "("); i > 0 && strings.HasSuffix(line, ")") {
			name = strings.TrimSpace(line[:i])
			args = strings.TrimSpace(strings.TrimSuffix(line[i+1:], ")"))
		}
		if name == "" {
			continue
		}
		tools = append(tools, mcpTool{Name: name, Args: args})
	}
	return tools
}
