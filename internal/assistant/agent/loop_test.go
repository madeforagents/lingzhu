package agent

import (
	"context"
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

// A steer queued while a tool runs waits for the next model step instead of stopping the tool.
func TestSteerWaitsForRunningTool(t *testing.T) {
	conv := NewConversation(1)
	model := &loopModel{}
	tools := &steeringTools{conv: conv}
	if !conv.Send("find it", SendOptions{Model: model, Tools: tools}) {
		t.Fatal("Send refused a message")
	}
	if !tools.active {
		t.Fatal("tool did not run while the conversation marked it active")
	}
	if model.calls != 2 {
		t.Fatalf("model calls %d, want 2", model.calls)
	}
	if len(conv.Messages) != 4 || conv.Messages[2].Role != RoleUser || conv.Messages[2].Text != "change plan" {
		t.Fatalf("messages %+v", conv.Messages)
	}
	found := false
	for _, message := range model.messages[1] {
		if message.Role == RoleUser && message.Text == "change plan" {
			found = true
		}
	}
	if !found {
		t.Errorf("second request lacks the steer: %+v", model.messages[1])
	}
	if conv.RunningTool() {
		t.Error("conversation still marked a tool active")
	}
}

type steeringTools struct {
	conv   *Conversation
	active bool
}

func (t *steeringTools) Tools() []ToolDef {
	return []ToolDef{{Name: "read", Description: "read a file"}}
}

func (t *steeringTools) Execute(_ context.Context, _ ToolCall) (ToolResult, error) {
	t.active = t.conv.RunningTool()
	t.conv.QueueSteer("change plan")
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
