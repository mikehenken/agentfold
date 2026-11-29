package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type TranscriptEvent struct {
	Type         string     `json:"type"`
	Kind         string     `json:"kind,omitempty"`
	Text         string     `json:"text,omitempty"`
	At           time.Time  `json:"at"`
	Meta         any        `json:"meta,omitempty"`
	Edit         *FileEdit  `json:"edit,omitempty"`
	ToolID       string     `json:"toolId,omitempty"`
	Status       string     `json:"status,omitempty"`
	Command      string     `json:"command,omitempty"`
	Output       string     `json:"output,omitempty"`
	Image        string     `json:"image,omitempty"`
	Todos        []TodoItem `json:"todos,omitempty"`
	ChildSession string     `json:"childSession,omitempty"`
}

type AskChoice struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

type AskQuestion struct {
	ID            string      `json:"id"`
	Prompt        string      `json:"prompt"`
	AllowMultiple bool        `json:"allowMultiple"`
	Options       []AskChoice `json:"options"`
}

type AskAnswer struct {
	QuestionID        string   `json:"questionId"`
	SelectedOptionIDs []string `json:"selectedOptionIds"`
	Text              string   `json:"text,omitempty"`
}

type ClientPrompt struct {
	ID        string        `json:"id"`
	Method    string        `json:"method"`
	Title     string        `json:"title,omitempty"`
	Questions []AskQuestion `json:"questions,omitempty"`
	Name      string        `json:"name,omitempty"`
	Overview  string        `json:"overview,omitempty"`
	Plan      string        `json:"plan,omitempty"`
	Todos     []TodoItem    `json:"todos,omitempty"`
	At        time.Time     `json:"at"`
	Outcome   string        `json:"outcome,omitempty"`
	Answers   []AskAnswer   `json:"answers,omitempty"`
	TimedOut  bool          `json:"timedOut,omitempty"`
}

type PermOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type PermissionRequest struct {
	ID       string       `json:"id"`
	Summary  string       `json:"summary"`
	Options  []PermOption `json:"options,omitempty"`
	At       time.Time    `json:"at"`
	Outcome  string       `json:"outcome,omitempty"`
	TimedOut bool         `json:"timedOut,omitempty"`
}

type Session struct {
	ID           string              `json:"id"`
	HostID       string              `json:"hostId"`
	Cwd          string              `json:"cwd"`
	Mode         string              `json:"mode"`
	Model        string              `json:"model,omitempty"`
	Approval     string              `json:"approval,omitempty"`
	ExtraDirs    []string            `json:"extraDirs,omitempty"`
	Multitask    bool                `json:"multitask,omitempty"`
	Status       string              `json:"status"`
	Title        string              `json:"title"`
	Preview      string              `json:"preview"`
	CreatedAt    time.Time           `json:"createdAt"`
	UpdatedAt    time.Time           `json:"updatedAt"`
	Events       []TranscriptEvent   `json:"events"`
	Perms        []PermissionRequest `json:"permissions"`
	Prompts      []ClientPrompt      `json:"prompts,omitempty"`
	DiffFiles    []DiffFile          `json:"diffFiles,omitempty"`
	Changes      int                 `json:"changes,omitempty"`
	Added        int                 `json:"added,omitempty"`
	Removed      int                 `json:"removed,omitempty"`
	GitStatus    string              `json:"gitStatus,omitempty"`
	AcpSessionID string              `json:"acpSessionId,omitempty"`
	CliRow       int64               `json:"cliRow,omitempty"`
	Live         bool                `json:"live,omitempty"`
	Archived     bool                `json:"archived,omitempty"`
	Children     []ChildRef          `json:"children,omitempty"`
}

type ChildRef struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Type      string    `json:"type,omitempty"`
	UpdatedAt time.Time `json:"updatedAt,omitempty,omitzero"`
}

type DiffFile struct {
	Path    string `json:"path"`
	Patch   string `json:"patch"`
	Status  string `json:"status"`
	Added   int    `json:"added,omitempty"`
	Removed int    `json:"removed,omitempty"`
}

type SessionStore struct {
	mu       sync.RWMutex
	byID     map[string]*Session
	dir      string
	lastSave map[string]time.Time
}

func NewSessionStore() *SessionStore {
	return &SessionStore{byID: map[string]*Session{}}
}

// OpenSessionStore loads device sessions from dir and writes every change back.
func OpenSessionStore(dir string) (*SessionStore, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &SessionStore{byID: map[string]*Session{}, dir: dir}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".tmp") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var sess Session
		if json.Unmarshal(b, &sess) != nil || sess.ID == "" {
			continue
		}
		stored := sess
		before := len(stored.Events)
		stored.Events = compactEvents(stored.Events)
		if stored.Status == "running" || stored.Status == "needs_you" {
			stored.Status = "done"
			for i := range stored.Perms {
				if stored.Perms[i].Outcome == "" {
					stored.Perms[i].Outcome = "reject-once"
					stored.Perms[i].TimedOut = true
				}
			}
			for i := range stored.Prompts {
				if stored.Prompts[i].Outcome == "" {
					if stored.Prompts[i].Method == "ask_question" {
						stored.Prompts[i].Outcome = "skipped"
					} else {
						stored.Prompts[i].Outcome = "rejected"
					}
					stored.Prompts[i].TimedOut = true
				}
			}
			s.byID[stored.ID] = &stored
			s.saveLocked(&stored)
			continue
		}
		if len(stored.Events) != before {
			s.byID[stored.ID] = &stored
			s.saveLocked(&stored)
			continue
		}
		s.byID[stored.ID] = &stored
	}
	return s, nil
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (s *SessionStore) Create(hostID, cwd, mode string) *Session {
	now := time.Now()
	sess := &Session{
		ID:        newID(),
		HostID:    hostID,
		Cwd:       cwd,
		Mode:      mode,
		Status:    "running",
		Title:     "New agent",
		CreatedAt: now,
		UpdatedAt: now,
		Events:    nil,
		Perms:     nil,
	}
	s.mu.Lock()
	s.byID[sess.ID] = sess
	s.saveLocked(sess)
	s.mu.Unlock()
	return cloneSession(sess)
}

func (s *SessionStore) Fork(id string) *Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.byID[id]
	if src == nil {
		return nil
	}
	now := time.Now()
	title := strings.TrimSpace(src.Title)
	if title == "" {
		title = "Chat"
	}
	if !strings.HasPrefix(title, "Fork of ") {
		title = "Fork of " + title
	}
	if len(title) > 48 {
		title = title[:48]
	}
	events := src.Events
	if len(events) > 80 {
		events = events[len(events)-80:]
	}
	fork := &Session{
		ID:        newID(),
		HostID:    src.HostID,
		Cwd:       src.Cwd,
		Mode:      src.Mode,
		Model:     src.Model,
		Approval:  src.Approval,
		ExtraDirs: append([]string(nil), src.ExtraDirs...),
		Multitask: src.Multitask,
		Status:    "done",
		Title:     title,
		Preview:   src.Preview,
		CreatedAt: now,
		UpdatedAt: now,
		Events:    append([]TranscriptEvent(nil), events...),
	}
	for _, p := range src.Prompts {
		if p.Method != "create_plan" {
			continue
		}
		if p.Outcome == "" {
			p.Outcome = "accepted"
		}
		p.ID = newID()
		fork.Prompts = append(fork.Prompts, p)
	}
	s.byID[fork.ID] = fork
	s.saveLocked(fork)
	return cloneSession(fork)
}

type SessionHead struct {
	ID     string
	Acp    string
	CliRow int64
	Status string
}

func (s *SessionStore) Heads() []SessionHead {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]SessionHead, 0, len(s.byID))
	for _, sess := range s.byID {
		out = append(out, SessionHead{ID: sess.ID, Acp: sess.AcpSessionID, CliRow: sess.CliRow, Status: sess.Status})
	}
	return out
}

func (s *SessionStore) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byID[id] == nil {
		return false
	}
	delete(s.byID, id)
	delete(s.lastSave, id)
	if s.dir != "" {
		path := filepath.Join(s.dir, id+".json")
		_ = os.Remove(path)
		_ = os.Remove(path + ".tmp")
	}
	return true
}

func (s *SessionStore) SetArchived(id string, archived bool) *Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[id]
	if sess == nil {
		return nil
	}
	sess.Archived = archived
	if !archived {
		sess.UpdatedAt = time.Now()
	}
	s.saveLocked(sess)
	return cloneSession(sess)
}

func (s *SessionStore) List() []*Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Session, 0, len(s.byID))
	for _, sess := range s.byID {
		out = append(out, cloneSession(sess))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out
}

func (s *SessionStore) Has(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.byID[id]
	return ok
}

// CopyRecent is the open-chat payload. It copies the tail of the transcript
// instead of the whole saved session, and it does not repair diffs or ask git.
func (s *SessionStore) CopyRecent(id string, keep int) *Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess := s.byID[id]
	if sess == nil {
		return nil
	}
	ev := sess.Events
	if keep > 0 && len(ev) > keep {
		ev = ev[len(ev)-keep:]
	}
	cp := *sess
	cp.Events = append([]TranscriptEvent(nil), ev...)
	cp.Perms = append([]PermissionRequest(nil), sess.Perms...)
	cp.Prompts = append([]ClientPrompt(nil), sess.Prompts...)
	cp.ExtraDirs = append([]string(nil), sess.ExtraDirs...)
	if diffCountsStored(sess) {
		cp.DiffFiles = nil
	} else {
		cp.DiffFiles = append([]DiffFile(nil), sess.DiffFiles...)
	}
	return &cp
}

func (s *SessionStore) Get(id string) *Session {
	cp := s.copyStored(id)
	if cp != nil {
		repairSessionCounts(cp)
	}
	return cp
}

// copyStored is the session as last saved. Opening a chat uses this so a
// repeat GET does not run git numstat or rebuild a diff that is already counted.
func (s *SessionStore) copyStored(id string) *Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess := s.byID[id]
	if sess == nil {
		return nil
	}
	return cloneSession(sess)
}

func textOnlyTool(ev TranscriptEvent) bool {
	return ev.Type == "tool" && ev.ToolID == "" && ev.Command == "" && ev.Edit == nil && ev.Image == "" && len(ev.Todos) == 0
}

func sameStream(prev, ev TranscriptEvent) bool {
	if ev.Type == "assistant_chunk" && prev.Type == "assistant_chunk" {
		return true
	}
	return textOnlyTool(prev) && textOnlyTool(ev)
}

func oneLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(line) > 80 {
			return line[:80]
		}
		return line
	}
	return ""
}

func compactEvents(events []TranscriptEvent) []TranscriptEvent {
	if len(events) == 0 {
		return events
	}
	out := make([]TranscriptEvent, 0, len(events))
	for _, ev := range events {
		if n := len(out); n > 0 && sameStream(out[n-1], ev) {
			out[n-1].Text += ev.Text
			continue
		}
		out = append(out, ev)
	}
	return out
}

func (s *SessionStore) saveSoonLocked(sess *Session) {
	if s.lastSave == nil {
		s.lastSave = map[string]time.Time{}
	}
	if time.Since(s.lastSave[sess.ID]) < 1500*time.Millisecond {
		return
	}
	s.saveLocked(sess)
	s.lastSave[sess.ID] = time.Now()
}

func (s *SessionStore) Append(id string, ev TranscriptEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[id]
	if sess == nil {
		return
	}
	if n := len(sess.Events); n > 0 && sameStream(sess.Events[n-1], ev) {
		sess.Events[n-1].Text += ev.Text
		sess.Preview = oneLine(sess.Events[n-1].Text)
		sess.UpdatedAt = time.Now()
		s.saveSoonLocked(sess)
		return
	}
	sess.Events = append(sess.Events, ev)
	sess.Preview = oneLine(ev.Text)
	if ev.Type == "user" && sess.Title == "New agent" && ev.Text != "" {
		title := ev.Text
		if len(title) > 48 {
			title = title[:48]
		}
		sess.Title = title
	}
	sess.UpdatedAt = time.Now()
	s.saveLocked(sess)
}

func (s *SessionStore) LastAnchor(id string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess := s.byID[id]
	if sess == nil {
		return ""
	}
	for i := len(sess.Events) - 1; i >= 0; i-- {
		ev := sess.Events[i]
		if ev.Type != "user" && ev.Type != "assistant" {
			continue
		}
		text := strings.TrimSpace(ev.Text)
		if text == "" {
			continue
		}
		if len(text) > 80 {
			text = text[:80]
		}
		return text
	}
	return ""
}

func (s *SessionStore) SetCliRow(id string, row int64) {
	if row <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[id]
	if sess == nil || row <= sess.CliRow {
		return
	}
	sess.CliRow = row
	s.saveSoonLocked(sess)
}

func (s *SessionStore) NoteCli(id string, active bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[id]
	if sess == nil {
		return
	}
	changed := sess.Live != active
	sess.Live = active
	// A CLI write is not an app turn. Running here blocks send and
	// flaps the notification. Show it with Live instead.
	if sess.Status == "running" {
		sess.Status = "done"
		changed = true
	}
	if trimEvents(sess) {
		changed = true
	}
	if !changed {
		return
	}
	s.saveSoonLocked(sess)
}

func (s *SessionStore) AppendCli(id string, evs []TranscriptEvent, row int64) {
	if len(evs) == 0 && row <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[id]
	if sess == nil {
		return
	}
	added := false
	for _, ev := range evs {
		if recentDup(sess.Events, ev) {
			continue
		}
		if n := len(sess.Events); n > 0 && sameStream(sess.Events[n-1], ev) {
			sess.Events[n-1].Text += ev.Text
			sess.Preview = oneLine(sess.Events[n-1].Text)
			added = true
			continue
		}
		sess.Events = append(sess.Events, ev)
		sess.Preview = oneLine(ev.Text)
		added = true
	}
	if row > sess.CliRow {
		sess.CliRow = row
	}
	if !added && row <= 0 {
		return
	}
	trimEvents(sess)
	sess.UpdatedAt = time.Now()
	s.saveSoonLocked(sess)
}

func trimEvents(sess *Session) bool {
	const keep = 220
	if sess == nil || len(sess.Events) <= keep {
		return false
	}
	sess.Events = append([]TranscriptEvent(nil), sess.Events[len(sess.Events)-keep:]...)
	return true
}

func recentDup(events []TranscriptEvent, ev TranscriptEvent) bool {
	start := len(events) - 12
	if start < 0 {
		start = 0
	}
	for _, prev := range events[start:] {
		if prev.Type == ev.Type && prev.Text == ev.Text && prev.Command == ev.Command && prev.Kind == ev.Kind {
			return true
		}
	}
	return false
}

func (s *SessionStore) SetStatus(id, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess := s.byID[id]; sess != nil {
		sess.Status = status
		sess.UpdatedAt = time.Now()
		s.saveLocked(sess)
	}
}

func (s *SessionStore) SetAcpID(id, acpID string) {
	if acpID == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[id]
	if sess == nil {
		return
	}
	sess.AcpSessionID = acpID
	sess.UpdatedAt = time.Now()
	s.saveLocked(sess)
}

func (s *SessionStore) AddPermission(id, summary string, options []PermOption) PermissionRequest {
	req := PermissionRequest{ID: newID(), Summary: summary, Options: options, At: time.Now()}
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess := s.byID[id]; sess != nil {
		sess.Perms = append(sess.Perms, req)
		sess.Status = "needs_you"
		sess.UpdatedAt = time.Now()
		s.saveLocked(sess)
	}
	return req
}

func (s *SessionStore) ResolvePermission(sessionID, reqID, outcome string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[sessionID]
	if sess == nil {
		return false
	}
	for i := range sess.Perms {
		if sess.Perms[i].ID == reqID && sess.Perms[i].Outcome == "" {
			sess.Perms[i].Outcome = outcome
			if !waitingLocked(sess) {
				sess.Status = "running"
			}
			sess.UpdatedAt = time.Now()
			s.saveLocked(sess)
			return true
		}
	}
	return false
}

func (s *SessionStore) ExpirePermission(sessionID, reqID, outcome string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[sessionID]
	if sess == nil {
		return false
	}
	for i := range sess.Perms {
		if sess.Perms[i].ID == reqID && sess.Perms[i].Outcome == "" {
			sess.Perms[i].TimedOut = true
			sess.Perms[i].Outcome = outcome
			if !waitingLocked(sess) {
				sess.Status = "running"
			}
			sess.UpdatedAt = time.Now()
			s.saveLocked(sess)
			return true
		}
	}
	return false
}

func (s *SessionStore) AddPrompt(id string, prompt ClientPrompt) ClientPrompt {
	prompt.ID = newID()
	prompt.At = time.Now()
	prompt.Outcome = ""
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess := s.byID[id]; sess != nil {
		sess.Prompts = append(sess.Prompts, prompt)
		sess.Status = "needs_you"
		sess.UpdatedAt = prompt.At
		s.saveLocked(sess)
	}
	return prompt
}

func (s *SessionStore) ResolvePrompt(sessionID, reqID, outcome string, answers []AskAnswer, plan string, timedOut bool) (ClientPrompt, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[sessionID]
	if sess == nil {
		return ClientPrompt{}, false
	}
	for i := range sess.Prompts {
		if sess.Prompts[i].ID == reqID && sess.Prompts[i].Outcome == "" {
			sess.Prompts[i].Outcome = outcome
			sess.Prompts[i].Answers = answers
			sess.Prompts[i].TimedOut = timedOut
			if plan != "" {
				sess.Prompts[i].Plan = plan
			}
			if !waitingLocked(sess) {
				sess.Status = "running"
			}
			sess.UpdatedAt = time.Now()
			s.saveLocked(sess)
			return sess.Prompts[i], true
		}
	}
	return ClientPrompt{}, false
}

func (s *SessionStore) SetMode(id, mode string) {
	if mode == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[id]
	if sess == nil {
		return
	}
	sess.Mode = mode
	sess.UpdatedAt = time.Now()
	s.saveLocked(sess)
}

func (s *SessionStore) SetModel(id, model string) {
	if model == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[id]
	if sess == nil {
		return
	}
	sess.Model = model
	sess.UpdatedAt = time.Now()
	s.saveLocked(sess)
}

func (s *SessionStore) SetApproval(id, approval string) bool {
	if approval != "ask" && approval != "force" && approval != "auto" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[id]
	if sess == nil {
		return false
	}
	sess.Approval = approval
	sess.UpdatedAt = time.Now()
	s.saveLocked(sess)
	return true
}

func (s *SessionStore) SetMultitask(id string, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[id]
	if sess == nil {
		return
	}
	sess.Multitask = on
	sess.UpdatedAt = time.Now()
	s.saveLocked(sess)
}

func (s *SessionStore) SetExtraDirs(id string, dirs []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[id]
	if sess == nil {
		return
	}
	sess.ExtraDirs = append([]string(nil), dirs...)
	sess.UpdatedAt = time.Now()
	s.saveLocked(sess)
}

func waitingLocked(sess *Session) bool {
	for _, p := range sess.Perms {
		if p.Outcome == "" {
			return true
		}
	}
	for _, p := range sess.Prompts {
		if p.Outcome == "" {
			return true
		}
	}
	return false
}

func (s *SessionStore) PendingPermissions(sessionID string) []PermissionRequest {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess := s.byID[sessionID]
	if sess == nil {
		return nil
	}
	var out []PermissionRequest
	for _, p := range sess.Perms {
		if p.Outcome == "" {
			out = append(out, p)
		}
	}
	return out
}

func (s *SessionStore) UpsertActivity(id string, ev TranscriptEvent, mergeTodos bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[id]
	if sess == nil {
		return
	}
	ev.Type = "activity"
	ev.At = time.Now()
	if ev.ToolID != "" {
		for i := range sess.Events {
			prev := sess.Events[i]
			if prev.Type != "activity" || prev.ToolID != ev.ToolID {
				continue
			}
			if ev.Command == "" {
				ev.Command = prev.Command
			}
			if ev.Text == "" {
				ev.Text = prev.Text
			}
			if ev.Output == "" {
				ev.Output = prev.Output
			}
			if ev.Image == "" {
				ev.Image = prev.Image
			}
			if ev.Status == "" {
				ev.Status = prev.Status
			}
			if ev.Kind == "" || ((ev.Kind == "other" || ev.Kind == "tool") && prev.Kind == "subagent") {
				ev.Kind = prev.Kind
			}
			if ev.ChildSession == "" {
				ev.ChildSession = prev.ChildSession
			}
			if len(ev.Todos) == 0 {
				ev.Todos = prev.Todos
			} else if mergeTodos {
				ev.Todos = mergeTodoItems(prev.Todos, ev.Todos)
			}
			sess.Events[i] = ev
			if ev.Command != "" {
				sess.Preview = ev.Command
			} else if ev.Text != "" {
				sess.Preview = ev.Text
			}
			sess.UpdatedAt = ev.At
			if ev.Kind == "image" {
				syncDiffFiles(sess)
			}
			s.saveLocked(sess)
			return
		}
	}
	sess.Events = append(sess.Events, ev)
	if ev.Command != "" {
		sess.Preview = ev.Command
	} else if ev.Text != "" {
		sess.Preview = ev.Text
	}
	sess.UpdatedAt = ev.At
	if ev.Kind == "image" {
		syncDiffFiles(sess)
	}
	s.saveLocked(sess)
}

func mergeTodoItems(prev, next []TodoItem) []TodoItem {
	out := append([]TodoItem(nil), prev...)
	index := map[string]int{}
	for i, t := range out {
		if t.ID != "" {
			index[t.ID] = i
		}
	}
	for _, t := range next {
		if t.ID != "" {
			if i, ok := index[t.ID]; ok {
				if t.Content == "" {
					t.Content = out[i].Content
				}
				out[i] = t
				continue
			}
			index[t.ID] = len(out)
		}
		out = append(out, t)
	}
	return out
}

func dropActivity(sess *Session, toolID string) {
	if sess == nil || toolID == "" {
		return
	}
	next := make([]TranscriptEvent, 0, len(sess.Events))
	for _, ev := range sess.Events {
		if ev.Type == "activity" && ev.ToolID == toolID {
			continue
		}
		next = append(next, ev)
	}
	sess.Events = next
}

func (s *SessionStore) UpsertEdit(id string, edit FileEdit) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.byID[id]
	if sess == nil || edit.Path == "" {
		return
	}
	cp := edit
	for i := range sess.Events {
		ev := &sess.Events[i]
		if ev.Type == "edit" && ev.Edit != nil && ev.Edit.ToolID == edit.ToolID && ev.Edit.Path == edit.Path {
			ev.Edit = &cp
			ev.Text = edit.Path
			dropActivity(sess, edit.ToolID)
			sess.UpdatedAt = time.Now()
			syncDiffFiles(sess)
			s.saveLocked(sess)
			return
		}
	}
	dropActivity(sess, edit.ToolID)
	sess.Events = append(sess.Events, TranscriptEvent{
		Type: "edit",
		Kind: "edit",
		Text: edit.Path,
		At:   time.Now(),
		Edit: &cp,
	})
	sess.Preview = edit.Path
	sess.UpdatedAt = time.Now()
	syncDiffFiles(sess)
	s.saveLocked(sess)
}

func syncDiffFiles(sess *Session) {
	var files []DiffFile
	for _, ev := range sess.Events {
		if ev.Type != "edit" || ev.Edit == nil {
			continue
		}
		var b strings.Builder
		for _, line := range ev.Edit.Lines {
			switch line.Kind {
			case "add":
				b.WriteString("+ ")
			case "del":
				b.WriteString("- ")
			default:
				b.WriteString("  ")
			}
			b.WriteString(line.Text)
			b.WriteByte('\n')
		}
		files = append(files, DiffFile{
			Path:    ev.Edit.Path,
			Status:  ev.Edit.Status,
			Patch:   b.String(),
			Added:   ev.Edit.Added,
			Removed: ev.Edit.Removed,
		})
	}
	sess.DiffFiles = appendImageDiffs(files, sess.Events)
	stampDiffSummary(sess)
}

func imageDiffPath(ev TranscriptEvent) string {
	if ev.Kind != "image" {
		return ""
	}
	if ev.Command != "" {
		return ev.Command
	}
	return ev.Text
}

func appendImageDiffs(files []DiffFile, events []TranscriptEvent) []DiffFile {
	seen := map[string]bool{}
	for _, f := range files {
		if f.Path != "" {
			seen[f.Path] = true
		}
	}
	for _, ev := range events {
		path := imageDiffPath(ev)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		files = append(files, DiffFile{Path: path, Status: "image"})
	}
	return files
}

func latestDiffs(files []DiffFile) []DiffFile {
	out := make([]DiffFile, 0, len(files))
	index := map[string]int{}
	for _, f := range files {
		if f.Path == "" {
			continue
		}
		if i, ok := index[f.Path]; ok {
			out[i] = f
			continue
		}
		index[f.Path] = len(out)
		out = append(out, f)
	}
	return out
}

func (f DiffFile) lineCounts() (int, int) {
	if f.Added != 0 || f.Removed != 0 {
		return f.Added, f.Removed
	}
	add, del := 0, 0
	for _, line := range strings.Split(f.Patch, "\n") {
		switch {
		case strings.HasPrefix(line, "+++"), strings.HasPrefix(line, "---"):
		case strings.HasPrefix(line, "+"):
			add++
		case strings.HasPrefix(line, "-"):
			del++
		}
	}
	return add, del
}

func stampDiffSummary(sess *Session) {
	if sess == nil {
		return
	}
	sess.DiffFiles = appendImageDiffs(sess.DiffFiles, sess.Events)
	files := latestDiffs(sess.DiffFiles)
	sess.Changes = len(files)
	sess.Added = 0
	sess.Removed = 0
	for _, f := range files {
		add, del := f.lineCounts()
		sess.Added += add
		sess.Removed += del
	}
}

func (s *SessionStore) SetDiff(id string, files []DiffFile, gitStatus string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess := s.byID[id]; sess != nil {
		sess.DiffFiles = files
		sess.GitStatus = gitStatus
		if len(files) > 0 && sess.Status == "done" {
			sess.Status = "ready_review"
		}
		sess.UpdatedAt = time.Now()
		s.saveLocked(sess)
	}
}

func (s *SessionStore) saveLocked(sess *Session) {
	if s.dir == "" || sess == nil || sess.ID == "" {
		return
	}
	b, err := json.Marshal(sess)
	if err != nil {
		return
	}
	path := filepath.Join(s.dir, sess.ID+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

func (s *SessionStore) putNew(sess *Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.byID[sess.ID]; ok {
		return
	}
	s.byID[sess.ID] = sess
	s.saveLocked(sess)
}

func forClient(s *Session) *Session {
	if s == nil {
		return nil
	}
	cp := cloneSession(s)
	attachChildren(cp)
	ev := cp.Events
	const keep = 160
	if len(ev) > keep {
		ev = append([]TranscriptEvent(nil), ev[len(ev)-keep:]...)
	}
	lastUser := -1
	for i := range ev {
		if ev[i].Type == "user" {
			lastUser = i
		}
	}
	editsKept := 0
	for i := len(ev) - 1; i >= 0; i-- {
		e := &ev[i]
		if e.Type == "user" && i != lastUser {
			e.Meta = nil
			if len(e.Text) > 500 {
				e.Text = oneLine(e.Text)
			}
		}
		if len(e.Output) > 8000 {
			e.Output = e.Output[:8000]
		}
		if e.Edit != nil {
			if editsKept >= 6 {
				trimmed := *e.Edit
				trimmed.Lines = nil
				e.Edit = &trimmed
			} else {
				editsKept++
				e.Edit = capEditLines(e.Edit, 80)
			}
		}
	}
	cp.Events = ev
	// Counts are written when the edit is saved. Walking patch text or asking
	// git again only repeats that work, and the phone reads diffs from /diff.
	if diffCountsStored(cp) {
		cp.DiffFiles = nil
	} else {
		stampDiffSummary(cp)
		cp.DiffFiles = nil
	}
	return cp
}

func diffCountsStored(sess *Session) bool {
	return sess != nil && (sess.Changes != 0 || sess.Added != 0 || sess.Removed != 0)
}

func capEditLines(ed *FileEdit, max int) *FileEdit {
	if ed == nil || max < 1 || len(ed.Lines) <= max {
		return ed
	}
	trimmed := *ed
	extra := len(ed.Lines) - max
	trimmed.Lines = append(append([]DiffLine(nil), ed.Lines[:max]...), DiffLine{Kind: "more", Text: itoa(extra) + " more lines"})
	return &trimmed
}

func cloneSession(s *Session) *Session {
	cp := *s
	cp.Events = append([]TranscriptEvent(nil), s.Events...)
	cp.Perms = append([]PermissionRequest(nil), s.Perms...)
	cp.Prompts = append([]ClientPrompt(nil), s.Prompts...)
	cp.DiffFiles = append([]DiffFile(nil), s.DiffFiles...)
	cp.ExtraDirs = append([]string(nil), s.ExtraDirs...)
	return &cp
}

func decoratePrompt(sess *Session, text string) string {
	if sess == nil {
		return text
	}
	var b strings.Builder
	if sess.Multitask {
		b.WriteString("Run the independent parts of this request as parallel subagents. Do not do those parts one at a time.\n\n")
	}
	if len(sess.ExtraDirs) > 0 {
		b.WriteString("Also use these folders: ")
		b.WriteString(strings.Join(sess.ExtraDirs, ", "))
		b.WriteString("\n\n")
	}
	b.WriteString(text)
	return b.String()
}
