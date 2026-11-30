// Package agent holds the conversation model of Lingzhu and the replies it
// streams from a model.
package agent

import (
	"context"
	"encoding/json"
	"errors"
)

// Role is who wrote a message.
type Role uint8

const (
	RoleUser Role = iota
	RoleAssistant
	RoleSystem
	RoleTool
	// RoleNotice is a quiet event in the timeline, as instructions changing.
	// The model reads it as a system message; the view draws it as a line.
	RoleNotice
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
// view shows when the tool changed files. OutputPath names the full output
// when it was too long to keep inline.
type ToolResult struct {
	Output     string
	Diff       string
	OutputPath string
	Truncated  bool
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
	// OutputPath names the saved full output when Output was cut short.
	OutputPath string `json:"output_path,omitempty"`
	Truncated  bool   `json:"truncated,omitempty"`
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
	// ErrorDismissed says the user closed a prompt a tool opened.
	ErrorDismissed = "dismissed"
	// ErrorNoTools says the model called a tool without any being offered.
	ErrorNoTools = "no_tools"
)

// ErrDismissed says the user closed a prompt a tool opened, which is not a
// failure of the call.
var ErrDismissed = errors.New("the user dismissed the prompt")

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

// InstructionSnapshot is the instructions a step runs under and the digest
// of each file they came from.
type InstructionSnapshot struct {
	Text    string
	Digests map[string]string
}

// InstructionChange names the instruction files that appeared, changed or
// went away since a conversation last saw them.
type InstructionChange struct {
	Added   []string
	Changed []string
	Removed []string
}

// Empty reports whether the instruction set is the same.
func (c InstructionChange) Empty() bool {
	return len(c.Added) == 0 && len(c.Changed) == 0 && len(c.Removed) == 0
}

// SendOptions says what answers a message and how its progress reaches the
// view. A nil Post completes synchronously, as tests do.
type SendOptions struct {
	Post  func(func())
	Model Model
	Tools ToolExecutor
	// Instructions returns the current instructions without reading them
	// again; the loop calls it before every step, so a change mid-turn
	// reaches the next step.
	Instructions func() InstructionSnapshot
	// InstructionsNotice says a change in the interface's language. The
	// loop adds it to the timeline after the first step that sees it.
	InstructionsNotice func(InstructionChange) string
	// ContextWindow and MaxOutput size the request budget; zero leaves the
	// model's window unknown and skips compaction.
	ContextWindow int
	MaxOutput     int
	// FormatError says a model failure in the interface's language. A nil
	// FormatError uses the error's own text.
	FormatError func(error) string
	// OnFinish runs once when the reply is over, however it ended, so the
	// app can save it without saving every step in between.
	OnFinish func()
}
