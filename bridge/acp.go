package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
)

type AcpCodec struct {
	next atomic.Int64
}

func NewAcpCodec() *AcpCodec {
	c := &AcpCodec{}
	c.next.Store(0)
	return c
}

func (c *AcpCodec) EncodeRequest(method string, params any) ([]byte, int64) {
	id := c.next.Add(1)
	msg := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}
	b, _ := json.Marshal(msg)
	return append(b, '\n'), id
}

func (c *AcpCodec) EncodeResponse(id int64, result any) []byte {
	msg := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result":  result,
	}
	b, _ := json.Marshal(msg)
	return append(b, '\n')
}

func ParsePermission(msg *AcpMessage) (summary string, options []PermOption, rpcID int64) {
	var params struct {
		ToolCall struct {
			Title string `json:"title"`
		} `json:"toolCall"`
		Title   string `json:"title"`
		Options []struct {
			OptionID string `json:"optionId"`
			Name     string `json:"name"`
		} `json:"options"`
	}
	if msg != nil {
		_ = json.Unmarshal(msg.Params, &params)
		_ = json.Unmarshal(msg.ID, &rpcID)
	}
	summary = params.Title
	if summary == "" {
		summary = params.ToolCall.Title
	}
	if summary == "" {
		summary = "Tool permission"
	}
	for _, o := range params.Options {
		if o.OptionID == "" {
			continue
		}
		name := o.Name
		if name == "" {
			name = o.OptionID
		}
		options = append(options, PermOption{ID: o.OptionID, Name: name})
	}
	return summary, options, rpcID
}

func ParseClientRequest(msg *AcpMessage) (ClientPrompt, int64, error) {
	if msg == nil {
		return ClientPrompt{}, 0, fmt.Errorf("missing request")
	}
	var rpc int64
	_ = json.Unmarshal(msg.ID, &rpc)
	switch msg.Method {
	case "cursor/ask_question":
		var p struct {
			Title     string `json:"title"`
			Questions []struct {
				ID            string `json:"id"`
				Prompt        string `json:"prompt"`
				AllowMultiple bool   `json:"allowMultiple"`
				Options       []struct {
					ID          string `json:"id"`
					Label       string `json:"label"`
					Description string `json:"description"`
				} `json:"options"`
			} `json:"questions"`
		}
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return ClientPrompt{}, rpc, err
		}
		qs := make([]AskQuestion, 0, len(p.Questions))
		for _, q := range p.Questions {
			opts := make([]AskChoice, 0, len(q.Options))
			for _, o := range q.Options {
				if o.ID == "" {
					continue
				}
				label := o.Label
				if label == "" {
					label = o.ID
				}
				opts = append(opts, AskChoice{ID: o.ID, Label: label, Description: strings.TrimSpace(o.Description)})
			}
			qs = append(qs, AskQuestion{ID: q.ID, Prompt: q.Prompt, AllowMultiple: q.AllowMultiple, Options: opts})
		}
		title := p.Title
		if title == "" {
			title = "Question"
		}
		return ClientPrompt{Method: "ask_question", Title: title, Questions: qs}, rpc, nil
	case "cursor/create_plan":
		var p struct {
			Name     string     `json:"name"`
			Overview string     `json:"overview"`
			Plan     string     `json:"plan"`
			Todos    []TodoItem `json:"todos"`
		}
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return ClientPrompt{}, rpc, err
		}
		plan := p.Plan
		if len(plan) > 40000 {
			plan = plan[:40000]
		}
		title := p.Name
		if title == "" {
			title = "Plan"
		}
		return ClientPrompt{Method: "create_plan", Title: title, Name: p.Name, Overview: p.Overview, Plan: plan, Todos: p.Todos}, rpc, nil
	default:
		return ClientPrompt{}, rpc, fmt.Errorf("not a client prompt")
	}
}

func PromptResult(p ClientPrompt, reason string) map[string]any {
	inner := map[string]any{"outcome": p.Outcome}
	if p.Outcome == "answered" {
		ans := make([]any, 0, len(p.Answers))
		for _, a := range p.Answers {
			ids := a.SelectedOptionIDs
			if ids == nil {
				ids = []string{}
			}
			row := map[string]any{"questionId": a.QuestionID, "selectedOptionIds": ids}
			if a.Text != "" {
				row["text"] = a.Text
			}
			ans = append(ans, row)
		}
		inner["answers"] = ans
	}
	if p.Method == "create_plan" && p.Outcome == "accepted" && p.Plan != "" {
		inner["plan"] = p.Plan
	}
	if p.Outcome == "skipped" || p.Outcome == "rejected" {
		if reason == "" {
			reason = "Rejected"
		}
		inner["reason"] = reason
	}
	return map[string]any{"outcome": inner}
}

func ParseExtensionNotice(msg *AcpMessage) (*SessionUpdate, error) {
	if msg == nil {
		return nil, fmt.Errorf("missing notice")
	}
	switch msg.Method {
	case "cursor/task":
		var p struct {
			ToolCallID   string          `json:"toolCallId"`
			Description  string          `json:"description"`
			Prompt       string          `json:"prompt"`
			SubagentType json.RawMessage `json:"subagentType"`
			DurationMs   *int64          `json:"durationMs"`
		}
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return nil, err
		}
		text := p.Description
		if text == "" {
			text = decodeSubagentType(p.SubagentType)
		}
		if text == "" {
			text = "Subagent"
		}
		status := "in_progress"
		if p.DurationMs != nil {
			status = "completed"
		}
		return &SessionUpdate{Kind: "task", ToolKind: "subagent", ToolID: p.ToolCallID, Status: status, Text: text, Command: p.Prompt, Raw: msg.Params}, nil
	case "cursor/generate_image":
		var p struct {
			ToolCallID  string `json:"toolCallId"`
			Description string `json:"description"`
			FilePath    string `json:"filePath"`
		}
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return nil, err
		}
		text := p.Description
		if text == "" {
			text = "Image"
		}
		status := "in_progress"
		if p.FilePath != "" {
			status = "completed"
		}
		return &SessionUpdate{Kind: "image", ToolKind: "image", ToolID: p.ToolCallID, Status: status, Text: text, Command: p.FilePath, Raw: msg.Params}, nil
	default:
		return nil, fmt.Errorf("not an extension notice")
	}
}

func allowChoice(options []PermOption) string {
	for _, o := range options {
		id := strings.ToLower(o.ID + " " + o.Name)
		if strings.Contains(id, "allow") && !strings.Contains(id, "reject") && o.ID != "" {
			return o.ID
		}
	}
	if len(options) > 0 && options[0].ID != "" {
		return options[0].ID
	}
	return "allow-once"
}

func PermissionResult(optionID string) map[string]any {
	return map[string]any{
		"outcome": map[string]any{
			"outcome":  "selected",
			"optionId": optionID,
		},
	}
}

type AcpMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

func ParseAcpLine(line []byte) (*AcpMessage, error) {
	var m AcpMessage
	if err := json.Unmarshal(line, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// TodoItem is one row of a Cursor task list.
type TodoItem struct {
	ID      string `json:"id"`
	Content string `json:"content"`
	Status  string `json:"status"`
}

type SessionUpdate struct {
	SessionID    string
	Kind         string
	ToolKind     string
	Status       string
	Text         string
	Title        string
	ToolID       string
	Command      string
	Output       string
	Todos        []TodoItem
	MergeTodos   bool
	Edits        []FileEdit
	Mode         string
	ChildSession string
	Raw          json.RawMessage
}

func ParseSessionUpdate(msg *AcpMessage) (*SessionUpdate, error) {
	if msg.Method != "session/update" {
		return nil, fmt.Errorf("not session/update")
	}
	var p struct {
		SessionID string `json:"sessionId"`
		Update    struct {
			SessionUpdate     string          `json:"sessionUpdate"`
			Title             string          `json:"title"`
			Kind              string          `json:"kind"`
			Status            string          `json:"status"`
			ToolCallID        string          `json:"toolCallId"`
			Content           json.RawMessage `json:"content"`
			RawInput          json.RawMessage `json:"rawInput"`
			RawOutput         json.RawMessage `json:"rawOutput"`
			Name              string          `json:"name"`
			Task              string          `json:"task"`
			State             string          `json:"state"`
			SubagentSessionID string          `json:"subagentSessionId"`
			CurrentModeID     string          `json:"currentModeId"`
			Meta              struct {
				Cursor struct {
					ToolCallID string `json:"toolCallId"`
				} `json:"cursor"`
			} `json:"_meta"`
		} `json:"update"`
	}
	if err := json.Unmarshal(msg.Params, &p); err != nil {
		return nil, err
	}
	text := textFromContent(p.Update.Content)
	if text == "" {
		text = p.Update.Title
	}
	if text == "" {
		text = p.Update.Name
	}
	subagentEvent := p.Update.SessionUpdate == "subagent_spawned" || p.Update.SessionUpdate == "subagent_state_update"
	toolID := p.Update.ToolCallID
	if subagentEvent && p.Update.Meta.Cursor.ToolCallID != "" {
		toolID = p.Update.Meta.Cursor.ToolCallID
	}
	if toolID == "" && !syntheticSubagentID(p.Update.SubagentSessionID) {
		toolID = p.Update.SubagentSessionID
	}
	child := p.Update.SubagentSessionID
	if syntheticSubagentID(child) {
		child = ""
	}
	command := ""
	status := p.Update.Status
	if subagentEvent {
		command = p.Update.Task
		if status == "" {
			status = p.Update.State
		}
		if p.Update.SessionUpdate == "subagent_spawned" && status == "" {
			status = "in_progress"
		}
	}
	edits, editTool := parseFileEdits(msg.Params)
	if editTool != "" {
		toolID = editTool
	}
	todos, merge := parseTodos(p.Update.RawInput)
	if command == "" {
		command = activityCommand(p.Update.Kind, p.Update.RawInput, p.Update.Title)
	}
	title := p.Update.Title
	kind := p.Update.Kind
	if task, desc, prompt := taskToolFields(kind, title, p.Update.RawInput, p.Update.RawOutput); task {
		kind = "subagent"
		if desc != "" {
			text = desc
			title = desc
		}
		if prompt != "" {
			command = prompt
		}
	}
	return &SessionUpdate{
		SessionID:    p.SessionID,
		Kind:         p.Update.SessionUpdate,
		ToolKind:     kind,
		Status:       status,
		Text:         text,
		Title:        title,
		ToolID:       toolID,
		Command:      command,
		Mode:         p.Update.CurrentModeID,
		ChildSession: child,
		Output:       activityOutput(p.Update.RawOutput),
		Todos:        todos,
		MergeTodos:   merge,
		Edits:        edits,
		Raw:          msg.Params,
	}, nil
}

func decodeSubagentType(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var name string
	if json.Unmarshal(raw, &name) == nil {
		return name
	}
	var custom struct {
		Custom string `json:"custom"`
	}
	if json.Unmarshal(raw, &custom) == nil {
		return custom.Custom
	}
	return ""
}

func syntheticSubagentID(id string) bool {
	return strings.Contains(id, ".")
}

func taskToolFields(kind, title string, rawIn, rawOut json.RawMessage) (bool, string, string) {
	var in struct {
		ToolName    string `json:"_toolName"`
		Prompt      string `json:"prompt"`
		Description string `json:"description"`
	}
	if len(rawIn) > 0 && string(rawIn) != "null" {
		_ = json.Unmarshal(rawIn, &in)
	}
	desc := strings.TrimSpace(in.Description)
	trimmed := strings.TrimSpace(title)
	if desc == "" && strings.HasPrefix(trimmed, "Task:") {
		desc = strings.TrimSpace(strings.TrimPrefix(trimmed, "Task:"))
	}
	task := in.ToolName == "task" || strings.HasPrefix(trimmed, "Task:")
	if !task && (kind == "other" || kind == "") && taskResult(rawOut) {
		task = true
	}
	return task, desc, in.Prompt
}

func taskResult(raw json.RawMessage) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return false
	}
	var out map[string]json.RawMessage
	if json.Unmarshal(raw, &out) != nil {
		return false
	}
	_, duration := out["durationMs"]
	_, background := out["isBackground"]
	return duration || background
}

func ParseTodoUpdate(msg *AcpMessage) (*SessionUpdate, error) {
	if msg.Method != "cursor/update_todos" {
		return nil, fmt.Errorf("not cursor/update_todos")
	}
	var p struct {
		ToolCallID string          `json:"toolCallId"`
		Merge      bool            `json:"merge"`
		Todos      json.RawMessage `json:"todos"`
	}
	if err := json.Unmarshal(msg.Params, &p); err != nil {
		return nil, err
	}
	todos := decodeTodos(p.Todos)
	return &SessionUpdate{
		Kind:       "todo",
		ToolKind:   "todo",
		ToolID:     p.ToolCallID,
		Status:     todosRunStatus(todos),
		Text:       "Tasks",
		Todos:      todos,
		MergeTodos: p.Merge,
		Raw:        msg.Params,
	}, nil
}

func textFromContent(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var one struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &one) == nil && one.Text != "" {
		return one.Text
	}
	return ""
}

func parseFileEdits(params json.RawMessage) ([]FileEdit, string) {
	var p struct {
		Update struct {
			ToolCallID string            `json:"toolCallId"`
			Content    []json.RawMessage `json:"content"`
		} `json:"update"`
	}
	if json.Unmarshal(params, &p) != nil {
		return nil, ""
	}
	var edits []FileEdit
	for _, raw := range p.Update.Content {
		var item struct {
			Type    string  `json:"type"`
			Path    string  `json:"path"`
			OldText *string `json:"oldText"`
			NewText *string `json:"newText"`
		}
		if json.Unmarshal(raw, &item) != nil || item.Type != "diff" || item.Path == "" {
			continue
		}
		oldText, newText := "", ""
		if item.OldText != nil {
			oldText = *item.OldText
		}
		if item.NewText != nil {
			newText = *item.NewText
		}
		edits = append(edits, BuildFileEdit(p.Update.ToolCallID, item.Path, oldText, newText))
	}
	return edits, p.Update.ToolCallID
}

func parseTodos(raw json.RawMessage) ([]TodoItem, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, false
	}
	var in struct {
		Todos json.RawMessage `json:"todos"`
		Merge *bool           `json:"merge"`
	}
	if json.Unmarshal(raw, &in) != nil {
		return nil, false
	}
	todos := decodeTodos(in.Todos)
	merge := in.Merge != nil && *in.Merge
	return todos, merge
}

func decodeTodos(raw json.RawMessage) []TodoItem {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var arr []struct {
		ID      string          `json:"id"`
		Content string          `json:"content"`
		Status  json.RawMessage `json:"status"`
	}
	if json.Unmarshal(raw, &arr) != nil {
		return nil
	}
	var out []TodoItem
	for _, item := range arr {
		if item.ID == "" && item.Content == "" {
			continue
		}
		out = append(out, TodoItem{ID: item.ID, Content: item.Content, Status: todoStatus(item.Status)})
	}
	return out
}

func todoStatus(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "pending"
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		switch s {
		case "pending", "in_progress", "completed", "cancelled":
			return s
		default:
			return "pending"
		}
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		switch n {
		case 2:
			return "in_progress"
		case 3:
			return "completed"
		case 4:
			return "cancelled"
		default:
			return "pending"
		}
	}
	return "pending"
}

func todosRunStatus(todos []TodoItem) string {
	if len(todos) == 0 {
		return "pending"
	}
	allDone := true
	for _, t := range todos {
		if t.Status == "in_progress" {
			return "in_progress"
		}
		if t.Status != "completed" && t.Status != "cancelled" {
			allDone = false
		}
	}
	if allDone {
		return "completed"
	}
	return "pending"
}

func activityCommand(kind string, raw json.RawMessage, title string) string {
	var in struct {
		Command string `json:"command"`
		Path    string `json:"path"`
		Pattern string `json:"pattern"`
		Query   string `json:"query"`
		URL     string `json:"url"`
	}
	if len(raw) > 0 && string(raw) != "null" {
		_ = json.Unmarshal(raw, &in)
	}
	switch kind {
	case "execute":
		if in.Command != "" {
			return clipText(in.Command, 2000)
		}
		return clipText(unwrapTicks(title), 2000)
	case "read", "edit", "delete":
		if in.Path != "" {
			return in.Path
		}
	case "search":
		if in.Pattern != "" {
			return in.Pattern
		}
		if in.Query != "" {
			return in.Query
		}
	case "fetch":
		if in.URL != "" {
			return in.URL
		}
	}
	return ""
}

func activityOutput(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var o struct {
		ExitCode *int   `json:"exitCode"`
		Stdout   string `json:"stdout"`
		Stderr   string `json:"stderr"`
		Content  string `json:"content"`
		Error    string `json:"error"`
	}
	if json.Unmarshal(raw, &o) != nil {
		return clipText(string(raw), 6000)
	}
	var b strings.Builder
	if o.Stdout != "" {
		b.WriteString(o.Stdout)
	}
	if o.Stderr != "" {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(o.Stderr)
	}
	if o.Content != "" {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(o.Content)
	}
	if o.Error != "" {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(o.Error)
	}
	if o.ExitCode != nil && *o.ExitCode != 0 {
		fmt.Fprintf(&b, "\nexit %d", *o.ExitCode)
	}
	return clipText(b.String(), 6000)
}

func unwrapTicks(title string) string {
	t := strings.TrimSpace(title)
	if len(t) >= 2 && strings.HasPrefix(t, "`") && strings.HasSuffix(t, "`") {
		return t[1 : len(t)-1]
	}
	return ""
}

func clipText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "\n… truncated"
}
