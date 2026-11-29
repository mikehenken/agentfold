package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	childScanMu   sync.Mutex
	childScanAt   time.Time
	childScanRoot string
	childScan     []childInfo
)

type childInfo struct {
	ID        string
	Title     string
	Type      string
	Parent    string
	Tool      string
	Dir       string
	Cwd       string
	UpdatedAt time.Time
}

func cursorChatsRoot() string {
	if v := os.Getenv("AGENTFOLD_CHATS"); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cursor", "chats")
}

func cursorAcpRoot() string {
	if v := os.Getenv("AGENTFOLD_ACP"); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cursor", "acp-sessions")
}

func scanSubagents(root string) []childInfo {
	workspaces, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []childInfo
	for _, ws := range workspaces {
		if !ws.IsDir() {
			continue
		}
		chats, err := os.ReadDir(filepath.Join(root, ws.Name()))
		if err != nil {
			continue
		}
		for _, chat := range chats {
			if !chat.IsDir() {
				continue
			}
			dir := filepath.Join(root, ws.Name(), chat.Name())
			metaBytes, err := os.ReadFile(filepath.Join(dir, "meta.json"))
			if err != nil {
				continue
			}
			var meta struct {
				Cwd         string `json:"cwd"`
				IsSubagent  bool   `json:"isSubagent"`
				UpdatedAtMs int64  `json:"updatedAtMs"`
			}
			if json.Unmarshal(metaBytes, &meta) != nil || !meta.IsSubagent {
				continue
			}
			info, err := readChildInfo(filepath.Join(dir, "store.db"))
			if err != nil {
				info = childInfo{Title: "Subagent"}
			}
			info.ID = chat.Name()
			info.Dir = dir
			info.Cwd = meta.Cwd
			if meta.UpdatedAtMs > 0 {
				info.UpdatedAt = time.UnixMilli(meta.UpdatedAtMs)
			}
			if genericTitle(info.Title, info.Type) {
				if blobs, err := readRoleBlobs(filepath.Join(dir, "store.db")); err == nil {
					for _, ev := range TranscriptFromBlobs(blobs) {
						if ev.Type == "user" && strings.TrimSpace(ev.Text) != "" {
							info.Title = oneLine(ev.Text)
							break
						}
					}
				}
			}
			if info.Title == "" {
				info.Title = "Subagent"
			}
			if len(info.Title) > 42 {
				info.Title = info.Title[:42]
			}
			out = append(out, info)
		}
	}
	return out
}

func readChildInfo(dbPath string) (childInfo, error) {
	if _, err := os.Stat(dbPath); err != nil {
		return childInfo{}, err
	}
	cmd := exec.Command("python3", "-c", `
import json, sqlite3, sys
con = sqlite3.connect(sys.argv[1])
row = con.execute("select value from meta limit 1").fetchone()
if not row:
    sys.exit(0)
v = row[0]
if isinstance(v, (bytes, bytearray)):
    v = v.decode()
v = str(v).strip()
if not v.startswith("{") and not v.startswith("["):
    try:
        v = bytes.fromhex(v).decode()
    except Exception:
        sys.exit(0)
obj = json.loads(v)
info = obj.get("subagentInfo") or {}
tool = info.get("toolCallId") or ""
tool = tool.split("\n", 1)[0]
json.dump({
    "name": obj.get("name") or "",
    "type": info.get("typeName") or "",
    "parent": info.get("parentAgentId") or "",
    "tool": tool,
}, sys.stdout)
`, dbPath)
	out, err := cmd.Output()
	if err != nil {
		return childInfo{}, err
	}
	var parsed struct {
		Name   string `json:"name"`
		Type   string `json:"type"`
		Parent string `json:"parent"`
		Tool   string `json:"tool"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return childInfo{}, err
	}
	title := strings.TrimSpace(parsed.Name)
	if title == "" || strings.EqualFold(title, "New Agent") {
		if parsed.Type != "" {
			title = parsed.Type
		} else {
			title = "Subagent"
		}
	}
	return childInfo{Title: title, Type: parsed.Type, Parent: parsed.Parent, Tool: parsed.Tool}, nil
}

func cachedSubagents() []childInfo {
	root := cursorChatsRoot()
	childScanMu.Lock()
	defer childScanMu.Unlock()
	if childScanRoot == root && time.Since(childScanAt) < 30*time.Second {
		return childScan
	}
	childScan = scanSubagents(root)
	childScanRoot = root
	childScanAt = time.Now()
	return childScan
}

func childrenOf(parentAcp string) []childInfo {
	if parentAcp == "" {
		return nil
	}
	var mine []childInfo
	for _, kid := range cachedSubagents() {
		if kid.Parent == parentAcp {
			mine = append(mine, kid)
		}
	}
	return mine
}

func attachChildren(sess *Session) {
	if sess == nil {
		return
	}
	parent := sess.AcpSessionID
	if parent == "" {
		parent = sess.ID
	}
	kids := childrenOf(parent)
	refs := make([]ChildRef, 0, len(kids)+4)
	for _, kid := range kids {
		refs = append(refs, ChildRef{ID: kid.ID, Title: kid.Title, Type: kid.Type, UpdatedAt: kid.UpdatedAt})
	}
	for i := range sess.Events {
		ev := &sess.Events[i]
		if ev.Kind != "subagent" {
			continue
		}
		if ev.ChildSession == "" {
			for _, kid := range kids {
				if toolMatch(ev.ToolID, kid.Tool) {
					ev.ChildSession = kid.ID
					break
				}
			}
		}
		if subagentListed(ev, kids) {
			continue
		}
		title := oneLine(ev.Text)
		if title == "" {
			title = "Subagent"
		}
		refs = append(refs, ChildRef{ID: ev.ChildSession, Title: title, Type: ev.Status})
	}
	sortChildrenNewestFirst(refs)
	sess.Children = refs
}

// sortChildrenNewestFirst orders by updatedAt descending. Children with no
// time stay after those with a time, in their existing order.
func sortChildrenNewestFirst(refs []ChildRef) {
	sort.SliceStable(refs, func(i, j int) bool {
		a, b := refs[i].UpdatedAt, refs[j].UpdatedAt
		aMissing, bMissing := a.IsZero(), b.IsZero()
		if aMissing != bMissing {
			return !aMissing
		}
		if aMissing {
			return false
		}
		return a.After(b)
	})
}

func subagentListed(ev *TranscriptEvent, kids []childInfo) bool {
	if ev.ChildSession != "" {
		for _, kid := range kids {
			if kid.ID == ev.ChildSession {
				return true
			}
		}
	}
	for _, kid := range kids {
		if toolMatch(ev.ToolID, kid.Tool) {
			return true
		}
	}
	return false
}

func toolMatch(eventTool, childTool string) bool {
	if eventTool == "" || childTool == "" {
		return false
	}
	if toolPartMatch(eventTool, childTool) {
		return true
	}
	for _, part := range strings.Split(eventTool, "\n") {
		part = strings.TrimSpace(part)
		if part != "" && toolPartMatch(part, childTool) {
			return true
		}
	}
	for _, part := range strings.Split(childTool, "\n") {
		part = strings.TrimSpace(part)
		if part != "" && toolPartMatch(eventTool, part) {
			return true
		}
	}
	return false
}

func toolPartMatch(a, b string) bool {
	return a == b || strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

func (s *Server) openChild(w http.ResponseWriter, r *http.Request, parentID string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.ID) == "" {
		http.Error(w, "missing child", 400)
		return
	}
	parent := s.Store.Get(parentID)
	if parent == nil {
		http.NotFound(w, r)
		return
	}
	childID := strings.TrimSpace(body.ID)
	if !childOf(parent, childID) {
		http.Error(w, "that session is not a subagent of this chat", 400)
		return
	}
	sess, err := ensureChildSession(s.Store, parent, childID)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	writeJSON(w, forClient(sess))
}

func childOf(parent *Session, childID string) bool {
	parentKey := parent.AcpSessionID
	if parentKey == "" {
		parentKey = parent.ID
	}
	for _, kid := range childrenOf(parentKey) {
		if kid.ID == childID {
			return true
		}
	}
	return false
}

func findSessionByAcp(store *SessionStore, id string) *Session {
	if store == nil || id == "" {
		return nil
	}
	if sess := store.Get(id); sess != nil {
		return sess
	}
	for _, sess := range store.List() {
		if sess.AcpSessionID == id {
			return sess
		}
	}
	return nil
}

func ensureChildSession(store *SessionStore, parent *Session, childID string) (*Session, error) {
	if existing := findSessionByAcp(store, childID); existing != nil {
		return existing, nil
	}
	var info childInfo
	found := false
	parentKey := ""
	if parent != nil {
		parentKey = parent.AcpSessionID
		if parentKey == "" {
			parentKey = parent.ID
		}
	}
	for _, kid := range childrenOf(parentKey) {
		if kid.ID == childID {
			info = kid
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("subagent session was not found")
	}
	cwd := info.Cwd
	if cwd == "" && parent != nil {
		cwd = parent.Cwd
	}
	if cwd == "" {
		cwd, _ = os.UserHomeDir()
	}
	title := info.Title
	var events []TranscriptEvent
	if blobs, err := readRoleBlobs(filepath.Join(info.Dir, "store.db")); err == nil {
		events = capTail(TranscriptFromBlobs(blobs), 40)
	}
	if genericTitle(title, info.Type) {
		for _, ev := range events {
			if ev.Type == "user" && strings.TrimSpace(ev.Text) != "" {
				title = oneLine(ev.Text)
				break
			}
		}
	}
	if title == "" {
		title = "Subagent"
	}
	if len(title) > 48 {
		title = title[:48]
	}
	_ = linkChatForResume(cursorAcpRoot(), childID, info.Dir, cwd, title)
	now := time.Now()
	store.putNew(&Session{
		ID:           childID,
		HostID:       "local",
		Cwd:          cwd,
		Mode:         "agent",
		Status:       "done",
		Title:        title,
		Preview:      info.Type,
		CreatedAt:    now,
		UpdatedAt:    now,
		Events:       events,
		AcpSessionID: childID,
	})
	created := store.Get(childID)
	if created == nil {
		return nil, fmt.Errorf("could not open the subagent session")
	}
	return created, nil
}

func genericTitle(title, kind string) bool {
	t := strings.TrimSpace(title)
	return t == "" || strings.EqualFold(t, "New Agent") || t == kind || t == "Subagent"
}
