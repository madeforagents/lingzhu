package agent

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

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
