package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// ASCII text is estimated at four characters a token, while other runes count one each.
func TestEstimateTokens(t *testing.T) {
	if got := estimateTokens("abcdefgh"); got != 2 {
		t.Errorf("ascii tokens %d", got)
	}
	if got := estimateTokens("灵珠"); got != 2 {
		t.Errorf("chinese tokens %d", got)
	}
	if got := estimateTokens("a灵b珠"); got != 3 {
		t.Errorf("mixed tokens %d", got)
	}
}

// compactModel records the requests it was asked to summarize.
type compactModel struct {
	requests [][]Message
	summary  string
}

func (m *compactModel) Stream(_ context.Context, messages []Message, _ []ToolDef) (<-chan Chunk, error) {
	m.requests = append(m.requests, append([]Message(nil), messages...))
	ch := make(chan Chunk, 1)
	ch <- Chunk{Text: m.summary}
	close(ch)
	return ch, nil
}

// A summary covers the old turns, and history carries it instead of them.
func TestCompact(t *testing.T) {
	conv := NewConversation(1)
	for i := 1; i <= 3; i++ {
		conv.Messages = append(conv.Messages,
			&Message{ID: uint64(i*2 - 1), Role: RoleUser, Text: "question " + string(rune('0'+i)), Done: true},
			&Message{ID: uint64(i * 2), Role: RoleAssistant, Text: "answer " + string(rune('0'+i)), Done: true},
		)
	}
	model := &compactModel{summary: "The first question was answered."}
	if compacted, possible := conv.compact(context.Background(), SendOptions{Model: model}, 100_000, 30, nil); !compacted || !possible {
		t.Fatalf("compacted %v possible %v", compacted, possible)
	}
	if conv.Summary != model.summary || conv.SummaryCutoff != 2 {
		t.Errorf("summary %q cutoff %d", conv.Summary, conv.SummaryCutoff)
	}
	if len(model.requests) != 1 || !strings.Contains(model.requests[0][1].Text, "question 1") {
		t.Errorf("summary request %+v", model.requests)
	}
	history := conv.history("system")
	joined := ""
	for _, message := range history {
		joined += message.Text + "\n"
	}
	if !strings.Contains(joined, model.summary) {
		t.Errorf("history misses the summary: %q", joined)
	}
	if strings.Contains(joined, "question 1") || strings.Contains(joined, "answer 1") {
		t.Errorf("history keeps summarized turns: %q", joined)
	}
	if !strings.Contains(joined, "question 2") || !strings.Contains(joined, "question 3") {
		t.Errorf("history loses recent turns: %q", joined)
	}
}

// An over-budget request compacts the first turn even when only two turns exist.
func TestCompactIfNeeded(t *testing.T) {
	conv := NewConversation(1)
	long := strings.Repeat("x", 2000)
	conv.Messages = []*Message{
		{ID: 1, Role: RoleUser, Text: long, Done: true},
		{ID: 2, Role: RoleAssistant, Text: long, Done: true},
		{ID: 3, Role: RoleUser, Text: long, Done: true},
		{ID: 4, Role: RoleAssistant, Text: long, Done: true},
	}
	model := &compactModel{summary: "A long first exchange."}
	var steps []*Step
	opts := SendOptions{
		Model: model, ContextWindow: 2000, MaxOutput: 200,
		Request: MessageRequest{Provider: "p", Model: "m"},
		OnStep:  func(step *Step) { steps = append(steps, step) },
	}
	if !conv.compactIfNeeded(context.Background(), opts, "system", nil, 0, nil) {
		t.Fatal("did not compact")
	}
	if conv.Summary == "" || conv.SummaryCutoff != 2 {
		t.Errorf("summary %q cutoff %d", conv.Summary, conv.SummaryCutoff)
	}
	if conv.Compacting {
		t.Error("still compacting")
	}
	if len(steps) != 2 {
		t.Fatalf("steps %+v", steps)
	}
	start, final := steps[0], steps[1]
	if start.Kind != StepCompaction || start.MessageID != 0 || start.Status != StepRunning {
		t.Errorf("start step %+v", start)
	}
	if final.ID != start.ID || final.Status != StepDone || final.FirstTokenAt == 0 || final.CompletedAt == 0 {
		t.Errorf("final step %+v", final)
	}
}

// A send over the model's window compacts first, then asks the model with the summary in place.
func TestSendCompactsBeforeRequest(t *testing.T) {
	conv := NewConversation(1)
	long := strings.Repeat("x", 2000)
	conv.Messages = []*Message{
		{ID: 1, Role: RoleUser, Text: long, Done: true},
		{ID: 2, Role: RoleAssistant, Text: long, Done: true},
	}
	model := &sendCompactionModel{summary: "first exchange"}
	tools := &loopTools{}
	if !conv.Send("next", SendOptions{
		Model:         model,
		Tools:         tools,
		ContextWindow: 2000,
		MaxOutput:     200,
	}) {
		t.Fatal("send refused")
	}
	if conv.Summary != model.summary {
		t.Errorf("summary %q", conv.Summary)
	}
	if model.calls != 2 {
		t.Fatalf("model calls %d", model.calls)
	}
	last := model.requests[1]
	if len(last) == 0 || !strings.Contains(last[0].Text, model.summary) {
		t.Errorf("request misses the summary: %+v", last)
	}
}

// Automatic compaction publishes its running state so the timeline can show the divider while it summarizes.
func TestCompactIfNeededPublishesRunningView(t *testing.T) {
	conv := NewConversation(1)
	long := strings.Repeat("x", 2000)
	conv.Messages = []*Message{
		{ID: 1, Role: RoleUser, Text: long, Done: true},
		{ID: 2, Role: RoleAssistant, Text: long, Done: true},
	}
	model := &blockingCompactModel{started: make(chan struct{}), release: make(chan struct{})}
	finished := make(chan struct{})
	if !conv.Send("next", SendOptions{
		Model:         model,
		Tools:         &loopTools{},
		ContextWindow: 2000,
		MaxOutput:     200,
		Post:          func(f func()) { f() },
		OnFinish:      func() { close(finished) },
	}) {
		t.Fatal("send refused")
	}
	select {
	case <-model.started:
	case <-time.After(2 * time.Second):
		t.Fatal("compaction did not start")
	}
	if view := conv.View(); !view.Compacting {
		t.Error("published view does not show the running compaction")
	}
	close(model.release)
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("send did not finish")
	}
	if conv.Summary != "summary" {
		t.Errorf("summary %q", conv.Summary)
	}
}

type blockingCompactModel struct {
	started chan struct{}
	release chan struct{}
}

func (m *blockingCompactModel) Stream(ctx context.Context, _ []Message, tools []ToolDef) (<-chan Chunk, error) {
	ch := make(chan Chunk, 1)
	if len(tools) == 0 {
		close(m.started)
		select {
		case <-m.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		ch <- Chunk{Text: "summary"}
	} else {
		ch <- Chunk{Text: "done"}
	}
	close(ch)
	return ch, nil
}

type sendCompactionModel struct {
	calls    int
	requests [][]Message
	summary  string
}

func (m *sendCompactionModel) Stream(_ context.Context, messages []Message, tools []ToolDef) (<-chan Chunk, error) {
	m.calls++
	m.requests = append(m.requests, append([]Message(nil), messages...))
	ch := make(chan Chunk, 1)
	if len(tools) == 0 {
		ch <- Chunk{Text: m.summary}
	} else {
		ch <- Chunk{Text: "done"}
	}
	close(ch)
	return ch, nil
}

// A request over budget caps tool results without touching the stored conversation.
func TestFitMessagesCapsToolOutput(t *testing.T) {
	messages := []Message{{Role: RoleTool, Text: strings.Repeat("x", 40_000)}}
	got := fitMessages(messages, nil, 1_000)
	if len(got[0].Text) >= len(messages[0].Text) || !strings.Contains(got[0].Text, "shortened to fit") {
		t.Errorf("fitted text is %d bytes", len(got[0].Text))
	}
	if len(messages[0].Text) != 40_000 {
		t.Errorf("stored text changed to %d bytes", len(messages[0].Text))
	}
}

// The cutoff keeps the newest tail within a token budget and never starts it at a tool result.
func TestCutoffForBudget(t *testing.T) {
	long := strings.Repeat("x", 400)
	messages := []*Message{
		{ID: 1, Role: RoleUser, Text: "u1 " + long},
		{ID: 2, Role: RoleAssistant, Text: "a1 " + long},
		{ID: 3, Role: RoleUser, Text: "u2 " + long},
		{ID: 4, Role: RoleAssistant, Text: "a2 " + long},
		{ID: 5, Role: RoleUser, Text: "u3 " + long},
		{ID: 6, Role: RoleAssistant, Text: "a3 " + long},
	}
	if got := cutoffForBudget(messages, 0, 300); got != 4 {
		t.Errorf("tight cutoff %d", got)
	}
	if got := cutoffForBudget(messages, 0, 500); got != 2 {
		t.Errorf("roomy cutoff %d", got)
	}
	if got := cutoffForBudget(messages, 4, 300); got != 4 {
		t.Errorf("after compaction cutoff %d", got)
	}
}

// A tail chosen by budget still keeps an assistant call and its tool results together.
func TestCutoffForBudgetKeepsToolResults(t *testing.T) {
	messages := []*Message{
		{ID: 1, Role: RoleUser, Text: "u"},
		{ID: 2, Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "c", Name: "read", Arguments: "{}"}}},
		{ID: 3, Role: RoleTool, ToolCallID: "c", Text: strings.Repeat("x", 400)},
		{ID: 4, Role: RoleAssistant, Text: "a"},
		{ID: 5, Role: RoleUser, Text: "next"},
	}
	cutoff := cutoffForBudget(messages, 0, 50)
	if cutoff != 4 {
		t.Fatalf("cutoff %d", cutoff)
	}
	if messages[4].Role == RoleTool {
		t.Error("tail starts at a tool result")
	}
}

// A measured prompt replaces the character estimate for the history before it.
func TestRequestTokensUsesMeasuredUsage(t *testing.T) {
	conv := NewConversation(1)
	conv.Messages = []*Message{
		{ID: 1, Role: RoleUser, Text: strings.Repeat("x", 40_000), Done: true},
		{ID: 2, Role: RoleAssistant, Text: "ok", Done: true, Meta: &MessageMeta{
			Provider: "p", Model: "m", Tokens: &TokenUsage{Input: 900, Output: 10},
		}},
		{ID: 3, Role: RoleUser, Text: "next", Done: true},
	}
	opts := SendOptions{Request: MessageRequest{Provider: "p", Model: "m"}}
	if got := conv.requestTokens(conv.history("system"), nil, opts); got > 1_200 {
		t.Errorf("measured request %d", got)
	}
	other := SendOptions{Request: MessageRequest{Provider: "q", Model: "m"}}
	if got := conv.requestTokens(conv.history("system"), nil, other); got < 10_000 {
		t.Errorf("foreign measurement %d", got)
	}
}

// The prompt size counts cache reads separately only when the input already includes them.
func TestPromptTokens(t *testing.T) {
	if got := promptTokens(&TokenUsage{Input: 1_200, CacheRead: 800}); got != 1_200 {
		t.Errorf("inclusive input %d", got)
	}
	if got := promptTokens(&TokenUsage{Input: 200, CacheRead: 800, CacheWrite: 50}); got != 1_050 {
		t.Errorf("exclusive input %d", got)
	}
}

// A forced target compacts even when the model's window is unknown.
func TestCompactIfNeededUsesTargetWithoutWindow(t *testing.T) {
	conv := NewConversation(1)
	long := strings.Repeat("x", 2_000)
	conv.Messages = []*Message{
		{ID: 1, Role: RoleUser, Text: long, Done: true},
		{ID: 2, Role: RoleAssistant, Text: long, Done: true},
		{ID: 3, Role: RoleUser, Text: long, Done: true},
		{ID: 4, Role: RoleAssistant, Text: long, Done: true},
	}
	model := &compactModel{summary: "a forced summary."}
	if !conv.compactIfNeeded(context.Background(), SendOptions{Model: model}, "system", nil, 1_000, nil) {
		t.Fatal("did not compact to the forced target")
	}
	if conv.Summary == "" {
		t.Error("no summary")
	}
}

// fakeNativeCompactor records its window and answers with a canned provider window.
type fakeNativeCompactor struct {
	err   error
	calls int
	seen  []Message
}

func (f *fakeNativeCompactor) CompactNative(_ context.Context, messages []Message, _ []ToolDef, _ int) ([]json.RawMessage, *TokenUsage, error) {
	f.calls++
	f.seen = messages
	if f.err != nil {
		return nil, nil, f.err
	}
	return []json.RawMessage{
		json.RawMessage(`{"type":"message","role":"user","content":[{"type":"input_text","text":"question 3"}]}`),
		json.RawMessage(`{"type":"compaction","id":"cmp_1","encrypted_content":"sekrit"}`),
	}, &TokenUsage{Input: 10, Output: 2}, nil
}

// compactedConversation is the three-exchange conversation the compaction tests share.
func compactedConversation() *Conversation {
	conv := NewConversation(1)
	for i := 1; i <= 3; i++ {
		conv.Messages = append(conv.Messages,
			&Message{ID: uint64(i*2 - 1), Role: RoleUser, Text: "question " + string(rune('0'+i)), Done: true},
			&Message{ID: uint64(i * 2), Role: RoleAssistant, Text: "answer " + string(rune('0'+i)), Done: true},
		)
	}
	return conv
}

// A manual compact summarizes on demand even with no budget pressure, and refuses while busy.
func TestCompactNow(t *testing.T) {
	conv := compactedConversation()
	model := &compactModel{summary: "The first question was answered."}
	if !conv.CompactNow(context.Background(), SendOptions{Model: model}) {
		t.Fatal("manual compact did not run")
	}
	if conv.Summary != model.summary || conv.SummaryCutoff != 2 {
		t.Errorf("summary %q cutoff %d", conv.Summary, conv.SummaryCutoff)
	}
	if conv.Compacting {
		t.Error("still compacting after manual compact")
	}
	busy := compactedConversation()
	busy.Compacting = true
	if busy.CompactNow(context.Background(), SendOptions{Model: model}) {
		t.Error("manual compact ran while busy")
	}
}

// A native compaction keeps the provider window and replays it in place of the folded turns.
func TestCompactNative(t *testing.T) {
	conv := compactedConversation()
	conv.ModelProvider = "openai"
	conv.ModelID = "gpt-5-mini"
	model := &compactModel{summary: "must not be used"}
	native := &fakeNativeCompactor{}
	opts := SendOptions{
		Model:           model,
		NativeCompactor: native,
		Request:         MessageRequest{Provider: "openai", Model: "gpt-5-mini"},
	}
	if !conv.CompactNow(context.Background(), opts) {
		t.Fatal("native compact did not run")
	}
	if len(model.requests) != 0 {
		t.Errorf("local summarizer ran %d times", len(model.requests))
	}
	if conv.Summary != "" || len(conv.NativeWindow) != 2 || conv.NativeModel != "gpt-5-mini" {
		t.Errorf("summary %q window %d model %q", conv.Summary, len(conv.NativeWindow), conv.NativeModel)
	}
	if native.calls != 1 || len(native.seen) == 0 || native.seen[0].Text != "question 1" {
		t.Errorf("native saw %+v", native.seen)
	}
	var carrier *Message
	joined := ""
	for i, message := range conv.history("system") {
		if len(message.NativeItems) > 0 {
			carrier = &conv.history("system")[i]
		}
		joined += message.Text + "\n"
	}
	if carrier == nil || len(carrier.NativeItems) != 2 {
		t.Fatal("history carries no native window")
	}
	if strings.Contains(joined, "question 1") || !strings.Contains(joined, "question 3") {
		t.Errorf("history %q", joined)
	}
}

// A native window made by another model is ignored, and the full history returns.
func TestNativeWindowIgnoredOnOtherModel(t *testing.T) {
	conv := compactedConversation()
	conv.ModelProvider = "openai"
	conv.ModelID = "gpt-5-mini"
	conv.NativeWindow = []json.RawMessage{json.RawMessage(`{"type":"compaction","id":"cmp_1","encrypted_content":"sekrit"}`)}
	conv.NativeProvider = "openai"
	conv.NativeModel = "gpt-5-mini"
	conv.SummaryCutoff = 2
	conv.ModelID = "gpt-5"
	joined := ""
	for _, message := range conv.history("system") {
		if len(message.NativeItems) > 0 {
			t.Fatalf("foreign window replayed: %+v", message.NativeItems)
		}
		joined += message.Text + "\n"
	}
	if !strings.Contains(joined, "question 1") {
		t.Errorf("history lost the folded turns: %q", joined)
	}
}

// A provider that cannot compact natively falls back to a local summary in the same call.
func TestCompactNativeFallsBack(t *testing.T) {
	conv := compactedConversation()
	conv.ModelProvider = "openai"
	conv.ModelID = "gpt-5-mini"
	model := &compactModel{summary: "local summary"}
	opts := SendOptions{
		Model:           model,
		NativeCompactor: &fakeNativeCompactor{err: errors.New("unsupported")},
		Request:         MessageRequest{Provider: "openai", Model: "gpt-5-mini"},
	}
	if !conv.CompactNow(context.Background(), opts) {
		t.Fatal("fallback compact did not run")
	}
	if conv.Summary != "local summary" || len(conv.NativeWindow) != 0 {
		t.Errorf("summary %q window %d", conv.Summary, len(conv.NativeWindow))
	}
}

// A single long exchange still compacts, keeping the assistant reply and replacing the request.
func TestCompactSingleTurn(t *testing.T) {
	conv := NewConversation(1)
	long := strings.Repeat("x", 4_000)
	conv.Messages = []*Message{
		{ID: 1, Role: RoleUser, Text: "request: " + long, Done: true},
		{ID: 2, Role: RoleAssistant, Text: "answer: " + long, Done: true},
	}
	model := &compactModel{summary: "the user asked for a long answer."}
	opts := SendOptions{Model: model, ContextWindow: 2_000, MaxOutput: 200}
	if !conv.compactIfNeeded(context.Background(), opts, "system", nil, 0, nil) {
		t.Fatal("did not compact a single turn")
	}
	if conv.Summary == "" || conv.SummaryCutoff != 1 {
		t.Errorf("summary %q cutoff %d", conv.Summary, conv.SummaryCutoff)
	}
	joined := ""
	for _, message := range conv.history("system") {
		joined += message.Text + "\n"
	}
	if !strings.Contains(joined, model.summary) || !strings.Contains(joined, summaryContinuation) {
		t.Errorf("history misses the summary: %q", joined)
	}
	if strings.Contains(joined, "request:") || !strings.Contains(joined, "answer:") {
		t.Errorf("history keeps the summarized request: %q", joined)
	}
}
