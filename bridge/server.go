package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type liveAgent struct {
	proc         *AgentProc
	acpID        string
	rpc          map[string]int64 // permission id -> ACP rpc id
	asks         map[string]int64 // client prompt id -> ACP rpc id
	promptMu     sync.Mutex
	cancelPrompt context.CancelFunc
	generation   int
}

type Server struct {
	Store        *SessionStore
	Token        string
	Mock         bool
	AgentBin     string
	mu           sync.Mutex
	subs         map[string][]chan []byte
	live         map[string]*liveAgent
	terms        *shellHub
	loginMu      sync.Mutex
	loginAt      time.Time
	loginOK      bool
	loginKnown   bool
	loginRunning bool
}

func NewServer(store *SessionStore, token string, mock bool) *Server {
	return &Server{
		Store: store,
		Token: token,
		Mock:  mock,
		subs:  map[string][]chan []byte{},
		live:  map[string]*liveAgent{},
		terms: newShellHub(),
	}
}

func (s *Server) driving(id string) bool {
	s.mu.Lock()
	var live *liveAgent
	var proc *AgentProc
	if s.live != nil {
		live = s.live[id]
		if live != nil {
			proc = live.proc
		}
	}
	s.mu.Unlock()
	if live == nil {
		return false
	}
	if proc != nil {
		return true
	}
	if !live.promptMu.TryLock() {
		return true
	}
	live.promptMu.Unlock()
	return false
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/health", s.auth(s.health))
	mux.HandleFunc("/v1/catalog", s.auth(s.catalog))
	mux.HandleFunc("/v1/models", s.auth(s.models))
	mux.HandleFunc("/v1/fs", s.auth(s.fs))
	mux.HandleFunc("/v1/file", s.auth(s.file))
	mux.HandleFunc("/v1/account", s.auth(s.account))
	mux.HandleFunc("/v1/shells", s.auth(s.shells))
	mux.HandleFunc("/v1/shells/", s.auth(s.shells))
	mux.HandleFunc("/v1/sessions", s.auth(s.sessions))
	mux.HandleFunc("/v1/sessions/", s.auth(s.sessionRoutes))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			http.Error(w, "browser origin refused", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		if s.Token != "" && h != "Bearer "+s.Token && !fromLoopback(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func fromLoopback(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	login := s.agentLoginState()
	writeJSON(w, map[string]any{
		"ok":              true,
		"agentLoggedIn":   login.ok,
		"agentLoginKnown": login.known,
		"version":         "0.1.0",
		"mock":            s.Mock,
	})
}

type loginState struct {
	ok    bool
	known bool
}

func (s *Server) agentLoginState() loginState {
	if s.Mock {
		return loginState{ok: false, known: true}
	}
	s.loginMu.Lock()
	stale := s.loginAt.IsZero() || time.Since(s.loginAt) > 30*time.Second
	state := loginState{ok: s.loginOK, known: s.loginKnown}
	s.loginMu.Unlock()
	if stale {
		go s.refreshLogin()
	}
	return state
}

func (s *Server) refreshLogin() {
	s.loginMu.Lock()
	if s.loginRunning {
		s.loginMu.Unlock()
		return
	}
	s.loginRunning = true
	s.loginMu.Unlock()
	ok, known := probeAgentLogin(s.AgentBin)
	s.loginMu.Lock()
	s.loginOK = ok
	s.loginKnown = known
	s.loginAt = time.Now()
	s.loginRunning = false
	s.loginMu.Unlock()
}

func (s *Server) fs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method", 405)
		return
	}
	list, err := listDirs(r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	writeJSON(w, list)
}

func (s *Server) catalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method", 405)
		return
	}
	home, _ := os.UserHomeDir()
	cwd := r.URL.Query().Get("cwd")
	skills, agents := ScanCatalog(home, cwd)
	scheduleMcpProbe(home, cwd)
	scheduleModels()
	writeJSON(w, map[string]any{"skills": skills, "subagents": agents, "mcp": mcpItems(home, cwd)})
}

func (s *Server) models(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method", 405)
		return
	}
	scheduleModels()
	writeJSON(w, map[string]any{"models": cachedModels()})
}

func (s *Server) sessions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list := s.Store.List()
		for _, sess := range list {
			repairSessionCounts(sess)
			attachChildren(sess)
			stampDiffSummary(sess)
			sess.Events = nil
			sess.Perms = nil
			sess.Prompts = nil
			sess.DiffFiles = nil
		}
		writeJSON(w, list)
	case http.MethodPost:
		var body struct {
			HostID string `json:"hostId"`
			Cwd    string `json:"cwd"`
			Mode   string `json:"mode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if body.HostID == "" {
			body.HostID = "local"
		}
		if body.Mode == "" {
			body.Mode = "agent"
		}
		if body.Cwd == "" {
			body.Cwd = os.Getenv("HOME")
		}
		sess := s.Store.Create(body.HostID, body.Cwd, body.Mode)
		writeJSON(w, sess)
	default:
		http.Error(w, "method", 405)
	}
}

func (s *Server) sessionRoutes(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/v1/sessions/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id := parts[0]
	if len(parts) == 1 && r.Method == http.MethodGet {
		sess := s.Store.CopyRecent(id, 160)
		if sess == nil {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, forClient(sess))
		return
	}
	if !s.Store.Has(id) {
		http.NotFound(w, r)
		return
	}
	if len(parts) == 1 {
		http.Error(w, "method", 405)
		return
	}
	switch parts[1] {
	case "prompt":
		s.prompt(w, r, id)
	case "cancel":
		s.mu.Lock()
		live := s.live[id]
		s.mu.Unlock()
		if live != nil && live.proc != nil {
			_ = live.proc.Cancel(r.Context(), live.acpID)
		}
		s.Store.SetStatus(id, "done")
		writeJSON(w, map[string]string{"ok": "cancelled"})
	case "permission":
		s.permission(w, r, id)
	case "prompt-reply":
		s.promptReply(w, r, id)
	case "prompt-preview":
		s.previewPrompt(w, r, id)
	case "fork":
		s.fork(w, r, id)
	case "archive":
		s.archive(w, r, id)
	case "delete":
		s.deleteSession(w, r, id)
	case "settings":
		s.settings(w, r, id)
	case "events":
		s.events(w, r, id)
	case "diff":
		sess := s.Store.Get(id)
		if sess == nil {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, map[string]any{"files": latestDiffs(appendImageDiffs(sess.DiffFiles, sess.Events))})
	case "git":
		sess := s.Store.Get(id)
		status := ""
		if sess != nil {
			status = sess.GitStatus
		}
		writeJSON(w, map[string]any{"status": status})
	case "resume":
		s.resume(w, r, id)
	case "summarize":
		s.summarize(w, r, id)
	case "worktree":
		s.worktree(w, r, id)
	case "child":
		s.openChild(w, r, id)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) prompt(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	var body struct {
		Text        string `json:"text"`
		Attachments []any  `json:"attachments"`
		Interrupt   bool   `json:"interrupt"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	live, gen := s.preparePrompt(id, body.Interrupt)
	if body.Interrupt && live != nil && live.proc != nil && live.acpID != "" {
		_ = live.proc.Cancel(r.Context(), live.acpID)
	}
	s.Store.Append(id, TranscriptEvent{Type: "user", Text: body.Text, At: time.Now(), Meta: body.Attachments})
	s.Store.SetStatus(id, "running")
	s.publish(id, map[string]any{"type": "user", "text": body.Text})

	var atts []Attachment
	for _, raw := range body.Attachments {
		b, _ := json.Marshal(raw)
		var a Attachment
		if json.Unmarshal(b, &a) == nil && (a.Data != "" || a.Name != "") {
			atts = append(atts, a)
		}
	}
	if s.Mock {
		go s.mockReply(id, body.Text)
	} else {
		go s.realPrompt(id, body.Text, atts, gen, true)
	}
	writeJSON(w, map[string]string{"ok": "accepted"})
}

// preparePrompt reserves a turn. Interrupt cancels the turn that is already running
// so the new message can take the agent instead of waiting behind it.
func (s *Server) preparePrompt(id string, interrupt bool) (*liveAgent, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	live := s.live[id]
	if live == nil {
		live = &liveAgent{rpc: map[string]int64{}}
		s.live[id] = live
	}
	live.generation++
	if interrupt && live.cancelPrompt != nil {
		live.cancelPrompt()
	}
	return live, live.generation
}

func (s *Server) realPrompt(id, text string, atts []Attachment, gen int, decorate bool) {
	sess := s.Store.Get(id)
	if sess == nil {
		return
	}
	if decorate {
		text = decoratePrompt(sess, text)
	}
	s.mu.Lock()
	live := s.live[id]
	s.mu.Unlock()
	if live == nil {
		return
	}
	live.promptMu.Lock()
	defer live.promptMu.Unlock()
	s.mu.Lock()
	if live.generation != gen {
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	if s.superseded(id, gen) {
		return
	}
	parent, parentCancel := context.WithTimeout(context.Background(), 45*time.Minute)
	s.mu.Lock()
	live.cancelPrompt = parentCancel
	s.mu.Unlock()
	defer parentCancel()
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		if s.superseded(id, gen) || parent.Err() != nil {
			return
		}
		if live.proc == nil {
			if !s.bootAgent(id, live, gen, parent) {
				return
			}
		}
		err = live.proc.PromptBlocks(parent, live.acpID, ContentBlocks(text, atts))
		if s.superseded(id, gen) || errors.Is(err, context.Canceled) || parent.Err() != nil {
			return
		}
		detail := s.Store.Get(id)
		dropped := (err != nil && retriableText(err.Error())) || (detail != nil && retriableText(turnText(detail)))
		if !dropped {
			break
		}
		if attempt == 3 {
			s.Store.Append(id, TranscriptEvent{Type: "activity", Kind: "system", Text: "Connection dropped. Resume to continue.", At: time.Now()})
			s.Store.SetStatus(id, "dropped")
			s.publish(id, map[string]any{"type": "dropped"})
			return
		}
		s.Store.Append(id, TranscriptEvent{Type: "activity", Kind: "system", Text: "Connection dropped. Resuming…", At: time.Now()})
		s.publish(id, map[string]any{"type": "activity", "text": "Connection dropped. Resuming…"})
		if live.proc != nil {
			live.proc.Close()
			live.proc = nil
		}
		text = "The connection dropped. Continue the work you were doing. Do not repeat finished steps."
		atts = nil
		wait := time.Duration(attempt+1) * 2 * time.Second
		select {
		case <-parent.Done():
			return
		case <-time.After(wait):
		}
	}
	status := "done"
	if err != nil && !errors.Is(err, context.Canceled) {
		s.Store.Append(id, TranscriptEvent{Type: "assistant", Text: err.Error(), At: time.Now()})
	}
	detail := s.Store.Get(id)
	buf := ""
	if detail != nil {
		buf = turnText(detail)
	}
	if buf != "" && !retriableText(buf) {
		s.Store.Append(id, TranscriptEvent{Type: "assistant", Text: buf, At: time.Now()})
	}
	s.Store.SetStatus(id, status)
	s.publish(id, map[string]any{"type": "assistant", "text": buf, "status": status})
}

func turnText(sess *Session) string {
	start := 0
	for i := len(sess.Events) - 1; i >= 0; i-- {
		if sess.Events[i].Type == "user" {
			start = i + 1
			break
		}
	}
	var b strings.Builder
	for _, ev := range sess.Events[start:] {
		if ev.Type == "assistant_chunk" {
			b.WriteString(ev.Text)
		}
	}
	return b.String()
}

func (s *Server) wireProc(id string, proc *AgentProc) {
	proc.OnUpdate = func(u SessionUpdate) {
		if u.Kind == "current_mode_update" && u.Mode != "" {
			s.Store.SetMode(id, u.Mode)
			return
		}
		if u.Kind == "image" || u.Kind == "task" || u.Kind == "subagent_spawned" || u.Kind == "subagent_state_update" {
			kind := "subagent"
			img := ""
			if u.Kind == "image" {
				kind = "image"
				img = loadSmallImage(u.Command)
			}
			text := u.Text
			if text == "" {
				text = u.Title
			}
			s.Store.UpsertActivity(id, TranscriptEvent{
				Type: "activity", Kind: kind, ToolID: u.ToolID, Status: u.Status,
				Text: text, Command: u.Command, Output: u.Output, Image: img,
				ChildSession: u.ChildSession,
			}, false)
			s.publish(id, map[string]any{"type": "activity", "kind": kind, "text": text, "toolId": u.ToolID})
			return
		}
		if u.Kind == "todo" || len(u.Todos) > 0 {
			s.Store.UpsertActivity(id, TranscriptEvent{
				Type: "activity", Kind: "todo", ToolID: u.ToolID, Status: todosRunStatus(u.Todos),
				Text: "Tasks", Todos: u.Todos,
			}, u.MergeTodos)
			s.publish(id, map[string]any{"type": "activity", "kind": "todo", "toolId": u.ToolID})
			return
		}
		if strings.HasPrefix(u.Kind, "tool_call") {
			if len(u.Edits) > 0 {
				for _, ed := range u.Edits {
					s.Store.UpsertEdit(id, ed)
					s.publish(id, map[string]any{"type": "edit", "text": ed.Path, "kind": "edit"})
				}
				return
			}
			if u.Text == "" && u.Command == "" && u.Title == "" && u.Status == "" && u.Output == "" {
				return
			}
			kind := u.ToolKind
			if kind == "" {
				kind = "tool"
			}
			text := u.Title
			if text == "" {
				text = u.Command
			}
			s.Store.UpsertActivity(id, TranscriptEvent{
				Type: "activity", Kind: kind, ToolID: u.ToolID, Status: u.Status,
				Text: text, Command: u.Command, Output: u.Output,
			}, false)
			s.publish(id, map[string]any{"type": "activity", "kind": kind, "text": text, "status": u.Status, "toolId": u.ToolID})
			return
		}
		if u.Text == "" {
			return
		}
		typ := "assistant_chunk"
		if strings.Contains(u.Kind, "thought") {
			typ = "tool"
		}
		s.Store.Append(id, TranscriptEvent{Type: typ, Kind: u.Kind, Text: u.Text, At: time.Now()})
		s.publish(id, map[string]any{"type": typ, "text": u.Text, "kind": u.Kind})
	}
	proc.OnPermission = func(rpcID int64, summary string, options []PermOption) {
		if sess := s.Store.Get(id); sess != nil && sess.Approval == "force" {
			choice := allowChoice(options)
			_ = proc.RespondPermission(rpcID, choice)
			s.Store.Append(id, TranscriptEvent{Type: "activity", Kind: "system", Text: "Allowed · " + oneLine(summary), At: time.Now()})
			return
		}
		req := s.Store.AddPermission(id, summary, options)
		s.mu.Lock()
		if live := s.live[id]; live != nil {
			if live.rpc == nil {
				live.rpc = map[string]int64{}
			}
			live.rpc[req.ID] = rpcID
		}
		s.mu.Unlock()
		s.publish(id, map[string]any{"type": "permission", "requestId": req.ID, "summary": summary})
		go func(reqID string) {
			time.Sleep(2 * time.Minute)
			if !s.Store.ExpirePermission(id, reqID, "reject-once") {
				return
			}
			_ = proc.RespondPermission(rpcID, "reject-once")
			s.Store.Append(id, TranscriptEvent{Type: "activity", Kind: "system", Text: "Permission timed out — rejected once", At: time.Now()})
			s.publish(id, map[string]any{"type": "permission", "requestId": reqID, "outcome": "reject-once", "timedOut": true})
		}(req.ID)
	}
	proc.OnPrompt = func(rpcID int64, prompt ClientPrompt) {
		req := s.Store.AddPrompt(id, prompt)
		s.mu.Lock()
		if live := s.live[id]; live != nil {
			if live.asks == nil {
				live.asks = map[string]int64{}
			}
			live.asks[req.ID] = rpcID
		}
		s.mu.Unlock()
		s.publish(id, map[string]any{"type": "prompt", "requestId": req.ID, "method": req.Method})
		go func(reqID, method string) {
			time.Sleep(2 * time.Minute)
			outcome := "rejected"
			note := "Plan timed out"
			if method == "ask_question" {
				outcome = "skipped"
				note = "Question timed out"
			}
			got, ok := s.Store.ResolvePrompt(id, reqID, outcome, nil, "", true)
			if !ok {
				return
			}
			_ = proc.RespondResult(rpcID, PromptResult(got, "Timed out"))
			s.Store.Append(id, TranscriptEvent{Type: "activity", Kind: "system", Text: note, At: time.Now()})
			s.publish(id, map[string]any{"type": "prompt", "requestId": reqID, "outcome": outcome, "timedOut": true})
		}(req.ID, req.Method)
	}
}

func (s *Server) bootAgent(id string, live *liveAgent, gen int, parent context.Context) bool {
	sess := s.Store.Get(id)
	if sess == nil || s.superseded(id, gen) {
		return false
	}
	bin := s.AgentBin
	if bin == "" {
		bin = "agent"
	}
	var extra []string
	if sess.Approval == "auto" {
		extra = []string{"--auto-review"}
	}
	proc, err := StartAgent(bin, sess.Cwd, extra...)
	if err != nil {
		s.Store.Append(id, TranscriptEvent{Type: "assistant", Text: "Could not start agent: " + err.Error(), At: time.Now()})
		s.Store.SetStatus(id, "dropped")
		return false
	}
	s.wireProc(id, proc)
	hctx, hcancel := context.WithTimeout(parent, 2*time.Minute)
	var acpID string
	if sess.AcpSessionID != "" {
		acpID, err = proc.Resume(hctx, sess.AcpSessionID, sess.Cwd)
	} else {
		acpID, err = proc.Handshake(hctx, sess.Cwd, sess.Mode)
	}
	hcancel()
	if err != nil {
		proc.Close()
		if s.superseded(id, gen) || errors.Is(err, context.Canceled) {
			return false
		}
		label := "Agent handshake failed: "
		if sess.AcpSessionID != "" {
			label = "Could not resume this chat: "
		}
		s.Store.Append(id, TranscriptEvent{Type: "assistant", Text: label + err.Error(), At: time.Now()})
		s.Store.SetStatus(id, "dropped")
		return false
	}
	if sess.AcpSessionID == "" {
		s.Store.SetAcpID(id, acpID)
	}
	live.proc = proc
	live.acpID = acpID
	if live.rpc == nil {
		live.rpc = map[string]int64{}
	}
	applyCtx, applyCancel := context.WithTimeout(parent, 20*time.Second)
	if sess.Mode != "" {
		if err := proc.SetMode(applyCtx, acpID, sess.Mode); err != nil {
			s.Store.Append(id, TranscriptEvent{Type: "activity", Kind: "system", Text: "Could not set mode: " + err.Error(), At: time.Now()})
		}
	}
	if sess.Model != "" && sess.Model != "auto" {
		if err := proc.SetModel(applyCtx, acpID, sess.Model); err != nil {
			s.Store.Append(id, TranscriptEvent{Type: "activity", Kind: "system", Text: "Could not set model: " + err.Error(), At: time.Now()})
		}
	}
	applyCancel()
	return true
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	var body struct {
		Mode      string    `json:"mode"`
		Model     string    `json:"model"`
		Approval  string    `json:"approval"`
		Multitask *bool     `json:"multitask"`
		ExtraDirs *[]string `json:"extraDirs"`
		AddDir    string    `json:"addDir"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if body.Approval != "" && body.Approval != "ask" && body.Approval != "force" && body.Approval != "auto" {
		http.Error(w, "approval", 400)
		return
	}
	prev := ""
	if cur := s.Store.Get(id); cur != nil {
		prev = cur.Approval
	}
	if body.Mode != "" {
		s.Store.SetMode(id, body.Mode)
	}
	if body.Model != "" {
		s.Store.SetModel(id, body.Model)
	}
	if body.Approval != "" && !s.Store.SetApproval(id, body.Approval) {
		http.Error(w, "approval", 400)
		return
	}
	if body.Multitask != nil {
		s.Store.SetMultitask(id, *body.Multitask)
	}
	if body.ExtraDirs != nil {
		dirs, err := cleanDirs(*body.ExtraDirs)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		s.Store.SetExtraDirs(id, dirs)
	}
	if strings.TrimSpace(body.AddDir) != "" {
		cur := s.Store.Get(id)
		have := []string{}
		if cur != nil {
			have = append(have, cur.ExtraDirs...)
		}
		dirs, err := cleanDirs(append(have, body.AddDir))
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		s.Store.SetExtraDirs(id, dirs)
	}
	if body.Approval != "" && body.Approval != prev {
		s.mu.Lock()
		live := s.live[id]
		running := live != nil && live.proc != nil
		s.mu.Unlock()
		if running && (body.Approval == "auto" || prev == "auto") {
			note := "Auto-review applies the next time the agent starts."
			if body.Approval != "auto" {
				note = "Ask or Run applies the next time the agent starts."
			}
			s.Store.Append(id, TranscriptEvent{Type: "activity", Kind: "system", Text: note, At: time.Now()})
		}
	}
	s.mu.Lock()
	live := s.live[id]
	s.mu.Unlock()
	if live != nil && live.proc != nil && live.acpID != "" {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		if body.Mode != "" {
			if err := live.proc.SetMode(ctx, live.acpID, body.Mode); err != nil {
				s.Store.Append(id, TranscriptEvent{Type: "activity", Kind: "system", Text: "Could not set mode: " + err.Error(), At: time.Now()})
			}
		}
		if body.Model != "" {
			if err := live.proc.SetModel(ctx, live.acpID, body.Model); err != nil {
				s.Store.Append(id, TranscriptEvent{Type: "activity", Kind: "system", Text: "Could not set model: " + err.Error(), At: time.Now()})
			}
		}
		cancel()
	}
	writeJSON(w, forClient(s.Store.Get(id)))
}

func (s *Server) resume(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	live, gen := s.preparePrompt(id, false)
	if live == nil {
		http.Error(w, "not found", 404)
		return
	}
	s.Store.Append(id, TranscriptEvent{Type: "activity", Kind: "system", Text: "Resuming…", At: time.Now()})
	s.Store.SetStatus(id, "running")
	if s.Mock {
		go s.mockReply(id, "continue")
	} else {
		go s.realPrompt(id, "The connection dropped. Continue the work you were doing. Do not repeat finished steps.", nil, gen, false)
	}
	writeJSON(w, map[string]string{"ok": "resuming"})
}

func (s *Server) superseded(id string, gen int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	live := s.live[id]
	return live == nil || live.generation != gen
}

func (s *Server) mockReply(id, userText string) {
	time.Sleep(80 * time.Millisecond)
	reply := "OK-AF"
	if strings.Contains(strings.ToLower(userText), "diff") {
		s.Store.SetDiff(id, []DiffFile{{
			Path:   "README.md",
			Status: "modified",
			Patch:  "@@ -1,3 +1,4 @@\n # Agentfold\n+\n+Hello from mock agent\n",
		}}, " M README.md\n")
		reply = "Updated README.md"
		s.Store.SetStatus(id, "ready_review")
	} else {
		s.Store.SetStatus(id, "done")
	}
	// stream chunks
	for _, ch := range []string{reply[:1], reply[1:]} {
		if ch == "" {
			continue
		}
		s.Store.Append(id, TranscriptEvent{Type: "assistant_chunk", Text: ch, At: time.Now()})
		s.publish(id, map[string]any{"type": "assistant_chunk", "text": ch})
		time.Sleep(20 * time.Millisecond)
	}
	s.Store.Append(id, TranscriptEvent{Type: "assistant", Text: reply, At: time.Now()})
	s.publish(id, map[string]any{"type": "assistant", "text": reply, "status": s.Store.Get(id).Status})
}

func (s *Server) permission(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method == http.MethodGet {
		writeJSON(w, s.Store.PendingPermissions(id))
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	var body struct {
		RequestID string `json:"requestId"`
		Outcome   string `json:"outcome"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if !s.Store.ResolvePermission(id, body.RequestID, body.Outcome) {
		http.Error(w, "not found", 404)
		return
	}
	s.mu.Lock()
	live := s.live[id]
	var rpc int64
	var ok bool
	if live != nil {
		rpc, ok = live.rpc[body.RequestID]
	}
	s.mu.Unlock()
	if ok && live != nil {
		_ = live.proc.RespondPermission(rpc, body.Outcome)
	}
	s.publish(id, map[string]any{"type": "permission_resolved", "requestId": body.RequestID, "outcome": body.Outcome})
	writeJSON(w, map[string]string{"ok": "resolved"})
}

func (s *Server) deleteSession(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	s.mu.Lock()
	live := s.live[id]
	delete(s.live, id)
	var stop context.CancelFunc
	if live != nil {
		stop = live.cancelPrompt
	}
	s.mu.Unlock()
	if stop != nil {
		stop()
	}
	if live != nil && live.proc != nil && live.acpID != "" {
		_ = live.proc.Cancel(r.Context(), live.acpID)
	}
	if !s.Store.Delete(id) {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, map[string]string{"ok": "deleted"})
}

func (s *Server) archive(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	var body struct {
		Archived *bool `json:"archived"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	on := true
	if body.Archived != nil {
		on = *body.Archived
	}
	if on {
		s.mu.Lock()
		live := s.live[id]
		var stop context.CancelFunc
		if live != nil {
			stop = live.cancelPrompt
		}
		s.mu.Unlock()
		if stop != nil {
			stop()
		}
		if live != nil && live.proc != nil && live.acpID != "" {
			_ = live.proc.Cancel(r.Context(), live.acpID)
		}
		if sess := s.Store.Get(id); sess != nil && (sess.Status == "running" || sess.Status == "needs_you") {
			s.Store.SetStatus(id, "done")
		}
	}
	updated := s.Store.SetArchived(id, on)
	if updated == nil {
		http.NotFound(w, r)
		return
	}
	updated.Events = nil
	updated.Perms = nil
	updated.Prompts = nil
	updated.DiffFiles = nil
	writeJSON(w, updated)
}

func (s *Server) fork(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	forked := s.Store.Fork(id)
	if forked == nil {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, forked)
}

func (s *Server) previewPrompt(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost || !fromLoopback(r) {
		http.Error(w, "method", 405)
		return
	}
	var prompt ClientPrompt
	if err := json.NewDecoder(r.Body).Decode(&prompt); err != nil || prompt.Method == "" {
		http.Error(w, "bad prompt", 400)
		return
	}
	writeJSON(w, s.Store.AddPrompt(id, prompt))
}

func (s *Server) promptReply(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	var body struct {
		RequestID string      `json:"requestId"`
		Outcome   string      `json:"outcome"`
		Answers   []AskAnswer `json:"answers"`
		Plan      string      `json:"plan"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	reason := "Rejected"
	if body.Outcome == "skipped" {
		reason = "Skipped"
	}
	got, ok := s.Store.ResolvePrompt(id, body.RequestID, body.Outcome, body.Answers, body.Plan, false)
	if !ok {
		http.Error(w, "not found", 404)
		return
	}
	s.mu.Lock()
	live := s.live[id]
	var rpc int64
	var have bool
	if live != nil {
		rpc, have = live.asks[body.RequestID]
	}
	s.mu.Unlock()
	if have && live != nil && live.proc != nil {
		_ = live.proc.RespondResult(rpc, PromptResult(got, reason))
	}
	s.publish(id, map[string]any{"type": "prompt_resolved", "requestId": body.RequestID, "outcome": body.Outcome})
	writeJSON(w, map[string]string{"ok": "resolved"})
}

func loadSmallImage(path string) string {
	if path == "" {
		return ""
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() || st.Size() <= 0 || st.Size() > 800_000 {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(b)
}

func (s *Server) events(w http.ResponseWriter, r *http.Request, id string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no sse", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch := make(chan []byte, 16)
	s.mu.Lock()
	s.subs[id] = append(s.subs[id], ch)
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		subs := s.subs[id]
		for i, c := range subs {
			if c == ch {
				s.subs[id] = append(subs[:i], subs[i+1:]...)
				break
			}
		}
		s.mu.Unlock()
		close(ch)
	}()

	// catch-up: send existing transcript snapshot
	sess := s.Store.Get(id)
	snap, _ := json.Marshal(map[string]any{"type": "snapshot", "session": sess})
	_, _ = io.WriteString(w, "data: "+string(snap)+"\n\n")
	flusher.Flush()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case b := <-ch:
			_, _ = io.WriteString(w, "data: "+string(b)+"\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) publish(id string, payload any) {
	b, _ := json.Marshal(payload)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ch := range s.subs[id] {
		select {
		case ch <- b:
		default:
		}
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	_ = enc.Encode(v)
}
