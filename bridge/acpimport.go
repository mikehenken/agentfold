package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ImportAcpSessions adds on-device Cursor ACP chats that this bridge has not stored yet.
func ImportAcpSessions(store *SessionStore, root string) (int, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	known := map[string]bool{}
	for _, sess := range store.List() {
		known[sess.ID] = true
		if sess.AcpSessionID != "" {
			known[sess.AcpSessionID] = true
		}
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		id := e.Name()
		if known[id] {
			continue
		}
		metaBytes, err := os.ReadFile(filepath.Join(root, id, "meta.json"))
		if err != nil {
			continue
		}
		var meta struct {
			Cwd   string `json:"cwd"`
			Title string `json:"title"`
		}
		if json.Unmarshal(metaBytes, &meta) != nil {
			continue
		}
		blobs, err := readSqliteBlobs(filepath.Join(root, id, "store.db"))
		if err != nil {
			blobs = nil
		}
		events := TranscriptFromBlobs(blobs)
		if meta.Title == "" && len(events) == 0 {
			continue
		}
		when := time.Now()
		if info, err := e.Info(); err == nil {
			when = info.ModTime()
		}
		title := meta.Title
		if title == "" {
			title = "Chat"
		}
		preview := ""
		if len(events) > 0 {
			preview = events[len(events)-1].Text
		}
		store.putNew(&Session{
			ID:           id,
			HostID:       "local",
			Cwd:          meta.Cwd,
			Mode:         "agent",
			Status:       "done",
			Title:        title,
			Preview:      preview,
			CreatedAt:    when,
			UpdatedAt:    when,
			Events:       events,
			AcpSessionID: id,
		})
		n++
	}
	return n, nil
}

func TranscriptFromBlobs(blobs [][]byte) []TranscriptEvent {
	var out []TranscriptEvent
	for _, raw := range blobs {
		raw = bytes.TrimSpace(raw)
		if len(raw) == 0 || raw[0] != '{' {
			continue
		}
		var msg struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		}
		if json.Unmarshal(raw, &msg) != nil {
			continue
		}
		switch msg.Role {
		case "user":
			text := userTurnText(msg.Content)
			if text != "" {
				out = append(out, TranscriptEvent{Type: "user", Text: text, At: time.Now()})
			}
		case "assistant":
			text := assistantTurnText(msg.Content)
			if text != "" {
				out = append(out, TranscriptEvent{Type: "assistant", Text: text, At: time.Now()})
			}
		}
	}
	return out
}

func userTurnText(content json.RawMessage) string {
	var asString string
	if json.Unmarshal(content, &asString) == nil {
		return ""
	}
	return extractUserQuery(joinedTextParts(content))
}

func assistantTurnText(content json.RawMessage) string {
	return joinedTextParts(content)
}

func joinedTextParts(content json.RawMessage) string {
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(content, &parts) != nil {
		return ""
	}
	var b strings.Builder
	for _, p := range parts {
		if p.Type != "text" || strings.TrimSpace(p.Text) == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(p.Text)
	}
	return strings.TrimSpace(b.String())
}

func extractUserQuery(s string) string {
	const open = "<user_query>"
	const closeTag = "</user_query>"
	i := strings.LastIndex(s, open)
	if i < 0 {
		return strings.TrimSpace(s)
	}
	rest := s[i+len(open):]
	j := strings.Index(rest, closeTag)
	if j < 0 {
		return strings.TrimSpace(rest)
	}
	return strings.TrimSpace(rest[:j])
}

func readSqliteBlobs(path string) ([][]byte, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	cmd := exec.Command("python3", "-c", `
import sqlite3, sys, base64
con = sqlite3.connect(sys.argv[1])
try:
    rows = con.execute("SELECT data FROM blobs ORDER BY rowid")
except Exception:
    sys.exit(0)
for (data,) in rows:
    raw = data if isinstance(data, (bytes, bytearray)) else str(data).encode()
    sys.stdout.buffer.write(base64.b64encode(raw) + b"\n")
`, path)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var blobs [][]byte
	for _, line := range bytes.Split(out, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(string(line))
		if err != nil {
			continue
		}
		blobs = append(blobs, raw)
	}
	return blobs, nil
}
