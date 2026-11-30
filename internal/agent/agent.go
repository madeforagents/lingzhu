// Package agent holds the conversation model of Lingzhu and the replies it
// streams from a model.
package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"lingzhu/internal/permission"
)

// Role is who wrote a message.
type Role uint8

const (
	RoleUser Role = iota
	RoleAssistant
	RoleSystem
	RoleTool
)

// ToolCall is one function call a model asked for.
type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// ToolDef describes a tool a model may call.
type ToolDef struct {
	Name        string
	Description string
	Parameters  json.RawMessage
}

// ToolResult is what a tool returned: text the model reads and a diff the
// view shows when the tool changed files.
type ToolResult struct {
	Output string
	Diff   string
}

// ToolExecutor offers tools to a model and runs the calls it makes.
type ToolExecutor interface {
	Tools() []ToolDef
	Execute(ctx context.Context, call ToolCall) (ToolResult, error)
}

// ToolCallDelta is a piece of a streamed tool call. Providers split the name
// and arguments across events, indexed from zero.
type ToolCallDelta struct {
	Index     int
	ID        string
	Name      string
	Arguments string
}

// Part is one piece of a message: text, reasoning or a tool call with its
// result.
type Part struct {
	Type       string `json:"type"`
	Text       string `json:"text,omitempty"`
	Status     string `json:"status,omitempty"`
	ToolCallID string `json:"tool_call_id,omitempty"`
	Tool       string `json:"tool,omitempty"`
	Input      string `json:"input,omitempty"`
	Output     string `json:"output,omitempty"`
	Error      string `json:"error,omitempty"`
	// ErrorKind says why a failed part failed, so the view can say it
	// without reading the error text.
	ErrorKind string `json:"error_kind,omitempty"`
	Diff      string `json:"diff,omitempty"`
}

// Part types.
const (
	PartText      = "text"
	PartTool      = "tool"
	PartReasoning = "reasoning"
)

// Part statuses.
const (
	PartStreaming = "streaming"
	PartRunning   = "running"
	PartDone      = "done"
	PartError     = "error"
)

// Error kinds of a failed part.
const (
	// ErrorCanceled says the user stopped the reply.
	ErrorCanceled = "canceled"
	// ErrorDenied says a permission rule or the user refused the call.
	ErrorDenied = "denied"
	// ErrorNoTools says the model called a tool without any being offered.
	ErrorNoTools = "no_tools"
)

// ErrToolLimit says a reply stopped after too many tool calls.
const ErrToolLimit = "tool call limit reached"

// Message is one turn of a conversation. Text grows while an assistant
// reply streams in; Done is true once it is whole, and Err says why a
// request failed. Parts keep the text, reasoning and tool calls in the
// order they arrived.
type Message struct {
	ID         uint64
	Role       Role
	Text       string
	Done       bool
	Err        string
	Parts      []Part
	ToolCalls  []ToolCall
	ToolCallID string
}

// Chunk is a piece of a streaming reply, its reasoning, a tool call being
// built, or the error that ended it.
type Chunk struct {
	Reasoning string
	Text      string
	ToolCall  *ToolCallDelta
	Err       error
}

// Model answers a conversation's messages, streaming its reply.
type Model interface {
	Stream(ctx context.Context, messages []Message, tools []ToolDef) (<-chan Chunk, error)
}

// SendOptions says what answers a message and how its progress reaches the
// view. A nil Post completes synchronously, as tests do.
type SendOptions struct {
	Post  func(func())
	Model Model
	Tools ToolExecutor
	// FormatError says a model failure in the interface's language. A nil
	// FormatError uses the error's own text.
	FormatError func(error) string
	// OnFinish runs once when the reply is over, however it ended, so the
	// app can save it without saving every step in between.
	OnFinish func()
}

// Conversation is one chat: its title, its draft, its messages, the model
// that answers it, and when it last changed.
type Conversation struct {
	ID        uint64
	Title     string
	Draft     string
	Messages  []*Message
	UpdatedAt time.Time

	// ModelProvider and ModelID choose this conversation's model. Empty
	// means it uses the first configured model.
	ModelProvider string
	ModelID       string

	// SessionID identifies the conversation to providers that route or
	// cache by session, such as OpenCode Go.
	SessionID string

	// Workspace is the folder the agent works in. Empty means no tools.
	Workspace string

	// Closed hides a saved conversation from the sidebar while keeping its
	// history in the database.
	Closed bool

	// Temporary is a draft conversation: its text and settings are kept
	// between launches, but it becomes a saved session with its first
	// message.
	Temporary bool

	cancel context.CancelFunc
}

// NewConversation makes an empty conversation with id.
func NewConversation(id uint64) *Conversation {
	return &Conversation{ID: id, UpdatedAt: time.Now(), SessionID: NewSessionID()}
}

// NewSessionID makes an opaque id that is stable for the conversation.
func NewSessionID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	return "ses_" + hex.EncodeToString(b[:])
}

// Streaming reports whether the last reply is still coming.
func (conv *Conversation) Streaming() bool {
	n := len(conv.Messages)
	return n > 0 && conv.Messages[n-1].Role == RoleAssistant && !conv.Messages[n-1].Done
}

// Send appends text as the user's message and streams the reply from the
// model, or the demo when it is nil. It reports whether it sent anything.
func (conv *Conversation) Send(text string, opts SendOptions) bool {
	text = strings.TrimSpace(text)
	if text == "" || conv.Streaming() {
		return false
	}
	conv.Draft = ""
	conv.UpdatedAt = time.Now()
	conv.add(RoleUser, text, true)
	if conv.Title == "" {
		conv.Title = titleFrom(text)
	}
	if opts.Post == nil {
		if demo, ok := opts.Model.(Demo); opts.Model == nil || ok {
			reply := conv.add(RoleAssistant, "", false)
			if ok {
				reply.Text = demo.text()
			} else {
				reply.Text = demoReply
			}
			reply.Done = true
			reply.Parts = []Part{{Type: PartText, Text: reply.Text, Status: PartDone}}
			return true
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	conv.cancel = cancel
	if opts.Post == nil {
		defer cancel()
		conv.run(ctx, opts)
		return true
	}
	go func() {
		defer cancel()
		conv.run(ctx, opts)
	}()
	return true
}

// maxToolSteps bounds a reply that keeps calling tools.
const maxToolSteps = 24

// run streams one reply, running its tool calls and asking the model again
// until it answers without one.
func (conv *Conversation) run(ctx context.Context, opts SendOptions) {
	if opts.OnFinish != nil {
		defer opts.OnFinish()
	}
	post := opts.Post
	if post == nil {
		post = func(func()) {}
	}
	model := opts.Model
	if model == nil {
		model = Demo{}
	}
	var defs []ToolDef
	if opts.Tools != nil {
		defs = opts.Tools.Tools()
	}
	prompt := systemPrompt(conv.Workspace, defs)
	for step := 0; step < maxToolSteps; step++ {
		if ctx.Err() != nil {
			return
		}
		messages := conv.history(prompt)
		reply := conv.add(RoleAssistant, "", false)
		ch, err := model.Stream(ctx, messages, defs)
		if err != nil {
			if ctx.Err() == nil {
				reply.Err, reply.Done = sayError(opts, err), true
				reply.PartsDone()
				post(func() {})
			}
			return
		}
		textPart := -1
		reasoningPart := -1
		pending := map[int]*pendingCall{}
		for chunk := range ch {
			if chunk.Err != nil {
				if ctx.Err() == nil {
					reply.Err, reply.Done = sayError(opts, chunk.Err), true
					reply.PartsDone()
					post(func() {})
				}
				return
			}
			if chunk.Reasoning != "" {
				if reasoningPart < 0 {
					reply.Parts = append(reply.Parts, Part{Type: PartReasoning, Status: PartStreaming})
					reasoningPart = len(reply.Parts) - 1
				}
				reply.Parts[reasoningPart].Text += chunk.Reasoning
				post(func() {})
			}
			if chunk.Text != "" {
				if textPart < 0 {
					reply.Parts = append(reply.Parts, Part{Type: PartText, Status: PartStreaming})
					textPart = len(reply.Parts) - 1
				}
				reply.Text += chunk.Text
				reply.Parts[textPart].Text += chunk.Text
				post(func() {})
			}
			if chunk.ToolCall != nil {
				call := pending[chunk.ToolCall.Index]
				if call == nil {
					call = &pendingCall{}
					pending[chunk.ToolCall.Index] = call
				}
				call.add(chunk.ToolCall)
			}
		}
		if ctx.Err() != nil {
			reply.Done = true
			reply.PartsDone()
			return
		}
		if reasoningPart >= 0 {
			reply.Parts[reasoningPart].Status = PartDone
		}
		if textPart >= 0 {
			reply.Parts[textPart].Status = PartDone
		}
		calls := orderedCalls(pending)
		if len(calls) == 0 {
			reply.Done = true
			post(func() {})
			return
		}
		first := len(reply.Parts)
		for _, call := range calls {
			reply.Parts = append(reply.Parts, Part{
				Type:       PartTool,
				Status:     PartRunning,
				ToolCallID: call.ID,
				Tool:       call.Name,
				Input:      call.Arguments,
			})
		}
		post(func() {})
		for i, call := range calls {
			part := &reply.Parts[first+i]
			if opts.Tools == nil {
				part.Status = PartError
				part.Error = "no tools are available"
				part.ErrorKind = ErrorNoTools
				post(func() {})
				continue
			}
			result, err := opts.Tools.Execute(ctx, call)
			if ctx.Err() != nil {
				part.Status = PartError
				part.Error = ctx.Err().Error()
				part.ErrorKind = ErrorCanceled
				post(func() {})
				reply.Done = true
				return
			}
			if err != nil {
				part.Status = PartError
				part.Error = err.Error()
				part.ErrorKind = errorKind(err)
			} else {
				part.Status = PartDone
				part.Output = result.Output
				part.Diff = result.Diff
			}
			post(func() {})
		}
		reply.SyncParts()
		reply.Done = true
		post(func() {})
		if step == maxToolSteps-1 {
			last := conv.add(RoleAssistant, "", true)
			last.Err = ErrToolLimit
			post(func() {})
			return
		}
	}
}

// sayError says a model failure in the interface's language, through the
// formatter the app gave, or in the error's own words.
func sayError(opts SendOptions, err error) string {
	if opts.FormatError != nil {
		return opts.FormatError(err)
	}
	return err.Error()
}

// errorKind says why a tool call failed, in the terms the view uses.
func errorKind(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return ErrorCanceled
	case errors.Is(err, permission.ErrDenied):
		return ErrorDenied
	}
	return ""
}

// StopTools marks the tool parts a stop cut short as canceled.
func (m *Message) StopTools() {
	for i := range m.Parts {
		if m.Parts[i].Type == PartTool && m.Parts[i].Status == PartRunning {
			m.Parts[i].Status = PartError
			m.Parts[i].Error = context.Canceled.Error()
			m.Parts[i].ErrorKind = ErrorCanceled
		}
	}
}

// PartsDone stops the streaming mark of every text and reasoning part.
func (m *Message) PartsDone() {
	for i := range m.Parts {
		if (m.Parts[i].Type == PartText || m.Parts[i].Type == PartReasoning) && m.Parts[i].Status == PartStreaming {
			m.Parts[i].Status = PartDone
		}
	}
}

// pendingCall assembles the pieces of a streamed tool call.
type pendingCall struct {
	id, name, arguments strings.Builder
}

func (p *pendingCall) add(delta *ToolCallDelta) {
	if delta.ID != "" {
		p.id.Reset()
		p.id.WriteString(delta.ID)
	}
	if delta.Name != "" {
		p.name.WriteString(delta.Name)
	}
	if delta.Arguments != "" {
		p.arguments.WriteString(delta.Arguments)
	}
}

// orderedCalls returns the assembled calls in the order the model made them.
func orderedCalls(pending map[int]*pendingCall) []ToolCall {
	if len(pending) == 0 {
		return nil
	}
	maxIndex := -1
	for index := range pending {
		if index > maxIndex {
			maxIndex = index
		}
	}
	calls := make([]ToolCall, 0, len(pending))
	for index := 0; index <= maxIndex; index++ {
		call := pending[index]
		if call == nil {
			continue
		}
		id := call.id.String()
		if id == "" {
			id = "call_" + time.Now().Format("150405.000000")
		}
		name := strings.TrimSpace(call.name.String())
		arguments := strings.TrimSpace(call.arguments.String())
		if arguments == "" {
			arguments = "{}"
		}
		calls = append(calls, ToolCall{ID: id, Name: name, Arguments: arguments})
	}
	return calls
}

// Stop ends the reply that is streaming.
func (conv *Conversation) Stop() {
	n := len(conv.Messages)
	if n > 0 && conv.Messages[n-1].Role == RoleAssistant {
		conv.Messages[n-1].Done = true
		conv.Messages[n-1].StopTools()
		conv.Messages[n-1].PartsDone()
	}
	if conv.cancel != nil {
		conv.cancel()
		conv.cancel = nil
	}
}

// history copies the messages to send: what a model reads, without what it
// is about to write. Tool results follow the assistant message that asked
// for them.
func (conv *Conversation) history(prompt string) []Message {
	out := make([]Message, 0, len(conv.Messages)+4)
	if prompt != "" {
		out = append(out, Message{Role: RoleSystem, Text: prompt})
	}
	for _, m := range conv.Messages {
		if m.Role == RoleAssistant && !m.Done {
			continue
		}
		// Parts are the record of a message; Text and ToolCalls follow them.
		copied := *m
		copied.SyncParts()
		out = append(out, copied)
		if copied.Role != RoleAssistant || len(copied.ToolCalls) == 0 {
			continue
		}
		for _, call := range copied.ToolCalls {
			out = append(out, Message{
				Role:       RoleTool,
				ToolCallID: call.ID,
				Text:       copied.toolOutput(call.ID),
			})
		}
	}
	return out
}

// toolOutput is what a tool call returned, as the model reads it.
func (m *Message) toolOutput(callID string) string {
	for _, part := range m.Parts {
		if part.Type != PartTool || part.ToolCallID != callID {
			continue
		}
		if part.Error != "" {
			return "Error: " + part.Error
		}
		if part.Output != "" {
			return part.Output
		}
		return "Tool returned no output"
	}
	return "Tool returned no output"
}

// add appends a message and returns it.
func (conv *Conversation) add(r Role, text string, done bool) *Message {
	m := &Message{ID: uint64(len(conv.Messages) + 1), Role: r, Text: text, Done: done}
	conv.Messages = append(conv.Messages, m)
	return m
}

// titleFrom makes a conversation title out of its first message.
func titleFrom(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) > 24 {
		runes = append(runes[:24], '…')
	}
	return string(runes)
}

// ToolCallsFromParts restores the calls an assistant message made from its
// persisted tool parts.
func ToolCallsFromParts(parts []Part) []ToolCall {
	var calls []ToolCall
	for _, part := range parts {
		if part.Type != PartTool || part.ToolCallID == "" {
			continue
		}
		calls = append(calls, ToolCall{
			ID:        part.ToolCallID,
			Name:      part.Tool,
			Arguments: part.Input,
		})
	}
	return calls
}

// SyncParts makes Text and ToolCalls agree with Parts, which is the one
// record of what a message holds. A message that only has text keeps a text
// part for it, so older rows and the demo reply read the same way.
func (m *Message) SyncParts() {
	if len(m.Parts) == 0 {
		if m.Text != "" {
			m.Parts = []Part{{Type: PartText, Text: m.Text, Status: PartDone}}
		}
		m.ToolCalls = nil
		return
	}
	if m.Text != "" && !hasTextPart(m.Parts) {
		// An older row stored its text beside the parts.
		m.Parts = append([]Part{{Type: PartText, Text: m.Text, Status: PartDone}}, m.Parts...)
	}
	var text strings.Builder
	for i := range m.Parts {
		if m.Parts[i].Type == PartText {
			text.WriteString(m.Parts[i].Text)
		}
	}
	m.Text = text.String()
	m.ToolCalls = ToolCallsFromParts(m.Parts)
}

// hasTextPart reports whether a message already has a text part.
func hasTextPart(parts []Part) bool {
	for _, part := range parts {
		if part.Type == PartText {
			return true
		}
	}
	return false
}

// Normalize makes a loaded conversation whole: a reply that was streaming
// when the app quit comes back finished, and one that never got anything
// goes.
func (conv *Conversation) Normalize() {
	for _, m := range conv.Messages {
		m.Done = true
		for i := range m.Parts {
			if m.Parts[i].Status == PartRunning || m.Parts[i].Status == PartStreaming {
				m.Parts[i].Status = PartDone
			}
		}
		m.SyncParts()
	}
	if n := len(conv.Messages); n > 0 {
		last := conv.Messages[n-1]
		if last.Role == RoleAssistant && last.Text == "" && last.Err == "" && len(last.Parts) == 0 {
			conv.Messages = conv.Messages[:n-1]
		}
	}
}
