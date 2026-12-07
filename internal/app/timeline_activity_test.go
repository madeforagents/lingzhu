package app

import (
	"testing"

	"lingzhu/internal/assistant/agent"

	"github.com/egoist/mygo/ui"
)

// A tool row says how long the call took.
func TestToolRowDuration(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{
			Type: agent.PartTool, Status: agent.PartDone, Tool: "read",
			Input: `{"path":"a.go"}`, Output: "a",
			StartedAt: 1000, CompletedAt: 4200,
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if err := tt.Click("读取 1 个文件"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(a.text.ElapsedSeconds(3)) {
		t.Errorf("no call time in %q", tt.Texts())
	}
}

// A busy conversation shows one working status at the timeline's end.
func TestWorkingIndicator(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleAssistant}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.Working()) {
		t.Fatalf("no working status in %q", tt.Texts())
	}
	conv.Messages[0].Done = true
	a.touch()
	tt.Frame()
	if tt.HasText(a.text.Working()) {
		t.Errorf("the working status stayed after the reply: %q", tt.Texts())
	}
}

// The lane follows retry, compaction and interruption phases from the turn read model.
func TestTurnStatusLabels(t *testing.T) {
	a := New()
	conv := a.current()
	reply := &agent.Message{ID: 1, Role: agent.RoleAssistant, Parts: []agent.Part{{Type: agent.PartText, Text: "partial", Status: agent.PartStreaming}}}
	conv.Messages = []*agent.Message{reply}
	reply.Meta = &agent.MessageMeta{Retry: &agent.MessageRetry{Attempt: 2}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.Retrying(2)) {
		t.Fatalf("no retry status in %q", tt.Texts())
	}
	reply.Meta.Retry = nil
	conv.Compacting = true
	a.touch()
	tt.Frame()
	if !tt.HasText(a.text.Compacting()) {
		t.Fatalf("no compaction status in %q", tt.Texts())
	}
	conv.Compacting = false
	reply.Done = true
	reply.Parts[0].Status = agent.PartDone
	reply.Meta.Error = &agent.MessageError{Kind: agent.ErrorCanceled}
	a.touch()
	tt.Frame()
	if !tt.HasText(a.text.ToolCanceled()) {
		t.Fatalf("no interrupted status in %q", tt.Texts())
	}
}

// A thought streams as a row, collapsed to its text until opened.
func TestReasoningRow(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant,
		Parts: []agent.Part{{Type: agent.PartReasoning, Text: "checking the file", Status: agent.PartStreaming}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.ReasoningDone()) {
		t.Fatalf("no thought row in %q", tt.Texts())
	}
	if tt.HasText("checking the file") {
		t.Fatalf("thought shows while closed: %q", tt.Texts())
	}
	if err := tt.Click(a.text.ReasoningDone()); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("checking the file") {
		t.Errorf("no thought after opening in %q", tt.Texts())
	}
	conv.Messages[0].Parts[0].Status = agent.PartDone
	a.touch()
	tt.Frame()
	if !tt.HasText(a.text.ReasoningDone()) {
		t.Errorf("the finished thought left the timeline in %q", tt.Texts())
	}
}
