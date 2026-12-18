// Package agent holds the conversation model of Lingzhu and the replies it streams from a model.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Role is who wrote a message.
type Role uint8

const (
	RoleUser Role = iota
	RoleAssistant
	RoleSystem
	RoleTool
	// RoleNotice is a quiet event in the timeline, as instructions changing. The model reads it as a system message; the view draws it as a line.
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

// ToolResult is what a tool returned: text the model reads and a diff the view shows when the tool changed files. OutputID names the full output when it was too long to keep inline. Image and Images are data URIs when the tool returned pictures. Loaded lists instruction files the call loaded into context.
type ToolResult struct {
	Output    string
	Diff      string
	OutputID  string
	Truncated bool
	Image     string
	Images    []string
	Loaded    []string
}

// ToolExecutor offers tools to a model and runs the calls it makes.
type ToolExecutor interface {
	Tools() []ToolDef
	Execute(ctx context.Context, call ToolCall) (ToolResult, error)
}

// ToolCallDelta is a piece of a streamed tool call. Providers split the name and arguments across events, indexed from zero.
type ToolCallDelta struct {
	Index     int
	ID        string
	Name      string
	Arguments string
}

// Part is one piece of a message: text, reasoning or a tool call with its result.
type Part struct {
	Type   string `json:"type"`
	Text   string `json:"text,omitempty"`
	Status string `json:"status,omitempty"`
	// Dispatched says the call left the model stream and became a real tool call.
	Dispatched bool   `json:"dispatched,omitempty"`
	ToolCallID string `json:"tool_call_id,omitempty"`
	Tool       string `json:"tool,omitempty"`
	Input      string `json:"input,omitempty"`
	Output     string `json:"output,omitempty"`
	Error      string `json:"error,omitempty"`
	// ErrorKind says why a failed part failed, so the view can say it without reading the error text.
	ErrorKind string `json:"error_kind,omitempty"`
	Diff      string `json:"diff,omitempty"`
	// OutputID names the saved full output when Output was cut short.
	OutputID string `json:"output_id,omitempty"`
	// Truncated says Output was cut short.
	Truncated bool `json:"truncated,omitempty"`
	// Outcome says how a notice part ended: NoticeDone, NoticeFailed or NoticeStopped.
	Outcome string `json:"outcome,omitempty"`
	// Image is a data URI for an image part: a user attachment, or a picture a tool returned.
	Image string `json:"image,omitempty"`
	// Images holds additional pictures a tool returned beyond Image.
	Images []string `json:"images,omitempty"`
	// Loaded names instruction files a call loaded into context.
	Loaded []string `json:"loaded,omitempty"`
	// StartedAt and CompletedAt say when a tool call began and settled, in Unix milliseconds, so the view can say how long it took.
	StartedAt   int64 `json:"started_at,omitempty"`
	CompletedAt int64 `json:"completed_at,omitempty"`
}

// Part types.
const (
	PartText      = "text"
	PartTool      = "tool"
	PartReasoning = "reasoning"
	// PartImage is a picture attached to a user message or returned by a tool; Text is its mime type, Input its name, Image its data URI.
	PartImage = "image"
	// PartNotice is the card a quiet notice row draws, as a background command's result.
	PartNotice = "notice"
)

// Notice kinds.
const (
	// NoticeBackground is a background command that ended.
	NoticeBackground = "background"
	// NoticeSubagent is a background subagent that ended.
	NoticeSubagent = "subagent"
	// NoticeGoal is a goal loop event.
	NoticeGoal = "goal"
)

// Notice outcomes.
const (
	NoticeDone    = "done"
	NoticeFailed  = "failed"
	NoticeStopped = "stopped"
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
	// ErrorIncomplete says a reply was cut off before its tool call finished.
	ErrorIncomplete = "incomplete"
)

// ErrDismissed says the user closed a prompt a tool opened, which is not a failure of the call.
var ErrDismissed = errors.New("the user dismissed the prompt")

// ErrContextOverflow marks a request a provider refused because it is longer than the model's context window.
var ErrContextOverflow = errors.New("context window exceeded")

// ErrMediaLimit marks a request a provider refused for too many or too large inline pictures.
var ErrMediaLimit = errors.New("media limit exceeded")

// ErrContentFilter marks a reply stopped by the model's content filter.
var ErrContentFilter = errors.New("the model reply was blocked by its content filter")

// ErrOutputLimit marks a reply the model stopped because it reached its output limit.
var ErrOutputLimit = errors.New("the model reply reached its output limit")

// ErrToolLimit is kept for replies saved before the tool-step limit was removed.
const ErrToolLimit = "tool call limit reached"

// TokenUsage is what a provider reported for one model call. Input is the provider's prompt count; the cache fields break out the cached part.
type TokenUsage struct {
	Input      int `json:"input,omitempty"`
	Output     int `json:"output,omitempty"`
	Reasoning  int `json:"reasoning,omitempty"`
	CacheRead  int `json:"cache_read,omitempty"`
	CacheWrite int `json:"cache_write,omitempty"`
}

// MessageError is a model failure kept apart from the text a message shows.
type MessageError struct {
	Kind    string `json:"kind,omitempty"`
	Status  string `json:"status,omitempty"`
	Body    string `json:"body,omitempty"`
	Message string `json:"message,omitempty"`
}

// MessageRetry says that a refused request is being compacted and tried again.
type MessageRetry struct {
	Attempt int    `json:"attempt,omitempty"`
	Message string `json:"message,omitempty"`
	// At is when the next attempt runs, in Unix milliseconds; zero when it runs at once.
	At int64 `json:"at,omitempty"`
}

// ReasoningNative is provider-owned reasoning data kept for replay: the scalar field it arrived in, structured details and opaque state.
type ReasoningNative struct {
	Field   string          `json:"field,omitempty"`
	Details json.RawMessage `json:"details,omitempty"`
	Opaque  string          `json:"opaque,omitempty"`
}

// MessageMeta records the model call that wrote a message: what answered it, what the service reported, and when it ran. Times are Unix milliseconds.
type MessageMeta struct {
	StepID          string          `json:"step_id,omitempty"`
	Provider        string          `json:"provider,omitempty"`
	Model           string          `json:"model,omitempty"`
	ReasoningEffort string          `json:"reasoning_effort,omitempty"`
	ResponseID      string          `json:"response_id,omitempty"`
	ResponseModel   string          `json:"response_model,omitempty"`
	Finish          string          `json:"finish,omitempty"`
	RawFinish       string          `json:"raw_finish,omitempty"`
	Tokens          *TokenUsage     `json:"tokens,omitempty"`
	Cost            float64         `json:"cost,omitempty"`
	Native          json.RawMessage `json:"native,omitempty"`
	Error           *MessageError   `json:"error,omitempty"`
	Retry           *MessageRetry   `json:"retry,omitempty"`
	CreatedAt       int64           `json:"created_at,omitempty"`
	FirstTokenAt    int64           `json:"first_token_at,omitempty"`
	CompletedAt     int64           `json:"completed_at,omitempty"`
}

// Attachment is a picture the user attached to a message, as a data URI with the name and mime type it arrived under.
type Attachment struct {
	Name string
	Mime string
	Data string
}

// Message is one turn of a conversation. Text grows while an assistant reply streams in; Done is true once it is whole, and Err says why a request failed. Parts keep the text, reasoning and tool calls in the order they arrived. Meta records the model call behind an assistant message. Images holds data URIs for a history copy the loop builds from a tool's picture; it is never persisted.
type Message struct {
	ID         uint64
	Role       Role
	Text       string
	Done       bool
	Err        string
	Parts      []Part
	ToolCalls  []ToolCall
	ToolCallID string
	Meta       *MessageMeta
	Images     []string
	// NativeItems carries a provider-made compaction window verbatim in a history copy; transports that cannot replay it skip it.
	NativeItems []json.RawMessage
}

// NoticeCard is what a quiet notice row draws: a status line, the command it ran, and the call it came from.
type NoticeCard struct {
	Kind    string
	Title   string
	Command string
	Output  string
	// ID names the full output kept by the app, when Output was cut short.
	ID string
	// CallID is the tool call that started the work, which the row reveals when clicked.
	CallID string
	// Outcome is NoticeDone, NoticeFailed or NoticeStopped.
	Outcome string
}

// NoticePart returns the card a notice row draws, or nil.
func (m *Message) NoticePart() *Part {
	for i := range m.Parts {
		if m.Parts[i].Type == PartNotice {
			return &m.Parts[i]
		}
	}
	return nil
}

// ResponseMeta is what a provider reported while one reply streamed.
type ResponseMeta struct {
	ID        string
	Model     string
	Finish    string
	RawFinish string
	Tokens    *TokenUsage
	Native    *ReasoningNative
}

// Chunk is a piece of a streaming reply, its reasoning, a tool call being built, what the service reported about it, or the error that ended it.
type Chunk struct {
	Reasoning string
	Text      string
	ToolCall  *ToolCallDelta
	Response  *ResponseMeta
	Err       error
}

// Model answers a conversation's messages, streaming its reply.
type Model interface {
	Stream(ctx context.Context, messages []Message, tools []ToolDef) (<-chan Chunk, error)
}

// NativeCompactor summarizes a window on the provider itself and returns the replacement window to replay.
type NativeCompactor interface {
	CompactNative(ctx context.Context, messages []Message, tools []ToolDef, keepTokens int) ([]json.RawMessage, *TokenUsage, error)
}

// InstructionSnapshot is the instructions a step runs under and the digest of each file they came from.
type InstructionSnapshot struct {
	Text    string
	Digests map[string]string
}

// InstructionChange names the instruction files that appeared, changed or went away since a conversation last saw them.
type InstructionChange struct {
	Added   []string
	Changed []string
	Removed []string
}

// Empty reports whether the instruction set is the same.
func (c InstructionChange) Empty() bool {
	return len(c.Added) == 0 && len(c.Changed) == 0 && len(c.Removed) == 0
}

// ToolGroup names a set of searchable deferred tools, such as one MCP server's tools.
type ToolGroup struct {
	Name        string
	Description string
	Count       int
}

// ToolCatalogSnapshot lists the deferred tool groups a step sees and the digest of each deferred tool definition.
type ToolCatalogSnapshot struct {
	Groups  []ToolGroup
	Digests map[string]string
}

// ToolCatalogChange names deferred tools that appeared, changed or went away since a conversation last saw them.
type ToolCatalogChange struct {
	Added   []string
	Changed []string
	Removed []string
}

// Empty reports whether the deferred tool catalog is the same.
func (c ToolCatalogChange) Empty() bool {
	return len(c.Added) == 0 && len(c.Changed) == 0 && len(c.Removed) == 0
}

// MessageRequest names the model call a turn makes, as the conversation asked for it, so each reply keeps the answer it got.
type MessageRequest struct {
	Provider        string
	Model           string
	ReasoningEffort string
}

// SendOptions says what answers a message and how its progress reaches the view. A nil Post completes synchronously, as tests do.
type SendOptions struct {
	Post  func(func())
	Model Model
	Tools ToolExecutor
	// Request is recorded on every assistant message the turn writes.
	Request MessageRequest
	// OnStart runs after the user's message is added and before the reply starts, so the app can save the conversation first.
	OnStart func()
	// OnMessage receives a copy of a message when a part reaches a boundary worth saving. It runs on the reply's goroutine.
	OnMessage func(position int, message *Message)
	// OnStep receives a copy of each model call when it starts and when it ends, so non-chat calls such as compaction are recorded too.
	OnStep func(step *Step)
	// Instructions returns the current instructions without reading them again; the loop calls it before every step, so a change mid-turn reaches the next step.
	Instructions func() InstructionSnapshot
	// InstructionsNotice says a change in the interface's language. The loop adds it to the timeline after the first step that sees it.
	InstructionsNotice func(InstructionChange) string
	// ToolCatalog returns the current deferred-tool catalog before every step, or nil when none is tracked.
	ToolCatalog func() ToolCatalogSnapshot
	// ToolCatalogNotice says a deferred-tool change in the interface's language. The loop adds it to the timeline after the step that sees it.
	ToolCatalogNotice func(ToolCatalogChange) string
	// Notice, when set, draws the wake's quiet row as a card.
	Notice *NoticeCard
	// ContextWindow and MaxOutput size the request budget; zero leaves the model's window unknown and skips compaction.
	ContextWindow int
	MaxOutput     int
	// Price says what a model call's tokens cost, in the request's currency; nil leaves every cost at zero.
	Price func(tokens *TokenUsage) float64
	// Skills lists the available skills by id for the prompt, loaded in full by the skill tool.
	Skills string
	// Secrets lists the configured environment secret names and scopes for the prompt; values never appear.
	Secrets string
	// Attachments are pictures riding on the user message this send writes.
	Attachments []Attachment
	// FormatError says a model failure in the interface's language. A nil FormatError uses the error's own text.
	FormatError func(error) string
	// MediaBudget bounds the inline pictures each request carries; zero uses the defaults.
	MediaBudget MediaBudget
	// RetryDelay overrides the wait before a model retry; nil uses exponential backoff.
	RetryDelay func(attempt int, hint RetryHint) time.Duration
	// Plan tells the model it is in read-only plan mode.
	Plan bool
	// MCPInstructions are the configured MCP servers' instructions, when any are connected.
	MCPInstructions string
	// OnFinish runs once when the reply is over, however it ended, so the app can save it without saving every step in between.
	OnFinish func()
	// NativeCompactor, when the model supports provider-side compaction, summarizes natively instead of with a local prompt.
	NativeCompactor NativeCompactor
}
