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

// ImportCursorChats lists Cursor CLI chats on this device that were not started
// in Agentfold, and links them so ACP session/load can resume them.
func ImportCursorChats(store *SessionStore, chatsRoot, acpRoot string) (int, error) {
	workspaces, err := os.ReadDir(chatsRoot)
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
	for _, ws := range workspaces {
		if !ws.IsDir() {
			continue
		}
		chats, err := os.ReadDir(filepath.Join(chatsRoot, ws.Name()))
		if err != nil {
			continue
		}
		for _, chat := range chats {
			if !chat.IsDir() {
				continue
			}
			id := chat.Name()
			if known[id] {
				continue
			}
			dir := filepath.Join(chatsRoot, ws.Name(), id)
			metaBytes, err := os.ReadFile(filepath.Join(dir, "meta.json"))
			if err != nil {
				continue
			}
			var meta struct {
				Cwd             string `json:"cwd"`
				Title           string `json:"title"`
				HasConversation bool   `json:"hasConversation"`
				CreatedAtMs     int64  `json:"createdAtMs"`
				UpdatedAtMs     int64  `json:"updatedAtMs"`
			}
			if json.Unmarshal(metaBytes, &meta) != nil || !meta.HasConversation || meta.Cwd == "" {
				continue
			}
			title := strings.TrimSpace(meta.Title)
			if title == "" {
				title = firstPrompt(filepath.Join(dir, "prompt_history.json"))
			}
			if title == "" {
				title = "Chat"
			}
			if len(title) > 48 {
				title = title[:48]
			}
			if err := linkChatForResume(acpRoot, id, dir, meta.Cwd, title); err != nil {
				continue
			}
			blobs, err := readRoleBlobs(filepath.Join(dir, "store.db"))
			if err != nil {
				blobs = nil
			}
			events := capTail(TranscriptFromBlobs(blobs), 30)
			updated := millisOrNow(meta.UpdatedAtMs)
			created := millisOrNow(meta.CreatedAtMs)
			preview := ""
			if len(events) > 0 {
				preview = events[len(events)-1].Text
				if len(preview) > 80 {
					preview = preview[:80]
				}
			}
			store.putNew(&Session{
				ID:           id,
				HostID:       "local",
				Cwd:          meta.Cwd,
				Mode:         "agent",
				Status:       "done",
				Title:        title,
				Preview:      preview,
				CreatedAt:    created,
				UpdatedAt:    updated,
				Events:       events,
				AcpSessionID: id,
			})
			known[id] = true
			n++
		}
	}
	return n, nil
}

func linkChatForResume(acpRoot, id, srcDir, cwd, title string) error {
	dest := filepath.Join(acpRoot, id)
	dbLink := filepath.Join(dest, "store.db")
	if st, err := os.Lstat(dbLink); err == nil && st.Mode()&os.ModeSymlink == 0 {
		return nil
	}
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return err
	}
	for _, name := range []string{"store.db", "store.db-wal", "store.db-shm"} {
		src := filepath.Join(srcDir, name)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		dst := filepath.Join(dest, name)
		if _, err := os.Lstat(dst); os.IsNotExist(err) {
			if err := os.Symlink(src, dst); err != nil {
				return err
			}
		}
	}
	body, err := json.Marshal(map[string]any{
		"schemaVersion": 1,
		"cwd":           cwd,
		"title":         title,
	})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dest, "meta.json"), body, 0o600)
}

func firstPrompt(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var prompts []string
	if json.Unmarshal(b, &prompts) != nil || len(prompts) == 0 {
		return ""
	}
	line := strings.TrimSpace(prompts[0])
	if i := strings.IndexAny(line, "\r\n"); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	return line
}

func millisOrNow(ms int64) time.Time {
	if ms <= 0 {
		return time.Now()
	}
	return time.UnixMilli(ms)
}

func capTail(events []TranscriptEvent, n int) []TranscriptEvent {
	if n <= 0 || len(events) <= n {
		return events
	}
	return append([]TranscriptEvent(nil), events[len(events)-n:]...)
}

func readRoleBlobs(path string) ([][]byte, error) {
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
    if raw.startswith(b'{"role":"user"') or raw.startswith(b'{"role":"assistant"'):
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
