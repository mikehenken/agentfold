package main

import (
	"os"
	"path/filepath"
	"strings"
)

type CatalogItem struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Kind        string `json:"kind"`
	Server      string `json:"server,omitempty"`
	Status      string `json:"status,omitempty"`
}

func ScanCatalog(home, cwd string) (skills, agents []CatalogItem) {
	seenS := map[string]bool{}
	seenA := map[string]bool{}
	addSkill := func(it CatalogItem) {
		if it.Name == "" || seenS[it.Name] {
			return
		}
		seenS[it.Name] = true
		it.Kind = "skill"
		skills = append(skills, it)
	}
	addAgent := func(it CatalogItem) {
		if it.Name == "" || seenA[it.Name] {
			return
		}
		seenA[it.Name] = true
		it.Kind = "subagent"
		agents = append(agents, it)
	}

	for _, b := range builtinSubagents() {
		addAgent(b)
	}
	roots := []string{home}
	if cwd != "" && cwd != home {
		roots = append(roots, cwd)
	}
	for _, root := range roots {
		for _, rel := range []string{".agents/skills", ".cursor/skills", ".claude/skills"} {
			scanSkills(filepath.Join(root, rel), addSkill)
		}
		for _, rel := range []string{".cursor/agents", ".claude/agents", ".agents/agents"} {
			scanAgents(filepath.Join(root, rel), addAgent)
		}
	}
	if skills == nil {
		skills = []CatalogItem{}
	}
	if agents == nil {
		agents = []CatalogItem{}
	}
	return skills, agents
}

func builtinSubagents() []CatalogItem {
	return []CatalogItem{
		{Name: "explore", Description: "Fast read-only search across the codebase"},
		{Name: "generalPurpose", Description: "General research and multi-step work"},
		{Name: "shell", Description: "Run commands and inspect their output"},
		{Name: "bugbot", Description: "Review local changes for bugs"},
		{Name: "security-review", Description: "Review changes for security issues"},
		{Name: "ci-investigator", Description: "Investigate a failing CI check"},
	}
}

func scanSkills(dir string, add func(CatalogItem)) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		path := filepath.Join(dir, e.Name(), "SKILL.md")
		name, desc := readFront(path)
		if name == "" {
			name = e.Name()
		}
		if _, err := os.Stat(path); err != nil {
			continue
		}
		add(CatalogItem{Name: name, Description: desc})
	}
}

func scanAgents(dir string, add func(CatalogItem)) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		name, desc := readFront(path)
		if name == "" {
			name = strings.TrimSuffix(e.Name(), ".md")
		}
		add(CatalogItem{Name: name, Description: desc})
	}
}

func readFront(path string) (name, desc string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", ""
	}
	text := string(b)
	if len(text) > 4000 {
		text = text[:4000]
	}
	if !strings.HasPrefix(text, "---") {
		return "", ""
	}
	rest := text[3:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return "", ""
	}
	for _, line := range strings.Split(rest[:end], "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "name:") {
			name = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "name:")), `"'`)
		}
		if strings.HasPrefix(line, "description:") {
			desc = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "description:")), `"'`)
		}
	}
	return name, desc
}
