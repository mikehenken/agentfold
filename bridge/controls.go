package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const summarizeText = "Summarize this session. Keep the recap short: decisions, paths, and unfinished work."

func sanitizeWorktreeName(raw string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		}
	}
	name := b.String()
	if len(name) > 40 {
		name = name[:40]
	}
	return name
}

func cleanDirs(paths []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		resolved, err := openAllowed(p)
		if err != nil {
			return nil, err
		}
		st, err := os.Stat(resolved)
		if err != nil || !st.IsDir() {
			return nil, fmt.Errorf("not a folder")
		}
		if seen[resolved] {
			continue
		}
		seen[resolved] = true
		out = append(out, resolved)
	}
	return out, nil
}

func addWorktree(cwd, name string) (string, error) {
	name = sanitizeWorktreeName(name)
	if name == "" {
		return "", fmt.Errorf("name the worktree with letters, digits, or dashes")
	}
	topOut, err := exec.Command("git", "-C", cwd, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("this folder is not a git repo")
	}
	top := strings.TrimSpace(string(topOut))
	dest := filepath.Join(filepath.Dir(top), filepath.Base(top)+"-"+name)
	cmd := exec.Command("git", "-C", top, "worktree", "add", "-b", name, dest)
	raw, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(raw))
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 400 {
			msg = msg[:400]
		}
		return "", fmt.Errorf("%s", msg)
	}
	return dest, nil
}

func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method", 405)
		return
	}
	path := r.URL.Query().Get("path")
	if r.URL.Query().Get("image") == "1" {
		mime, data, err := readImage(path)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]string{"mime": mime, "data": data})
		return
	}
	body, err := readFileText(path)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	writeJSON(w, body)
}

func probeAgentLogin(bin string) (ok, known bool) {
	bin = resolveAgentBin(bin)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "status")
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil || strings.TrimSpace(string(out)) == "" {
		return false, false
	}
	return loginTextMeansSignedIn(string(out), err), true
}

func loginTextMeansSignedIn(raw string, err error) bool {
	text := strings.ToLower(strings.TrimSpace(raw))
	if text == "" {
		return false
	}
	for _, phrase := range []string{"not logged", "not signed", "please log in", "run agent login", "authentication required"} {
		if strings.Contains(text, phrase) {
			return false
		}
	}
	if err != nil && !strings.Contains(text, "logged in") {
		return false
	}
	return true
}

func (s *Server) account(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method", 405)
		return
	}
	bin := resolveAgentBin(s.AgentBin)
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "status")
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil && text == "" {
		text = "Account status is unavailable"
	}
	if len(text) > 4000 {
		text = text[:4000]
	}
	writeJSON(w, map[string]string{"text": text})
}

func (s *Server) summarize(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	_, gen := s.preparePrompt(id, false)
	s.Store.Append(id, TranscriptEvent{Type: "user", Text: summarizeText, At: time.Now()})
	s.Store.SetStatus(id, "running")
	s.publish(id, map[string]any{"type": "user", "text": summarizeText})
	if s.Mock {
		go s.mockReply(id, summarizeText)
	} else {
		go s.realPrompt(id, summarizeText, nil, gen, false)
	}
	writeJSON(w, map[string]string{"ok": "accepted"})
}

func (s *Server) worktree(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	sess := s.Store.Get(id)
	if sess == nil {
		http.NotFound(w, r)
		return
	}
	dest, err := addWorktree(sess.Cwd, body.Name)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	created := s.Store.Create(sess.HostID, dest, sess.Mode)
	if sess.Model != "" {
		s.Store.SetModel(created.ID, sess.Model)
	}
	if sess.Approval != "" {
		s.Store.SetApproval(created.ID, sess.Approval)
	}
	s.Store.SetMultitask(created.ID, sess.Multitask)
	if len(sess.ExtraDirs) > 0 {
		s.Store.SetExtraDirs(created.ID, sess.ExtraDirs)
	}
	writeJSON(w, forClient(s.Store.Get(created.ID)))
}
