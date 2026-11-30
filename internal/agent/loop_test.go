package agent

import (
	"context"
	"strings"
	"testing"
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
	if step.Parts[1].Status != PartDone || step.Parts[1].Output != "file contents" {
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

// Parts are the record: Text and ToolCalls follow them, and a message that
// only has text gains a text part for it.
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

// A row from before parts existed keeps the text it stored beside them.
func TestSyncPartsKeepsOldText(t *testing.T) {
	old := &Message{
		Text:  "older text",
		Parts: []Part{{Type: PartTool, ToolCallID: "call_1", Tool: "read", Status: PartDone}},
	}
	old.SyncParts()
	if len(old.Parts) != 2 || old.Parts[0].Type != PartText || old.Parts[0].Text != "older text" {
		t.Fatalf("parts %+v", old.Parts)
	}
	if old.Text != "older text" {
		t.Errorf("text %q", old.Text)
	}
}

// A loaded conversation comes back whole, and one that never got anything
// goes.
func TestNormalize(t *testing.T) {
	conv := &Conversation{Messages: []*Message{
		{ID: 1, Role: RoleUser, Text: "hi", Done: true},
		{ID: 2, Role: RoleAssistant, Done: false, Parts: []Part{
			{Type: PartText, Text: "part", Status: PartStreaming},
			{Type: PartTool, Status: PartRunning, Tool: "read"},
		}},
		{ID: 3, Role: RoleAssistant},
	}}
	conv.Normalize()
	if len(conv.Messages) != 2 {
		t.Fatalf("%d messages", len(conv.Messages))
	}
	reply := conv.Messages[1]
	if !reply.Done || reply.Parts[0].Status != PartDone || reply.Parts[1].Status != PartDone {
		t.Errorf("reply %+v", reply)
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
