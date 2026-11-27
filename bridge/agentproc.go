package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

var base64Std = base64.StdEncoding

// AgentProc speaks ACP to a child `agent acp` (or a test double).
type AgentProc struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	codec   *AcpCodec
	mu      sync.Mutex
	writeMu sync.Mutex
	wait    map[int64]chan *AcpMessage
	closed  chan struct{}

	OnUpdate     func(SessionUpdate)
	OnPermission func(rpcID int64, summary string, options []PermOption)
	OnPrompt     func(rpcID int64, prompt ClientPrompt)

	ready         bool
	ignoreUpdates atomic.Bool
	models        []ModelChoice
}

func resolveAgentBin(bin string) string {
	if bin != "" && bin != "agent" {
		if st, err := os.Stat(bin); err == nil && !st.IsDir() {
			return bin
		}
	}
	if p, err := exec.LookPath("agent"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	for _, c := range []string{
		filepath.Join(home, ".local", "bin", "agent"),
		"/usr/local/bin/agent",
		"/data/data/com.termux/files/home/.local/bin/agent",
	} {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	if bin == "" {
		return "agent"
	}
	return bin
}

func StartAgent(bin, cwd string, extra ...string) (*AgentProc, error) {
	bin = resolveAgentBin(bin)
	args := make([]string, 0, len(extra)+1)
	args = append(args, extra...)
	args = append(args, "acp")
	cmd := exec.Command(bin, args...)
	cmd.Dir = cwd
	if dir := filepath.Dir(bin); dir != "" && dir != "." {
		path := os.Getenv("PATH")
		cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+path)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &AgentProc{
		cmd:    cmd,
		stdin:  stdin,
		codec:  NewAcpCodec(),
		wait:   map[int64]chan *AcpMessage{},
		closed: make(chan struct{}),
	}
	go p.readLoop(stdout)
	return p, nil
}

func (p *AgentProc) Close() {
	select {
	case <-p.closed:
		return
	default:
		close(p.closed)
	}
	_ = p.stdin.Close()
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
}

func (p *AgentProc) readLoop(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		msg, err := ParseAcpLine(sc.Bytes())
		if err != nil || msg == nil {
			continue
		}
		if msg.Method == "session/update" || msg.Method == "cursor/update_todos" {
			if p.ignoreUpdates.Load() {
				continue
			}
			var u *SessionUpdate
			var err error
			if msg.Method == "cursor/update_todos" {
				u, err = ParseTodoUpdate(msg)
			} else {
				u, err = ParseSessionUpdate(msg)
			}
			if err == nil && u != nil && p.OnUpdate != nil {
				p.OnUpdate(*u)
			}
			continue
		}
		if msg.Method == "cursor/ask_question" || msg.Method == "cursor/create_plan" {
			prompt, rpc, err := ParseClientRequest(msg)
			if err == nil && p.OnPrompt != nil {
				p.OnPrompt(rpc, prompt)
			} else {
				p.replyUnsupported(rpc, msg.Method)
			}
			continue
		}
		if msg.Method == "cursor/task" || msg.Method == "cursor/generate_image" {
			if !p.ignoreUpdates.Load() {
				if u, err := ParseExtensionNotice(msg); err == nil && u != nil && p.OnUpdate != nil {
					p.OnUpdate(*u)
				}
			}
			var id int64
			if json.Unmarshal(msg.ID, &id) == nil {
				_ = p.RespondResult(id, map[string]any{})
			}
			continue
		}
		if msg.Method == "session/request_permission" {
			summary, options, id := ParsePermission(msg)
			if p.OnPermission != nil {
				p.OnPermission(id, summary, options)
			}
			continue
		}
		if len(msg.ID) > 0 && (len(msg.Result) > 0 || len(msg.Error) > 0) {
			var id int64
			if json.Unmarshal(msg.ID, &id) == nil {
				p.mu.Lock()
				ch := p.wait[id]
				delete(p.wait, id)
				p.mu.Unlock()
				if ch != nil {
					ch <- msg
				}
			}
			continue
		}
		if len(msg.ID) > 0 && msg.Method != "" {
			var id int64
			if json.Unmarshal(msg.ID, &id) == nil {
				p.replyUnsupported(id, msg.Method)
			}
		}
	}
}

func (p *AgentProc) replyUnsupported(id int64, method string) {
	b, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error": map[string]any{
			"code":    -32601,
			"message": "Method not found: " + method,
		},
	})
	if err != nil {
		return
	}
	b = append(b, '\n')
	p.writeMu.Lock()
	_, _ = p.stdin.Write(b)
	p.writeMu.Unlock()
}

func (p *AgentProc) call(ctx context.Context, method string, params any) (*AcpMessage, error) {
	body, id := p.codec.EncodeRequest(method, params)
	ch := make(chan *AcpMessage, 1)
	p.writeMu.Lock()
	p.mu.Lock()
	p.wait[id] = ch
	p.mu.Unlock()
	_, err := p.stdin.Write(body)
	p.writeMu.Unlock()
	if err != nil {
		p.mu.Lock()
		delete(p.wait, id)
		p.mu.Unlock()
		return nil, err
	}
	select {
	case <-ctx.Done():
		p.mu.Lock()
		delete(p.wait, id)
		p.mu.Unlock()
		return nil, ctx.Err()
	case <-p.closed:
		return nil, fmt.Errorf("agent closed")
	case msg := <-ch:
		if len(msg.Error) > 0 {
			return nil, fmt.Errorf("acp error: %s", msg.Error)
		}
		return msg, nil
	}
}

func (p *AgentProc) connect(ctx context.Context) error {
	p.mu.Lock()
	ready := p.ready
	p.mu.Unlock()
	if ready {
		return nil
	}
	if _, err := p.call(ctx, "initialize", map[string]any{
		"protocolVersion": 1,
		"clientCapabilities": map[string]any{
			"fs":       map[string]any{"readTextFile": false, "writeTextFile": false},
			"terminal": false,
			// Asks the CLI for model ids like "grok-4.7" plus Effort and Fast options.
			"_meta": map[string]any{"parameterizedModelPicker": true},
		},
		"clientInfo": map[string]any{"name": "agentfold", "version": "0.1.0"},
	}); err != nil {
		return err
	}
	if _, err := p.call(ctx, "authenticate", map[string]any{"methodId": "cursor_login"}); err != nil {
		return err
	}
	p.mu.Lock()
	p.ready = true
	p.mu.Unlock()
	return nil
}

func (p *AgentProc) Handshake(ctx context.Context, cwd, mode string) (string, error) {
	if err := p.connect(ctx); err != nil {
		return "", err
	}
	msg, err := p.call(ctx, "session/new", map[string]any{
		"cwd":        cwd,
		"mcpServers": mcpServersFor(cwd),
		"mode":       mode,
	})
	if err != nil {
		return "", err
	}
	p.noteModels(msg)
	return sessionIDFrom(msg)
}

// Resume continues an on-device ACP session. History replay is not appended again.
func (p *AgentProc) Resume(ctx context.Context, sessionID, cwd string) (string, error) {
	p.ignoreUpdates.Store(true)
	defer p.ignoreUpdates.Store(false)
	if err := p.connect(ctx); err != nil {
		return "", err
	}
	msg, err := p.call(ctx, "session/load", map[string]any{
		"sessionId":  sessionID,
		"cwd":        cwd,
		"mcpServers": mcpServersFor(cwd),
	})
	if err != nil {
		return "", err
	}
	p.noteModels(msg)
	id, err := sessionIDFrom(msg)
	if err != nil || id == "" {
		return sessionID, nil
	}
	return id, nil
}

func sessionIDFrom(msg *AcpMessage) (string, error) {
	var res struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(msg.Result, &res); err != nil {
		return "", err
	}
	if res.SessionID == "" {
		return "", fmt.Errorf("empty sessionId")
	}
	return res.SessionID, nil
}

// Attachment is a file or image the phone sent with a prompt.
type Attachment struct {
	Name string `json:"name"`
	Mime string `json:"mime"`
	Data string `json:"data"` // base64
}

// ContentBlocks turns text plus attachments into ACP prompt parts.
// Images become image blocks; other files are decoded and added as text.
func ContentBlocks(text string, atts []Attachment) []any {
	blocks := []any{}
	if stringsTrim(text) != "" {
		blocks = append(blocks, map[string]any{"type": "text", "text": text})
	}
	for _, a := range atts {
		if a.Data == "" {
			continue
		}
		if len(a.Mime) >= 6 && a.Mime[:6] == "image/" {
			blocks = append(blocks, map[string]any{
				"type":     "image",
				"mimeType": a.Mime,
				"data":     a.Data,
			})
			continue
		}
		raw, err := b64Decode(a.Data)
		body := a.Name
		if err == nil {
			body = string(raw)
			if len(body) > 20000 {
				body = body[:20000]
			}
		}
		blocks = append(blocks, map[string]any{
			"type": "text",
			"text": "Attached file " + a.Name + " (" + a.Mime + "):\n" + body,
		})
	}
	if len(blocks) == 0 {
		blocks = append(blocks, map[string]any{"type": "text", "text": text})
	}
	return blocks
}

func stringsTrim(s string) string {
	i, j := 0, len(s)
	for i < j && (s[i] == ' ' || s[i] == '\n' || s[i] == '\t') {
		i++
	}
	for j > i && (s[j-1] == ' ' || s[j-1] == '\n' || s[j-1] == '\t') {
		j--
	}
	return s[i:j]
}

func b64Decode(s string) ([]byte, error) {
	return base64Std.DecodeString(s)
}

func (p *AgentProc) Prompt(ctx context.Context, acpSessionID, text string) error {
	return p.PromptBlocks(ctx, acpSessionID, ContentBlocks(text, nil))
}

func (p *AgentProc) PromptBlocks(ctx context.Context, acpSessionID string, blocks []any) error {
	_, err := p.call(ctx, "session/prompt", map[string]any{
		"sessionId": acpSessionID,
		"prompt":    blocks,
	})
	return err
}

func (p *AgentProc) RespondResult(rpcID int64, result any) error {
	b := p.codec.EncodeResponse(rpcID, result)
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	_, err := p.stdin.Write(b)
	return err
}

func (p *AgentProc) RespondPermission(rpcID int64, outcome string) error {
	b := p.codec.EncodeResponse(rpcID, PermissionResult(outcome))
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	_, err := p.stdin.Write(b)
	return err
}

func (p *AgentProc) SetMode(ctx context.Context, acpSessionID, mode string) error {
	if mode == "" {
		return nil
	}
	_, err := p.call(ctx, "session/set_mode", map[string]any{"sessionId": acpSessionID, "modeId": mode})
	return err
}

func (p *AgentProc) noteModels(msg *AcpMessage) {
	if msg == nil {
		return
	}
	found := modelsFromResult(msg.Result)
	if len(found) == 0 {
		return
	}
	p.mu.Lock()
	p.models = found
	p.mu.Unlock()
}

func (p *AgentProc) SetModel(ctx context.Context, acpSessionID, modelID string) error {
	if modelID == "" || modelID == "auto" {
		return nil
	}
	p.mu.Lock()
	known := append([]ModelChoice(nil), p.models...)
	p.mu.Unlock()
	// The CLI slug is not a legal ACP model id. Skip it until the session list arrives.
	if len(known) == 0 {
		return nil
	}
	ids := make([]string, 0, len(known))
	for _, m := range known {
		ids = append(ids, m.ID)
	}
	base, effort, fast, ok := splitModelSlug(modelID, ids)
	if !ok {
		return nil
	}
	msg, err := p.call(ctx, "session/set_model", map[string]any{"sessionId": acpSessionID, "modelId": base})
	if err != nil || (effort == "" && fast == nil) {
		return err
	}
	opts := configOptionsFrom(msg.Result)
	if effort != "" {
		if id := optionAccepting(opts, effort, "thought_level", "reasoning_effort", "effort"); id != "" {
			if _, err := p.setConfig(ctx, acpSessionID, id, effort); err != nil {
				return err
			}
		}
	}
	if fast != nil {
		value := "false"
		if *fast {
			value = "true"
		}
		if id := optionAccepting(opts, value, "fast"); id != "" {
			if _, err := p.setConfig(ctx, acpSessionID, id, value); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *AgentProc) setConfig(ctx context.Context, acpSessionID, configID, value string) (*AcpMessage, error) {
	return p.call(ctx, "session/set_config_option", map[string]any{
		"sessionId": acpSessionID,
		"configId":  configID,
		"value":     value,
	})
}

func (p *AgentProc) Cancel(ctx context.Context, acpSessionID string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := p.call(ctx, "session/cancel", map[string]any{"sessionId": acpSessionID})
	return err
}
