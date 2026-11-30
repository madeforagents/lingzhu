package app

import (
	"testing"

	"lingzhu/internal/agent"

	"github.com/egoist/mygo/ui"
)

// The row projection is reused while the messages' shape holds, and rebuilt
// when a message appears, gains a part or gains text.
func TestRowsCache(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "hi", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	first := a.view.rows[conv.ID]
	if first == nil {
		t.Fatal("no projection kept")
	}
	tt.Frame()
	if a.view.rows[conv.ID] != first {
		t.Error("the projection was rebuilt without a change")
	}

	// A new message changes the shape.
	conv.Messages = append(conv.Messages, &agent.Message{ID: 3, Role: agent.RoleAssistant, Text: "done", Done: true})
	tt.Frame()
	if a.view.rows[conv.ID] == first {
		t.Error("the projection was reused after a message appeared")
	}

	// A new part changes it too.
	before := a.view.rows[conv.ID]
	conv.Messages[1].Parts = append(conv.Messages[1].Parts, agent.Part{
		Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b",
	})
	tt.Frame()
	if a.view.rows[conv.ID] == before {
		t.Error("the projection was reused after a part appeared")
	}
	if !tt.HasText("读取 2 个文件") {
		t.Errorf("the two calls did not group: %q", tt.Texts())
	}
}

// A text part that gains text between two calls breaks their run, so the
// projection is rebuilt then too.
func TestRowsCachePartGainsText(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
		}},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b"},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("读取 2 个文件") {
		t.Fatalf("no group in %q", tt.Texts())
	}
	before := a.view.rows[conv.ID]

	// The first message gains a text part after its call, which breaks the
	// run between the two calls.
	conv.Messages[0].Parts = append(conv.Messages[0].Parts, agent.Part{Type: agent.PartText, Text: "answer", Status: agent.PartDone})
	tt.Frame()
	if a.view.rows[conv.ID] == before {
		t.Error("the projection was reused after a text part gained text")
	}
	if tt.HasText("读取 2 个文件") {
		t.Errorf("the calls still group across a reply: %q", tt.Texts())
	}
}

// Closing a conversation drops its projection.
func TestRowsCacheDropped(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleUser, Text: "hi", Done: true}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if a.view.rows[conv.ID] == nil {
		t.Fatal("no projection kept")
	}
	a.closeChat(conv.ID)
	if a.view.rows[conv.ID] != nil {
		t.Error("the projection outlived its conversation")
	}
}
