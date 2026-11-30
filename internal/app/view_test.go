package app

import (
	"testing"

	"lingzhu/internal/agent"

	"github.com/egoist/mygo/ui"
)

// Closing a temporary conversation drops the rows the view kept for it.
func TestViewForgetsClosedChat(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
		{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
	}}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if len(a.view.openParts) == 0 || len(a.view.lists) == 0 {
		t.Fatalf("nothing kept: parts %d, lists %d", len(a.view.openParts), len(a.view.lists))
	}
	a.closeChat(conv.ID)
	if len(a.view.openParts) != 0 || len(a.view.lists) != 0 {
		t.Errorf("rows after closing: parts %d, lists %d", len(a.view.openParts), len(a.view.lists))
	}
}
