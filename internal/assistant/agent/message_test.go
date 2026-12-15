package agent

import (
	"context"
	"encoding/json"
	"testing"
)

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
