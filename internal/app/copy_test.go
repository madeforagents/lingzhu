package app

import (
	"testing"

	"lingzhu/internal/agent"
	"lingzhu/internal/present"

	"github.com/egoist/mygo/ui"
)

// Copying a reply puts it on the clipboard and shows a check on that control.
func TestCopyReply(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "question", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "answer", Done: true},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if err := tt.Click(a.text.Copy()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.view.copied == "" {
		t.Fatal("the control did not report the copy")
	}
	names := tt.AccessAll()
	found := false
	for _, info := range names {
		if info.Name == a.text.Copied() {
			found = true
		}
	}
	if !found {
		t.Errorf("the copied control is not named %q: %+v", a.text.Copied(), names)
	}
}

// A copy control sits under the reply's last text, not under the one a call follows.
func TestCopyFooterPosition(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "question", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartText, Text: "first", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
			{Type: agent.PartText, Text: "second", Status: agent.PartDone},
		}},
	}
	rows := a.rowsFor(conv)
	marked := 0
	for _, row := range rows {
		if row.Copy {
			marked++
			if got := present.Text(row); got != "second" {
				t.Errorf("the copy control sits under %q", got)
			}
		}
	}
	if marked != 1 {
		t.Errorf("%d rows carry a copy control, want 1", marked)
	}
}
