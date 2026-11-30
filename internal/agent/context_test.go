package agent

import (
	"context"
	"strings"
	"testing"
)

// ASCII text is estimated at four characters a token, while other runes
// count one each.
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
	if compacted, possible := conv.compact(context.Background(), SendOptions{Model: model}, 100_000, 2); !compacted || !possible {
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

// An over-budget request compacts the first turn even when only two turns
// exist.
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
	if !conv.compactIfNeeded(context.Background(), opts, "system", nil, nil) {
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

// A send over the model's window compacts first, then asks the model with
// the summary in place.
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

// A request over budget caps tool results without touching the stored
// conversation.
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

// The cutoff lands before the kept user turns and never splits a tool call
// from its result.
func TestCutoffForTurns(t *testing.T) {
	messages := []*Message{
		{ID: 1, Role: RoleUser},
		{ID: 2, Role: RoleAssistant},
		{ID: 3, Role: RoleUser},
		{ID: 4, Role: RoleAssistant},
		{ID: 5, Role: RoleUser},
	}
	if got := cutoffForTurns(messages, 0, 2); got != 2 {
		t.Errorf("cutoff %d", got)
	}
	if got := cutoffForTurns(messages, 2, 2); got != 2 {
		t.Errorf("after compaction cutoff %d", got)
	}
	if got := cutoffForTurns(messages[:3], 0, 4); got != 0 {
		t.Errorf("too few turns cutoff %d", got)
	}
}
