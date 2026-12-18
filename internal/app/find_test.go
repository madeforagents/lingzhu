package app

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Ctrl+F finds prose in the conversation, Enter steps through matches, and Escape closes the bar.
func TestFindInChat(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "alpha needle", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "another needLE here", Done: true},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if err := tt.Click(a.text.FindInChat()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.view.findOpen.Peek() {
		t.Fatal("find bar did not open")
	}
	tt.Type("needle")
	tt.Frame()
	if !tt.HasText(a.text.FindCount(1, 2)) {
		t.Fatalf("matches status missing in %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText(a.text.FindCount(2, 2)) {
		t.Fatalf("next match status missing in %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.view.findOpen.Peek() {
		t.Error("find bar stayed open after Escape")
	}
}

// Alt+Up/Down moves between user prompts, and switching chats restores the reading place.
func TestTimelinePlaceAndMessageNav(t *testing.T) {
	a := newTestApp(t)
	first := a.current()
	first.Temporary = false
	for i := range 12 {
		first.Messages = append(first.Messages,
			&agent.Message{ID: uint64(i*2 + 1), Role: agent.RoleUser, Text: fmt.Sprintf("prompt %d", i), Done: true},
			&agent.Message{ID: uint64(i*2 + 2), Role: agent.RoleAssistant, Text: fmt.Sprintf("answer %d", i), Done: true},
		)
	}
	second := a.newChat()
	second.Temporary = false
	second.Messages = []*agent.Message{{ID: 100, Role: agent.RoleUser, Text: "other chat", Done: true}}
	a.selectChatID(strconv.FormatUint(first.ID, 10))

	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	list := a.view.chatList
	rows := a.rowsFor(first)
	target := 0
	for i, row := range rows {
		if row.Kind == viewmodel.RowMessage && row.Message != nil && row.Message.Text == "answer 5" {
			target = i
			break
		}
	}
	list.ScrollTo(target, s.Start)
	tt.Frame()
	anchor, ok := tt.Find("answer 5")
	if !ok {
		t.Fatalf("no answer row in %q", tt.Texts())
	}
	a.selectChatID(strconv.FormatUint(second.ID, 10))
	tt.Frame()
	a.selectChatID(strconv.FormatUint(first.ID, 10))
	tt.Frame()
	again, ok := tt.Find("answer 5")
	if !ok {
		t.Fatalf("no answer row after returning in %q", tt.Texts())
	}
	if delta := again.Y - anchor.Y; delta > 1 || delta < -1 {
		t.Errorf("reading place moved %.1f after switching chats", delta)
	}

	a.jumpMessage(-1)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	prev, ok := tt.Find("prompt 5")
	if !ok {
		t.Fatalf("no prompt before the view in %q", tt.Texts())
	}
	if prev.Y < 0 || prev.Y > 700 {
		t.Errorf("previous prompt at y %.1f, not in view", prev.Y)
	}
}
