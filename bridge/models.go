package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type ModelChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var modelProbeEnabled = true

var modelCache struct {
	sync.Mutex
	at      time.Time
	models  []ModelChoice
	running bool
}

func normModel(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func modelTokens(s string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		out = append(out, cur.String())
		cur.Reset()
	}
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			cur.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return out
}

func tokensCover(have, need []string) bool {
	bag := map[string]int{}
	for _, t := range have {
		bag[t]++
	}
	for _, t := range need {
		if bag[t] == 0 {
			return false
		}
		bag[t]--
	}
	return true
}

// resolveAcpModel maps a CLI slug such as grok-4.7-high onto the id ACP will accept.
// The CLI list and the session model list use different ids for the same choice.
func splitModelSlug(slug string, ids []string) (base, effort string, fast *bool, ok bool) {
	if slug == "" || slug == "auto" {
		return "", "", nil, false
	}
	for _, id := range ids {
		if id == slug {
			return id, "", nil, true
		}
	}
	best := ""
	for _, id := range ids {
		if id == "" || id == "auto" || id == "default" {
			continue
		}
		if strings.HasPrefix(slug, id+"-") && len(id) > len(best) {
			best = id
		}
	}
	if best == "" {
		return "", "", nil, false
	}
	for _, part := range strings.Split(strings.TrimPrefix(slug, best+"-"), "-") {
		switch part {
		case "fast":
			on := true
			fast = &on
		case "low", "medium", "high", "xhigh", "max":
			effort = part
		default:
			return "", "", nil, false
		}
	}
	if effort != "" && fast == nil {
		off := false
		fast = &off
	}
	return best, effort, fast, true
}

type acpConfigOption struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Options  []struct {
		Value string `json:"value"`
	} `json:"options"`
}

func configOptionsFrom(raw []byte) []acpConfigOption {
	var res struct {
		ConfigOptions []acpConfigOption `json:"configOptions"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &res) != nil {
		return nil
	}
	return res.ConfigOptions
}

func optionAccepting(opts []acpConfigOption, value string, keys ...string) string {
	for _, opt := range opts {
		match := false
		for _, key := range keys {
			if opt.ID == key || opt.Category == key || strings.EqualFold(opt.Name, key) {
				match = true
				break
			}
		}
		if !match {
			continue
		}
		for _, choice := range opt.Options {
			if choice.Value == value {
				return opt.ID
			}
		}
	}
	return ""
}

func resolveAcpModel(requested string, models []ModelChoice) (string, bool) {
	want := normModel(requested)
	if want == "" || want == "auto" || len(models) == 0 {
		return "", false
	}
	for _, m := range models {
		if m.ID == "" {
			continue
		}
		if m.ID == requested || normModel(m.ID) == want || normModel(m.Name) == want {
			return m.ID, true
		}
	}
	req := modelTokens(requested)
	best := ""
	bestMissing := 3
	bestCover := 0
	for _, m := range models {
		if m.ID == "" {
			continue
		}
		name := modelTokens(m.Name)
		if len(name) < 3 || !tokensCover(req, name) {
			continue
		}
		missing := len(req) - len(name)
		if missing < 0 || missing > 1 {
			continue
		}
		if missing < bestMissing || (missing == bestMissing && len(name) > bestCover) {
			bestMissing = missing
			bestCover = len(name)
			best = m.ID
		}
	}
	if best == "" {
		return "", false
	}
	return best, true
}

type wireModel struct {
	ID      string `json:"id"`
	ModelID string `json:"modelId"`
	Value   string `json:"value"`
	Name    string `json:"name"`
}

func (w wireModel) choiceID() string {
	if w.ModelID != "" {
		return w.ModelID
	}
	if w.Value != "" {
		return w.Value
	}
	return w.ID
}

func modelsFromResult(raw []byte) []ModelChoice {
	var res struct {
		Models struct {
			Available []wireModel `json:"availableModels"`
		} `json:"models"`
		ConfigOptions []struct {
			ID      string      `json:"id"`
			Options []wireModel `json:"options"`
		} `json:"configOptions"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &res) != nil {
		return nil
	}
	out := make([]ModelChoice, 0, len(res.Models.Available))
	seen := map[string]bool{}
	add := func(id, name string) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, ModelChoice{ID: id, Name: name})
	}
	for _, m := range res.Models.Available {
		add(m.choiceID(), m.Name)
	}
	if len(out) == 0 {
		for _, opt := range res.ConfigOptions {
			if opt.ID != "model" {
				continue
			}
			for _, choice := range opt.Options {
				add(choice.choiceID(), choice.Name)
			}
		}
	}
	return out
}

func parseModelList(text string) []ModelChoice {
	var out []ModelChoice
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		id, name, ok := strings.Cut(line, " - ")
		if !ok {
			continue
		}
		id = strings.TrimSpace(id)
		name = strings.TrimSpace(name)
		if id == "" || strings.Contains(id, " ") || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, ModelChoice{ID: id, Name: name})
	}
	if out == nil {
		out = []ModelChoice{}
	}
	return out
}

func cachedModels() []ModelChoice {
	modelCache.Lock()
	defer modelCache.Unlock()
	if modelCache.models == nil {
		return []ModelChoice{}
	}
	return append([]ModelChoice(nil), modelCache.models...)
}

func scheduleModels() {
	if !modelProbeEnabled {
		return
	}
	modelCache.Lock()
	defer modelCache.Unlock()
	if modelCache.running || time.Since(modelCache.at) < 2*time.Minute {
		return
	}
	modelCache.running = true
	go func() {
		defer func() {
			modelCache.Lock()
			modelCache.running = false
			modelCache.at = time.Now()
			modelCache.Unlock()
		}()
		bin := resolveAgentBin("agent")
		if _, err := os.Stat(bin); err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, bin, "models").Output()
		if err != nil && len(out) == 0 {
			return
		}
		models := parseModelList(string(out))
		if len(models) == 0 {
			return
		}
		modelCache.Lock()
		modelCache.models = models
		modelCache.Unlock()
	}()
}
