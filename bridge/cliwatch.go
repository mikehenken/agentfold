package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// watchCursorCLI copies new Cursor CLI transcript blobs into Agentfold sessions
// and marks a session running while that store is being written, even when the
// turn was not started by the app.
func watchCursorCLI(store *SessionStore, srv *Server, chatsRoot string) {
	w := &cliWatch{store: store, srv: srv, root: chatsRoot, paths: map[string]string{}, seen: map[string]int64{}}
	w.tick()
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for range t.C {
		w.tick()
	}
}

type cliWatch struct {
	store *SessionStore
	srv   *Server
	root  string
	paths map[string]string
	seen  map[string]int64
}

func (w *cliWatch) tick() {
	w.refreshPaths()
	for _, head := range w.store.Heads() {
		path := w.paths[head.Acp]
		if path == "" {
			path = w.paths[head.ID]
		}
		if path == "" {
			continue
		}
		mt := newestMod(path)
		age := time.Since(mt)
		driving := w.srv != nil && w.srv.driving(head.ID)
		if driving {
			if max := cliMaxRow(path); max > head.CliRow {
				w.store.SetCliRow(head.ID, max)
			}
			w.seen[head.ID] = mt.UnixNano()
			continue
		}
		if head.CliRow > 0 && w.seen[head.ID] == mt.UnixNano() {
			if age > 20*time.Second {
				w.store.NoteCli(head.ID, false)
			}
			continue
		}
		w.pull(head, path)
		w.seen[head.ID] = mt.UnixNano()
		w.store.NoteCli(head.ID, age < 8*time.Second)
	}
}

func (w *cliWatch) pull(head SessionHead, path string) {
	since := head.CliRow
	limit := 30
	if since == 0 {
		if anchor := w.store.LastAnchor(head.ID); anchor != "" {
			if found := cliFindRow(path, anchor); found > 0 {
				since = found
			}
		}
		if since == 0 {
			since = -1
			limit = 12
		}
	}
	max, blobs := cliBlobsSince(path, since, limit)
	var evs []TranscriptEvent
	var last int64
	now := time.Now()
	for _, b := range blobs {
		last = b.row
		evs = append(evs, eventsFromCliBlob(b.raw, now)...)
	}
	row := max
	if since > 0 && len(blobs) >= limit && last > 0 {
		row = last
	}
	if len(evs) == 0 {
		if row > head.CliRow {
			w.store.SetCliRow(head.ID, row)
		}
		return
	}
	w.store.AppendCli(head.ID, evs, row)
}

func (w *cliWatch) refreshPaths() {
	workspaces, err := os.ReadDir(w.root)
	if err != nil {
		return
	}
	for _, ws := range workspaces {
		if !ws.IsDir() {
			continue
		}
		chats, err := os.ReadDir(filepath.Join(w.root, ws.Name()))
		if err != nil {
			continue
		}
		for _, chat := range chats {
			if !chat.IsDir() {
				continue
			}
			db := filepath.Join(w.root, ws.Name(), chat.Name(), "store.db")
			st, err := os.Stat(db)
			if err != nil {
				continue
			}
			if prev := w.paths[chat.Name()]; prev != "" {
				if newestMod(prev).After(st.ModTime()) {
					continue
				}
			}
			w.paths[chat.Name()] = db
		}
	}
}

func newestMod(db string) time.Time {
	var latest time.Time
	for _, name := range []string{db, db + "-wal"} {
		st, err := os.Stat(name)
		if err != nil {
			continue
		}
		if st.ModTime().After(latest) {
			latest = st.ModTime()
		}
	}
	return latest
}

type cliBlob struct {
	row int64
	raw []byte
}

func cliMaxRow(path string) int64 {
	max, _ := cliBlobsSince(path, 1<<62, 0)
	return max
}

func cliBlobsSince(path string, since int64, limit int) (int64, []cliBlob) {
	out, err := exec.Command("python3", "-c", cliReadPy, path, strconv.FormatInt(since, 10), strconv.Itoa(limit)).Output()
	if err != nil {
		return 0, nil
	}
	var max int64
	var blobs []cliBlob
	for _, line := range bytes.Split(out, []byte("\n")) {
		if bytes.HasPrefix(line, []byte("MAX ")) {
			max, _ = strconv.ParseInt(string(line[4:]), 10, 64)
			continue
		}
		if !bytes.HasPrefix(line, []byte("BLOB ")) {
			continue
		}
		rest := line[5:]
		sp := bytes.IndexByte(rest, ' ')
		if sp < 0 {
			continue
		}
		row, err := strconv.ParseInt(string(rest[:sp]), 10, 64)
		if err != nil {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(string(rest[sp+1:]))
		if err != nil {
			continue
		}
		blobs = append(blobs, cliBlob{row: row, raw: raw})
	}
	return max, blobs
}

func cliFindRow(path, needle string) int64 {
	cmd := exec.Command("python3", "-c", cliFindPy, path)
	cmd.Stdin = strings.NewReader(needle)
	out, err := cmd.Output()
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	return n
}

const cliReadPy = `
import sqlite3, sys, base64
path, since, limit = sys.argv[1], int(sys.argv[2]), int(sys.argv[3])
con = sqlite3.connect("file:"+path+"?mode=ro", uri=True)
row = con.execute("select max(rowid) from blobs").fetchone()
print("MAX", row[0] or 0)
if limit <= 0:
    sys.exit(0)
if since < 0:
    q = "select rowid, data from (select rowid, data from blobs where substr(CAST(data AS TEXT),1,8)=? order by rowid desc limit ?) order by rowid"
    rows = con.execute(q, ('{"role":', limit))
else:
    q = "select rowid, data from blobs where rowid>? and substr(CAST(data AS TEXT),1,8)=? order by rowid limit ?"
    rows = con.execute(q, (since, '{"role":', limit))
for rid, data in rows:
    raw = bytes(data)
    if len(raw) > 80000:
        raw = raw[:80000]
    sys.stdout.buffer.write(b"BLOB "+str(rid).encode()+b" "+base64.b64encode(raw)+b"\n")
`

const cliFindPy = `
import sqlite3, sys
path = sys.argv[1]
needle = sys.stdin.buffer.read()
if not needle:
    print(0)
    sys.exit(0)
con = sqlite3.connect("file:"+path+"?mode=ro", uri=True)
q = "select rowid, data from blobs where substr(CAST(data AS TEXT),1,8)=? order by rowid desc limit 400"
rows = list(con.execute(q, ('{"role":',)))
for rid, data in rows:
    raw = bytes(data)
    if raw.startswith(b'{"role":"user"') and needle in raw:
        print(rid)
        sys.exit(0)
for rid, data in rows:
    if needle in bytes(data):
        print(rid)
        sys.exit(0)
print(0)
`

func eventsFromCliBlob(raw []byte, at time.Time) []TranscriptEvent {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' {
		return nil
	}
	var msg struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(raw, &msg) != nil {
		return nil
	}
	switch msg.Role {
	case "user":
		text := clipText(userTurnText(msg.Content), 2000)
		if text == "" {
			return nil
		}
		return []TranscriptEvent{{Type: "user", Text: text, At: at}}
	case "assistant":
		return assistantCliParts(msg.Content, at)
	case "tool":
		return toolCliParts(msg.Content, at)
	default:
		return nil
	}
}

type cliPart struct {
	Type       string          `json:"type"`
	Text       string          `json:"text"`
	ToolName   string          `json:"toolName"`
	Args       json.RawMessage `json:"args"`
	Result     json.RawMessage `json:"result"`
	ToolCallID string          `json:"toolCallId"`
}

func assistantCliParts(content json.RawMessage, at time.Time) []TranscriptEvent {
	var parts []cliPart
	if json.Unmarshal(content, &parts) != nil {
		return nil
	}
	var out []TranscriptEvent
	var said strings.Builder
	for _, p := range parts {
		switch p.Type {
		case "reasoning":
			text := clipText(p.Text, 4000)
			if text == "" {
				continue
			}
			out = append(out, TranscriptEvent{Type: "tool", Kind: "agent_thought_chunk", Text: text, At: at})
		case "text":
			if strings.TrimSpace(p.Text) == "" {
				continue
			}
			if said.Len() > 0 {
				said.WriteByte('\n')
			}
			said.WriteString(p.Text)
		case "tool-call":
			name, cmd := cliTool(p)
			out = append(out, TranscriptEvent{
				Type:    "activity",
				Kind:    cliKind(name),
				Text:    cmd,
				Command: cmd,
				ToolID:  p.ToolCallID,
				Status:  "in_progress",
				At:      at,
			})
		}
	}
	if text := clipText(said.String(), 4000); text != "" {
		out = append(out, TranscriptEvent{Type: "assistant", Text: text, At: at})
	}
	return out
}

func toolCliParts(content json.RawMessage, at time.Time) []TranscriptEvent {
	var parts []cliPart
	if json.Unmarshal(content, &parts) != nil {
		return nil
	}
	var out []TranscriptEvent
	for _, p := range parts {
		if p.Type != "tool-result" {
			continue
		}
		text := clipText(rawJSONText(p.Result), 1500)
		if text == "" {
			continue
		}
		out = append(out, TranscriptEvent{
			Type:    "activity",
			Kind:    "result",
			Text:    oneLine(text),
			Command: p.ToolName,
			Output:  text,
			ToolID:  p.ToolCallID,
			Status:  "completed",
			At:      at,
		})
	}
	return out
}

func cliTool(p cliPart) (string, string) {
	var args struct {
		Command     string `json:"command"`
		Path        string `json:"path"`
		Description string `json:"description"`
		Pattern     string `json:"pattern"`
	}
	_ = json.Unmarshal(p.Args, &args)
	cmd := args.Command
	if cmd == "" {
		cmd = args.Path
	}
	if cmd == "" {
		cmd = args.Pattern
	}
	if cmd == "" {
		cmd = args.Description
	}
	if cmd == "" {
		cmd = p.ToolName
	}
	return p.ToolName, clipText(cmd, 240)
}

func cliKind(name string) string {
	switch strings.ToLower(name) {
	case "shell":
		return "execute"
	case "read", "readfile":
		return "read"
	case "grep", "glob", "semsearch", "ls":
		return "search"
	case "delete":
		return "delete"
	case "edit", "strreplace", "write":
		return "edit"
	default:
		return "tool"
	}
}

func rawJSONText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}
