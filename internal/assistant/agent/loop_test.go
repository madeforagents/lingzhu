package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

type loopModel struct {
	calls    int
	messages [][]Message
	tools    [][]ToolDef
}

func (m *loopModel) Stream(_ context.Context, messages []Message, tools []ToolDef) (<-chan Chunk, error) {
	m.calls++
	m.messages = append(m.messages, append([]Message(nil), messages...))
	m.tools = append(m.tools, append([]ToolDef(nil), tools...))
	ch := make(chan Chunk, 4)
	if m.calls == 1 {
		ch <- Chunk{Text: "reading"}
		ch <- Chunk{ToolCall: &ToolCallDelta{Index: 0, ID: "call_1", Name: "read"}}
		ch <- Chunk{ToolCall: &ToolCallDelta{Index: 0, Arguments: `{"path":"a.go"}`}}
	} else {
		ch <- Chunk{Text: "done"}
	}
	close(ch)
	return ch, nil
}

type loopTools struct {
	calls []ToolCall
}

func (t *loopTools) Tools() []ToolDef {
	return []ToolDef{{Name: "read", Description: "read a file"}}
}

func (t *loopTools) Execute(_ context.Context, call ToolCall) (ToolResult, error) {
	t.calls = append(t.calls, call)
	return ToolResult{Output: "file contents"}, nil
}

// A model can call a tool, see its output, and answer.
func TestToolLoop(t *testing.T) {
	conv := NewConversation(1)
	conv.Workspace = t.TempDir()
	model := &loopModel{}
	tools := &loopTools{}
	if !conv.Send("find it", SendOptions{Model: model, Tools: tools}) {
		t.Fatal("Send refused a message")
	}
	if model.calls != 2 {
		t.Fatalf("model calls %d", model.calls)
	}
	if len(tools.calls) != 1 || tools.calls[0].Name != "read" || tools.calls[0].Arguments != `{"path":"a.go"}` {
		t.Errorf("tool calls %+v", tools.calls)
	}
	if len(conv.Messages) != 3 {
		t.Fatalf("messages %+v", conv.Messages)
	}
	step := conv.Messages[1]
	if !step.Done || len(step.ToolCalls) != 1 || len(step.Parts) != 2 {
		t.Fatalf("first step %+v", step)
	}
	if step.Parts[1].Status != PartDone || step.Parts[1].Output != "file contents" || !step.Parts[1].Dispatched {
		t.Errorf("tool part %+v", step.Parts[1])
	}
	if got := conv.Messages[2].Text; got != "done" {
		t.Errorf("final text %q", got)
	}
	second := model.messages[1]
	foundSystem, foundTool := false, false
	for _, message := range second {
		if message.Role == RoleSystem && strings.Contains(message.Text, "Lingzhu") {
			foundSystem = true
		}
		if message.Role == RoleTool && message.ToolCallID == "call_1" && message.Text == "file contents" {
			foundTool = true
		}
	}
	if !foundSystem || !foundTool {
		t.Errorf("second request %+v", second)
	}
	if len(model.tools[0]) != 1 || model.tools[0][0].Name != "read" {
		t.Errorf("tools %+v", model.tools[0])
	}
}

// A reply may run more than 24 tool rounds and still finish normally.
func TestToolLoopHasNoStepLimit(t *testing.T) {
	const rounds = 25
	conv := NewConversation(1)
	model := &longToolLoopModel{rounds: rounds}
	tools := &loopTools{}
	if !conv.Send("keep going", SendOptions{Model: model, Tools: tools}) {
		t.Fatal("Send refused a message")
	}
	if model.calls != rounds+1 {
		t.Fatalf("model calls %d, want %d", model.calls, rounds+1)
	}
	if len(tools.calls) != rounds {
		t.Fatalf("tool calls %d, want %d", len(tools.calls), rounds)
	}
	last := conv.Messages[len(conv.Messages)-1]
	if !last.Done || last.Err != "" || last.Text != "done" {
		t.Fatalf("final reply %+v", last)
	}
}

type longToolLoopModel struct {
	calls  int
	rounds int
}

type retryTestError struct {
	hint RetryHint
}

func (e retryTestError) Error() string        { return "transient failure" }
func (e retryTestError) RetryHint() RetryHint { return e.hint }

type flakyModel struct {
	calls    int
	failures int
	hint     RetryHint
}

func (m *flakyModel) Stream(_ context.Context, _ []Message, _ []ToolDef) (<-chan Chunk, error) {
	m.calls++
	if m.calls <= m.failures {
		return nil, retryTestError{hint: m.hint}
	}
	ch := make(chan Chunk, 1)
	ch <- Chunk{Text: "ok"}
	close(ch)
	return ch, nil
}

type partialFailModel struct {
	calls int
}

func (m *partialFailModel) Stream(_ context.Context, _ []Message, _ []ToolDef) (<-chan Chunk, error) {
	m.calls++
	ch := make(chan Chunk, 2)
	ch <- Chunk{Text: "partial"}
	ch <- Chunk{Err: retryTestError{hint: RetryHint{Retryable: true}}}
	close(ch)
	return ch, nil
}

type mediaLimitModel struct {
	calls  int
	limits []int
	limit  int
}

func (m *mediaLimitModel) Stream(_ context.Context, messages []Message, _ []ToolDef) (<-chan Chunk, error) {
	m.calls++
	images := historyImageCount(messages)
	m.limits = append(m.limits, images)
	if images > m.limit {
		return nil, fmt.Errorf("too many images: %w", ErrMediaLimit)
	}
	ch := make(chan Chunk, 1)
	ch <- Chunk{Text: "ok"}
	close(ch)
	return ch, nil
}

// A transient failure before any content retries and shows its retry state.
func TestRunRetriesTransientFailure(t *testing.T) {
	conv := NewConversation(1)
	model := &flakyModel{failures: 2, hint: RetryHint{Retryable: true}}
	attempts := map[int]bool{}
	if !conv.Send("hi", SendOptions{
		Model:      model,
		RetryDelay: func(int, RetryHint) time.Duration { return 0 },
		OnMessage: func(_ int, m *Message) {
			if m.Meta != nil && m.Meta.Retry != nil {
				attempts[m.Meta.Retry.Attempt] = true
			}
		},
	}) {
		t.Fatal("Send refused")
	}
	if model.calls != 3 {
		t.Fatalf("model calls %d, want 3", model.calls)
	}
	if len(conv.Messages) != 2 || conv.Messages[1].Text != "ok" || conv.Messages[1].Err != "" {
		t.Fatalf("messages %+v", conv.Messages)
	}
	if !attempts[1] || !attempts[2] {
		t.Errorf("retry states %v", attempts)
	}
}

// A failure after content already streamed is not retried, so partial text is kept.
func TestRunDoesNotRetryAfterContent(t *testing.T) {
	conv := NewConversation(1)
	model := &partialFailModel{}
	if !conv.Send("hi", SendOptions{
		Model:      model,
		RetryDelay: func(int, RetryHint) time.Duration { return 0 },
	}) {
		t.Fatal("Send refused")
	}
	if model.calls != 1 {
		t.Fatalf("model calls %d, want 1", model.calls)
	}
	reply := conv.Messages[1]
	if reply.Text != "partial" || reply.Err == "" {
		t.Errorf("reply %+v", reply)
	}
}

// Timeout failures stop after the smaller timeout retry allowance.
func TestRunTimeoutRetriesCapped(t *testing.T) {
	conv := NewConversation(1)
	model := &flakyModel{failures: 99, hint: RetryHint{Retryable: true, Timeout: true}}
	if !conv.Send("hi", SendOptions{
		Model:      model,
		RetryDelay: func(int, RetryHint) time.Duration { return 0 },
	}) {
		t.Fatal("Send refused")
	}
	if model.calls != 1+maxTimeoutRetries {
		t.Fatalf("model calls %d, want %d", model.calls, 1+maxTimeoutRetries)
	}
	if conv.Messages[1].Err == "" {
		t.Error("a failed reply has no error")
	}
}

// A failing parallel tool call cancels its still-running siblings on the next failure.
func TestParallelToolFailureCancelsSibling(t *testing.T) {
	conv := NewConversation(1)
	model := &parallelToolModel{}
	tools := &cancelSiblingTools{started: make(chan struct{})}
	if !conv.Send("run both", SendOptions{Model: model, Tools: tools}) {
		t.Fatal("Send refused")
	}
	if model.calls != 2 {
		t.Fatalf("model calls %d, want 2", model.calls)
	}
	if !tools.siblingStopped {
		t.Error("the sibling tool was not canceled")
	}
	step := conv.Messages[1]
	var failed, canceled bool
	for _, part := range step.Parts {
		if part.Status != PartError {
			continue
		}
		if part.ErrorKind == ErrorCanceled {
			canceled = true
		} else if part.Error != "" {
			failed = true
		}
	}
	if !failed || !canceled {
		t.Errorf("tool parts %+v", step.Parts)
	}
	if got := conv.Messages[2].Text; got != "done" {
		t.Errorf("final reply %q", got)
	}
}

type parallelToolModel struct {
	calls int
}

func (m *parallelToolModel) Stream(_ context.Context, _ []Message, _ []ToolDef) (<-chan Chunk, error) {
	m.calls++
	ch := make(chan Chunk, 4)
	if m.calls == 1 {
		ch <- Chunk{ToolCall: &ToolCallDelta{Index: 0, ID: "c1", Name: "fail", Arguments: "{}"}}
		ch <- Chunk{ToolCall: &ToolCallDelta{Index: 1, ID: "c2", Name: "wait", Arguments: "{}"}}
	} else {
		ch <- Chunk{Text: "done"}
	}
	close(ch)
	return ch, nil
}

type cancelSiblingTools struct {
	started        chan struct{}
	startOnce      sync.Once
	mu             sync.Mutex
	siblingStopped bool
}

func (t *cancelSiblingTools) Tools() []ToolDef {
	return []ToolDef{{Name: "fail"}, {Name: "wait"}}
}

func (t *cancelSiblingTools) Execute(ctx context.Context, call ToolCall) (ToolResult, error) {
	if call.Name == "wait" {
		t.startOnce.Do(func() { close(t.started) })
		<-ctx.Done()
		t.mu.Lock()
		t.siblingStopped = true
		t.mu.Unlock()
		return ToolResult{}, ctx.Err()
	}
	<-t.started
	return ToolResult{}, fmt.Errorf("boom")
}

type contentFilterModel struct{}

func (contentFilterModel) Stream(context.Context, []Message, []ToolDef) (<-chan Chunk, error) {
	ch := make(chan Chunk, 2)
	ch <- Chunk{Text: "partial"}
	ch <- Chunk{Response: &ResponseMeta{Finish: "content-filter", RawFinish: "content_filter"}}
	close(ch)
	return ch, nil
}

// A content-filter finish ends the reply with a clear localized error instead of looking complete.
func TestContentFilterEndsWithError(t *testing.T) {
	conv := NewConversation(1)
	if !conv.Send("hi", SendOptions{
		Model: contentFilterModel{},
		FormatError: func(err error) string {
			if errors.Is(err, ErrContentFilter) {
				return "blocked"
			}
			return err.Error()
		},
	}) {
		t.Fatal("Send refused")
	}
	reply := conv.Messages[1]
	if !reply.Done || reply.Err != "blocked" {
		t.Fatalf("reply %+v", reply)
	}
	if reply.Meta == nil || reply.Meta.Error == nil || reply.Meta.Finish != "content-filter" {
		t.Errorf("meta %+v", reply.Meta)
	}
}

type outputLimitModel struct{}

func (outputLimitModel) Stream(context.Context, []Message, []ToolDef) (<-chan Chunk, error) {
	ch := make(chan Chunk, 3)
	ch <- Chunk{Text: "partial"}
	ch <- Chunk{ToolCall: &ToolCallDelta{Index: 0, ID: "call_cut", Name: "read", Arguments: `{"path":"a.go"}`}}
	ch <- Chunk{Response: &ResponseMeta{Finish: "length", RawFinish: "length"}}
	close(ch)
	return ch, nil
}

// A reply cut off at the output limit never runs its unfinished tool call.
func TestOutputLimitDoesNotRunTools(t *testing.T) {
	conv := NewConversation(1)
	tools := &loopTools{}
	if !conv.Send("read", SendOptions{
		Model: outputLimitModel{},
		Tools: tools,
		FormatError: func(err error) string {
			if errors.Is(err, ErrOutputLimit) {
				return "limit"
			}
			return err.Error()
		},
	}) {
		t.Fatal("Send refused")
	}
	if len(tools.calls) != 0 {
		t.Errorf("truncated tool calls ran: %+v", tools.calls)
	}
	reply := conv.Messages[1]
	if !reply.Done || reply.Err != "limit" {
		t.Fatalf("reply %+v", reply)
	}
	if reply.Meta == nil || reply.Meta.Finish != "length" {
		t.Errorf("meta %+v", reply.Meta)
	}
	var tool *Part
	for i := range reply.Parts {
		if reply.Parts[i].Type == PartTool {
			tool = &reply.Parts[i]
		}
	}
	if tool == nil || tool.Status != PartError || tool.ErrorKind != ErrorIncomplete || tool.Dispatched {
		t.Errorf("tool part %+v", tool)
	}
}

// A media refusal tightens the request budget, retries with fewer pictures, and leaves the stored history intact.
func TestRunMediaLimitRetriesWithFewerImages(t *testing.T) {
	conv := NewConversation(1)
	for i := range 4 {
		conv.Messages = append(conv.Messages, &Message{
			ID: uint64(i + 1), Role: RoleUser, Text: fmt.Sprintf("image %d", i), Done: true,
			Parts: []Part{{Type: PartImage, Text: "image/jpeg", Input: "shot.png", Image: "data:image/jpeg;base64," + strings.Repeat("A", 32)}},
		})
	}
	model := &mediaLimitModel{limit: 2}
	budget := MediaBudget{Images: 4, Bytes: 1 << 20}
	if !conv.Send("describe", SendOptions{Model: model, MediaBudget: budget}) {
		t.Fatal("Send refused")
	}
	if model.calls != 2 {
		t.Fatalf("model calls %d, want 2", model.calls)
	}
	if len(model.limits) != 2 || model.limits[0] != 4 || model.limits[1] != 2 {
		t.Errorf("image counts sent %v", model.limits)
	}
	if len(conv.Messages) != 6 || conv.Messages[5].Text != "ok" {
		t.Fatalf("messages %+v", conv.Messages)
	}
	if got := historyImageCount(conv.historyFor("", budget)); got != 2 {
		t.Errorf("budgeted history images %d, want 2", got)
	}
	storedImages := 0
	for _, m := range conv.Messages[:4] {
		for _, part := range m.Parts {
			if part.Type == PartImage && part.Image != "" {
				storedImages++
			}
		}
	}
	if storedImages != 4 {
		t.Errorf("stored images %d, want 4", storedImages)
	}
}

func (m *longToolLoopModel) Stream(_ context.Context, _ []Message, _ []ToolDef) (<-chan Chunk, error) {
	m.calls++
	ch := make(chan Chunk, 3)
	if m.calls <= m.rounds {
		id := fmt.Sprintf("call_%d", m.calls)
		ch <- Chunk{ToolCall: &ToolCallDelta{Index: 0, ID: id, Name: "read"}}
		ch <- Chunk{ToolCall: &ToolCallDelta{Index: 0, Arguments: `{"path":"a.go"}`}}
	} else {
		ch <- Chunk{Text: "done"}
	}
	close(ch)
	return ch, nil
}

// A tool input is visible while its arguments stream, then settles into the executed call.
func TestToolInputStreamsBeforeExecution(t *testing.T) {
	conv := NewConversation(1)
	tools := &loopTools{}
	seen := false
	done := make(chan struct{})
	if !conv.Send("read", SendOptions{
		Model: &streamingToolModel{},
		Tools: tools,
		Post: func(f func()) {
			f()
			if len(conv.Messages) < 2 {
				return
			}
			for _, part := range conv.Messages[1].Parts {
				if part.Type == PartTool && part.Status == PartStreaming && part.Input == `{"path":` {
					seen = true
				}
			}
		},
		OnFinish: func() { close(done) },
	}) {
		t.Fatal("Send refused a message")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the reply did not finish")
	}
	if !seen {
		t.Fatal("streaming tool input did not reach the view")
	}
	part := conv.Messages[1].Parts[0]
	if part.Status != PartDone || part.Input != `{"path":"a.go"}` || len(tools.calls) != 1 {
		t.Fatalf("tool part %+v, calls %+v", part, tools.calls)
	}
}

// A failed streamed tool input never becomes a tool call in later requests.
func TestFailedToolInputIsNotDispatched(t *testing.T) {
	conv := NewConversation(1)
	if !conv.Send("read", SendOptions{Model: failedToolInputModel{}, Tools: &loopTools{}}) {
		t.Fatal("Send refused a message")
	}
	reply := conv.Messages[1]
	if reply.Err == "" || len(reply.ToolCalls) != 0 {
		t.Fatalf("failed reply %+v", reply)
	}
	for _, message := range conv.history("") {
		if message.Role == RoleTool {
			t.Fatalf("ghost tool result in history: %+v", message)
		}
	}
}

type failedToolInputModel struct{}

func (failedToolInputModel) Stream(context.Context, []Message, []ToolDef) (<-chan Chunk, error) {
	ch := make(chan Chunk, 2)
	ch <- Chunk{ToolCall: &ToolCallDelta{Index: 0, ID: "ghost", Name: "read", Arguments: `{"path"`}}
	ch <- Chunk{Err: fmt.Errorf("model failed")}
	close(ch)
	return ch, nil
}

type streamingToolModel struct {
	calls int
}

func (m *streamingToolModel) Stream(context.Context, []Message, []ToolDef) (<-chan Chunk, error) {
	m.calls++
	ch := make(chan Chunk, 3)
	if m.calls > 1 {
		ch <- Chunk{Text: "done"}
		close(ch)
		return ch, nil
	}
	ch <- Chunk{ToolCall: &ToolCallDelta{Index: 0, ID: "call_1", Name: "read"}}
	ch <- Chunk{ToolCall: &ToolCallDelta{Index: 0, Arguments: `{"path":`}}
	ch <- Chunk{ToolCall: &ToolCallDelta{Index: 0, Arguments: `"a.go"}`}}
	close(ch)
	return ch, nil
}

// Parts are the record: Text and ToolCalls follow them, and a message that only has text gains a text part for it.
func TestSyncParts(t *testing.T) {
	only := &Message{Text: "hello"}
	only.SyncParts()
	if len(only.Parts) != 1 || only.Parts[0].Text != "hello" || only.Parts[0].Status != PartDone {
		t.Fatalf("parts %+v", only.Parts)
	}
	if len(only.ToolCalls) != 0 {
		t.Errorf("tool calls %+v", only.ToolCalls)
	}

	both := &Message{
		Text: "stale summary",
		Parts: []Part{
			{Type: PartTool, ToolCallID: "call_1", Tool: "read", Input: `{"path":"a.go"}`, Status: PartDone},
			{Type: PartText, Text: "new text", Status: PartDone},
		},
	}
	both.SyncParts()
	if len(both.Parts) != 2 || both.Parts[0].Type != PartTool {
		t.Errorf("parts %+v", both.Parts)
	}
	if both.Text != "new text" {
		t.Errorf("text %q", both.Text)
	}
	if len(both.ToolCalls) != 1 || both.ToolCalls[0].ID != "call_1" {
		t.Errorf("tool calls %+v", both.ToolCalls)
	}
}

// A loaded conversation comes back whole, and one that never got anything goes.
func TestNormalize(t *testing.T) {
	conv := &Conversation{Messages: []*Message{
		{ID: 1, Role: RoleUser, Text: "hi", Done: true},
		{ID: 2, Role: RoleAssistant, Done: false, Parts: []Part{
			{Type: PartText, Text: "part", Status: PartStreaming},
			{Type: PartTool, Status: PartRunning, ToolCallID: "running", Tool: "read"},
			{Type: PartTool, Status: PartStreaming, ToolCallID: "streaming", Tool: "read", Input: `{"path"`},
		}},
		{ID: 3, Role: RoleAssistant},
	}}
	conv.Normalize()
	if len(conv.Messages) != 2 {
		t.Fatalf("%d messages", len(conv.Messages))
	}
	reply := conv.Messages[1]
	if !reply.Done || reply.Parts[0].Status != PartDone {
		t.Errorf("reply %+v", reply)
	}
	if reply.Parts[1].Status != PartError || reply.Parts[1].ErrorKind != ErrorCanceled || !reply.Parts[1].Dispatched {
		t.Errorf("running tool %+v", reply.Parts[1])
	}
	if reply.Parts[2].Status != PartError || reply.Parts[2].ErrorKind != ErrorCanceled || reply.Parts[2].Dispatched {
		t.Errorf("streamed tool %+v", reply.Parts[2])
	}
	if reply.Meta == nil || reply.Meta.Error == nil || reply.Meta.Error.Kind != ErrorCanceled {
		t.Errorf("recovered outcome %+v", reply.Meta)
	}
	if len(reply.ToolCalls) != 1 || reply.ToolCalls[0].ID != "running" {
		t.Errorf("recovered tool calls %+v", reply.ToolCalls)
	}
	if conv.Messages[0].Text != "hi" || len(conv.Messages[0].Parts) != 1 {
		t.Errorf("user message %+v", conv.Messages[0])
	}
}

// A step's reasoning is kept apart from the text it sends back.
func TestReasoningPart(t *testing.T) {
	conv := NewConversation(1)
	if !conv.Send("hi", SendOptions{Model: reasoningModel{}}) {
		t.Fatal("Send refused a message")
	}
	reply := conv.Messages[1]
	if len(reply.Parts) != 2 || reply.Parts[0].Type != PartReasoning || reply.Parts[0].Text != "thinking" || reply.Parts[0].Status != PartDone {
		t.Fatalf("parts %+v", reply.Parts)
	}
	if reply.Parts[1].Type != PartText || reply.Parts[1].Text != "answer" {
		t.Errorf("text part %+v", reply.Parts[1])
	}
	if reply.Text != "answer" {
		t.Errorf("reply text %q", reply.Text)
	}
}

type reasoningModel struct{}

func (reasoningModel) Stream(context.Context, []Message, []ToolDef) (<-chan Chunk, error) {
	ch := make(chan Chunk, 2)
	ch <- Chunk{Reasoning: "thinking"}
	ch <- Chunk{Text: "answer"}
	close(ch)
	return ch, nil
}

// A reply keeps the request that answered it and what the service reported.
func TestReplyMeta(t *testing.T) {
	conv := NewConversation(1)
	var steps []*Step
	if !conv.Send("hi", SendOptions{
		Model:   metaModel{},
		Request: MessageRequest{Provider: "p", Model: "requested", ReasoningEffort: "high"},
		OnStep:  func(step *Step) { steps = append(steps, step) },
	}) {
		t.Fatal("Send refused a message")
	}
	reply := conv.Messages[1]
	if reply.Meta == nil {
		t.Fatal("no meta")
	}
	meta := reply.Meta
	if meta.Provider != "p" || meta.Model != "requested" || meta.ReasoningEffort != "high" {
		t.Errorf("request meta %+v", meta)
	}
	if meta.ResponseID != "resp_1" || meta.ResponseModel != "served" {
		t.Errorf("response meta %+v", meta)
	}
	if meta.Finish != "stop" || meta.RawFinish != "stop" {
		t.Errorf("finish %q raw %q", meta.Finish, meta.RawFinish)
	}
	if meta.Tokens == nil || meta.Tokens.Input != 10 || meta.Tokens.Output != 2 {
		t.Errorf("tokens %+v", meta.Tokens)
	}
	if meta.CreatedAt == 0 || meta.FirstTokenAt == 0 || meta.CompletedAt == 0 {
		t.Errorf("times %+v", meta)
	}
	if !reply.Done {
		t.Error("reply is not done")
	}
	if len(steps) != 2 {
		t.Fatalf("steps %+v", steps)
	}
	start, final := steps[0], steps[1]
	if start.ID == "" || start.ID != final.ID || start.Kind != StepChat || start.MessageID != reply.ID {
		t.Errorf("step identity %+v / %+v", start, final)
	}
	if start.Status != StepRunning || final.Status != StepDone {
		t.Errorf("step status %q -> %q", start.Status, final.Status)
	}
	if final.Finish != "stop" || final.RawFinish != "stop" || final.Tokens == nil ||
		final.Tokens.Input != 10 || final.Tokens.Output != 2 {
		t.Errorf("step result %+v", final)
	}
	if final.StartedAt == 0 || final.FirstTokenAt == 0 || final.CompletedAt == 0 {
		t.Errorf("step times %+v", final)
	}
	if meta.StepID != start.ID {
		t.Errorf("message step %q, call %q", meta.StepID, start.ID)
	}
	var native ReasoningNative
	if len(meta.Native) == 0 || json.Unmarshal(meta.Native, &native) != nil {
		t.Fatalf("native %q", meta.Native)
	}
	if native.Field != "reasoning_content" || native.Opaque != "opaque" || len(native.Details) == 0 {
		t.Errorf("native %+v", native)
	}
}

// Parts are handed to the app at their boundaries, and an earlier copy does not change when the reply keeps streaming.
func TestPartBoundaries(t *testing.T) {
	conv := NewConversation(1)
	var (
		started   bool
		positions []int
		copies    []*Message
	)
	if !conv.Send("hi", SendOptions{
		Model:   reasoningModel{},
		OnStart: func() { started = true },
		OnMessage: func(position int, message *Message) {
			if !started {
				t.Error("message before the conversation started")
			}
			positions = append(positions, position)
			copies = append(copies, message)
		},
	}) {
		t.Fatal("Send refused a message")
	}
	if !started {
		t.Fatal("OnStart did not run")
	}
	if len(copies) < 4 {
		t.Fatalf("copies %d", len(copies))
	}
	for _, position := range positions {
		if position != 1 {
			t.Errorf("position %d", position)
		}
	}
	if len(copies[0].Parts) != 0 {
		t.Errorf("first copy %+v", copies[0].Parts)
	}
	foundStreamingText := false
	for _, copy := range copies {
		for _, part := range copy.Parts {
			if part.Type == PartText && part.Status == PartStreaming && part.Text == "" {
				foundStreamingText = true
			}
		}
	}
	if !foundStreamingText {
		t.Errorf("no empty streaming text part in %+v", copies)
	}
	final := copies[len(copies)-1]
	if len(final.Parts) != 2 || final.Parts[1].Text != "answer" || final.Parts[1].Status != PartDone {
		t.Errorf("final copy %+v", final.Parts)
	}
	if len(copies[0].Parts) != 0 {
		t.Errorf("first copy changed: %+v", copies[0].Parts)
	}
}

type metaModel struct{}

func (metaModel) Stream(context.Context, []Message, []ToolDef) (<-chan Chunk, error) {
	ch := make(chan Chunk, 2)
	ch <- Chunk{
		Text: "hi",
		Response: &ResponseMeta{
			ID:     "resp_1",
			Model:  "served",
			Tokens: &TokenUsage{Input: 10, Output: 2},
		},
	}
	ch <- Chunk{Response: &ResponseMeta{
		Finish: "stop", RawFinish: "stop",
		Native: &ReasoningNative{
			Field:   "reasoning_content",
			Details: json.RawMessage(`[{"type":"reasoning.text","text":"think","signature":"sig"}]`),
			Opaque:  "opaque",
		},
	}}
	close(ch)
	return ch, nil
}

// A stopped reply is not continued with another model call.
func TestToolLoopStops(t *testing.T) {
	conv := NewConversation(1)
	model := &loopModel{}
	tools := &loopTools{}
	conv.Send("stop", SendOptions{Model: model, Tools: tools})
	conv.Stop()
	if conv.Streaming() {
		t.Error("reply still streams")
	}
}

// twoCallModel asks for two reads in one step, then answers.
type twoCallModel struct {
	calls int
}

func (m *twoCallModel) Stream(_ context.Context, _ []Message, _ []ToolDef) (<-chan Chunk, error) {
	m.calls++
	ch := make(chan Chunk, 8)
	if m.calls == 1 {
		ch <- Chunk{Text: "reading"}
		ch <- Chunk{ToolCall: &ToolCallDelta{Index: 0, ID: "call_1", Name: "read"}}
		ch <- Chunk{ToolCall: &ToolCallDelta{Index: 0, Arguments: `{"path":"a.go"}`}}
		ch <- Chunk{ToolCall: &ToolCallDelta{Index: 1, ID: "call_2", Name: "read"}}
		ch <- Chunk{ToolCall: &ToolCallDelta{Index: 1, Arguments: `{"path":"b.go"}`}}
	} else {
		ch <- Chunk{Text: "done"}
	}
	close(ch)
	return ch, nil
}

// parallelTools holds each call until both have started, so a sequential loop times out instead of passing.
type parallelTools struct {
	mu      sync.Mutex
	running int
	peak    int
	both    chan struct{}
}

func (t *parallelTools) Tools() []ToolDef {
	return []ToolDef{{Name: "read", Description: "read a file"}}
}

func (t *parallelTools) Execute(_ context.Context, call ToolCall) (ToolResult, error) {
	t.mu.Lock()
	t.running++
	if t.running > t.peak {
		t.peak = t.running
	}
	if t.running == 2 {
		close(t.both)
	}
	t.mu.Unlock()
	select {
	case <-t.both:
	case <-time.After(time.Second):
	}
	t.mu.Lock()
	t.running--
	t.mu.Unlock()
	return ToolResult{Output: call.ID}, nil
}

// Calls of one step run at once, and each records how long it took.
func TestToolCallsRunInParallel(t *testing.T) {
	conv := NewConversation(1)
	tools := &parallelTools{both: make(chan struct{})}
	if !conv.Send("read both", SendOptions{Model: &twoCallModel{}, Tools: tools}) {
		t.Fatal("Send refused a message")
	}
	if tools.peak != 2 {
		t.Errorf("peak concurrency %d, want 2", tools.peak)
	}
	reply := conv.Messages[1]
	if len(reply.Parts) != 3 {
		t.Fatalf("parts %+v", reply.Parts)
	}
	for i, part := range reply.Parts[1:] {
		if part.Type != PartTool {
			t.Fatalf("part %d is %q", i+1, part.Type)
		}
		if part.Status != PartDone || part.Output != part.ToolCallID {
			t.Errorf("part %d %+v", i+1, part)
		}
		if part.StartedAt == 0 || part.CompletedAt < part.StartedAt {
			t.Errorf("part %d has no time: %+v", i+1, part)
		}
	}
}

// blockTools holds every call until the reply is stopped.
type blockTools struct {
	started chan struct{}
}

func (t *blockTools) Tools() []ToolDef {
	return []ToolDef{{Name: "read", Description: "read a file"}}
}

func (t *blockTools) Execute(ctx context.Context, _ ToolCall) (ToolResult, error) {
	t.started <- struct{}{}
	<-ctx.Done()
	return ToolResult{}, ctx.Err()
}

// progressTools reports output before it settles, for the view to show.
type progressTools struct{}

func (t *progressTools) Tools() []ToolDef {
	return []ToolDef{{Name: "read", Description: "read a file"}}
}

func (t *progressTools) Execute(ctx context.Context, _ ToolCall) (ToolResult, error) {
	ReportToolProgress(ctx, ToolProgress{Output: "first", Diff: "--- a/one.go\n+++ b/one.go\n+one"})
	time.Sleep(150 * time.Millisecond)
	ReportToolProgress(ctx, ToolProgress{Output: "first and second"})
	time.Sleep(150 * time.Millisecond)
	return ToolResult{Output: "first and second and third"}, nil
}

// Progress from a running call reaches the view before the call settles.
func TestToolProgressReachesTheView(t *testing.T) {
	conv := NewConversation(1)
	var mu sync.Mutex
	var seen, diffs []string
	done := make(chan struct{})
	if !conv.Send("go", SendOptions{
		Model: &loopModel{},
		Tools: &progressTools{},
		Post: func(f func()) {
			f()
			mu.Lock()
			if len(conv.Messages) > 1 && len(conv.Messages[1].Parts) > 1 {
				seen = append(seen, conv.Messages[1].Parts[1].Output)
				diffs = append(diffs, conv.Messages[1].Parts[1].Diff)
			}
			mu.Unlock()
		},
		OnFinish: func() { close(done) },
	}) {
		t.Fatal("Send refused a message")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the reply did not finish")
	}
	mu.Lock()
	defer mu.Unlock()
	output := false
	for _, value := range seen {
		if value == "first and second" {
			output = true
		}
	}
	if !output {
		t.Errorf("progress did not reach the view: %q", seen)
	}
	diff := false
	for _, value := range diffs {
		if strings.Contains(value, "+one") {
			diff = true
		}
	}
	if !diff {
		t.Errorf("a running diff did not reach the view: %q", diffs)
	}
}

// Stopping a reply settles every call still running, so none looks busy.
func TestToolCallsStopTogether(t *testing.T) {
	conv := NewConversation(1)
	tools := &blockTools{started: make(chan struct{}, 2)}
	done := make(chan struct{})
	go conv.Send("read both", SendOptions{
		Model:    &twoCallModel{},
		Tools:    tools,
		Post:     func(f func()) { go f() },
		OnFinish: func() { close(done) },
	})
	for range 2 {
		select {
		case <-tools.started:
		case <-time.After(2 * time.Second):
			t.Fatal("a call did not start")
		}
	}
	conv.Stop()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the reply did not stop")
	}
	reply := conv.Messages[len(conv.Messages)-1]
	if !reply.Done {
		t.Error("reply is still open")
	}
	for i, part := range reply.Parts {
		if part.Type != PartTool {
			continue
		}
		if part.Status != PartError || part.ErrorKind != ErrorCanceled || part.CompletedAt == 0 {
			t.Errorf("part %d still busy: %+v", i, part)
		}
	}
}

// overflowModel refuses the first request with the context overflow sentinel, then answers and summarizes.
type overflowModel struct {
	mainCalls int
	summaries int
}

func (m *overflowModel) Stream(_ context.Context, messages []Message, tools []ToolDef) (<-chan Chunk, error) {
	ch := make(chan Chunk, 1)
	if len(tools) == 0 {
		m.summaries++
		ch <- Chunk{Text: "the request was summarized."}
		close(ch)
		return ch, nil
	}
	m.mainCalls++
	if m.mainCalls == 1 {
		return nil, fmt.Errorf("request too long: %w", ErrContextOverflow)
	}
	ch <- Chunk{Text: "done"}
	close(ch)
	return ch, nil
}

// A provider refusal for context size compacts, then retries the same reply.
func TestSendRetriesAfterContextOverflow(t *testing.T) {
	conv := NewConversation(1)
	long := strings.Repeat("x", 2_000)
	conv.Messages = []*Message{
		{ID: 1, Role: RoleUser, Text: long, Done: true},
		{ID: 2, Role: RoleAssistant, Text: long, Done: true},
		{ID: 3, Role: RoleUser, Text: long, Done: true},
		{ID: 4, Role: RoleAssistant, Text: long, Done: true},
	}
	model := &overflowModel{}
	var retries []int
	if !conv.Send("next", SendOptions{
		Model: model,
		Tools: &loopTools{},
		OnMessage: func(_ int, message *Message) {
			if message.Meta != nil && message.Meta.Retry != nil {
				retries = append(retries, message.Meta.Retry.Attempt)
			}
		},
	}) {
		t.Fatal("send refused")
	}
	if conv.Summary == "" || model.summaries == 0 {
		t.Errorf("summary %q calls %d", conv.Summary, model.summaries)
	}
	if model.mainCalls != 2 {
		t.Fatalf("main calls %d", model.mainCalls)
	}
	if len(retries) == 0 || retries[0] != 1 {
		t.Errorf("retry attempts %v", retries)
	}
	last := conv.Messages[len(conv.Messages)-1]
	if last.Text != "done" || !last.Done || last.Err != "" {
		t.Errorf("reply %+v", last)
	}
}

// A refusal after content arrived is reported rather than retried.
func TestContextOverflowAfterContentIsNotRetried(t *testing.T) {
	conv := NewConversation(1)
	model := &lateOverflowModel{}
	if !conv.Send("hi", SendOptions{Model: model, ContextWindow: 100_000, MaxOutput: 1_000}) {
		t.Fatal("send refused")
	}
	if model.calls != 1 {
		t.Fatalf("calls %d", model.calls)
	}
	last := conv.Messages[len(conv.Messages)-1]
	if last.Err == "" || last.Text != "partial" {
		t.Errorf("reply %+v", last)
	}
}

type lateOverflowModel struct {
	calls int
}

func (m *lateOverflowModel) Stream(context.Context, []Message, []ToolDef) (<-chan Chunk, error) {
	m.calls++
	ch := make(chan Chunk, 2)
	ch <- Chunk{Text: "partial"}
	ch <- Chunk{Err: fmt.Errorf("too long: %w", ErrContextOverflow)}
	close(ch)
	return ch, nil
}

// A refusal with nothing old enough to summarize stops instead of retrying forever.
func TestContextOverflowWithoutHistoryStops(t *testing.T) {
	conv := NewConversation(1)
	model := &alwaysOverflowModel{}
	if !conv.Send("hi", SendOptions{Model: model, ContextWindow: 100_000, MaxOutput: 1_000}) {
		t.Fatal("send refused")
	}
	if model.calls != 1 {
		t.Fatalf("calls %d", model.calls)
	}
	last := conv.Messages[len(conv.Messages)-1]
	if last.Err == "" {
		t.Error("reply carries no error")
	}
}

type alwaysOverflowModel struct {
	calls int
}

func (m *alwaysOverflowModel) Stream(context.Context, []Message, []ToolDef) (<-chan Chunk, error) {
	m.calls++
	return nil, fmt.Errorf("too long: %w", ErrContextOverflow)
}

// A background notice wakes the conversation without adding a user message.
func TestWakeRepliesToNotice(t *testing.T) {
	conv := NewConversation(1)
	model := &noticeModel{}
	if !conv.Wake("background command finished", SendOptions{Model: model}) {
		t.Fatal("wake refused")
	}
	if model.calls != 1 {
		t.Fatalf("calls %d", model.calls)
	}
	if len(conv.Messages) != 2 || conv.Messages[0].Role != RoleNotice || conv.Messages[1].Text != "reply" {
		t.Fatalf("messages %+v", conv.Messages)
	}
	found := false
	for _, message := range model.requests[0] {
		if message.Role == RoleSystem && strings.Contains(message.Text, "background command finished") {
			found = true
		}
	}
	if !found {
		t.Errorf("request misses the notice: %+v", model.requests[0])
	}
}

type noticeModel struct {
	calls    int
	requests [][]Message
}

func (m *noticeModel) Stream(_ context.Context, messages []Message, _ []ToolDef) (<-chan Chunk, error) {
	m.calls++
	m.requests = append(m.requests, append([]Message(nil), messages...))
	ch := make(chan Chunk, 1)
	ch <- Chunk{Text: "reply"}
	close(ch)
	return ch, nil
}
