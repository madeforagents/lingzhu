package app

import (
	"testing"

	"lingzhu/internal/assistant/agent"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// A draft is not a session yet: its welcome and composer stay centered together, and the first message sends the composer to the bottom.
func TestTemporaryChatCentered(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	send, ok := tt.Find("发送")
	if !ok {
		t.Fatalf("no send button in %q", tt.Texts())
	}
	if center := send.Y + send.H/2; center > 500 {
		t.Errorf("draft composer center is %.1f, not centered", center)
	}
	tt.Type("第一条消息")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	send, ok = tt.Find("发送")
	if !ok {
		t.Fatalf("no send button after sending in %q", tt.Texts())
	}
	if center := send.Y + send.H/2; center < 600 {
		t.Errorf("composer center after sending is %.1f, not at the bottom", center)
	}
}

// The window states are kept in the database, so the app's data is one file.
func TestWindowStatesInStore(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	states, err := a.LoadWindowStates()
	if err != nil || len(states) != 0 {
		t.Fatalf("states before saving: %v %v", states, err)
	}
	want := map[string]mygo.WindowState{"main": {X: 10, Y: 20, Width: 1000, Height: 700}}
	if err := a.SaveWindowStates(want); err != nil {
		t.Fatal(err)
	}
	got, err := a.LoadWindowStates()
	if err != nil {
		t.Fatal(err)
	}
	if got["main"] != want["main"] {
		t.Errorf("state %+v, want %+v", got["main"], want["main"])
	}
}

// Without a database the window states are not kept, and the window opens with its options.
func TestWindowStatesWithoutStore(t *testing.T) {
	a := New()
	if _, err := a.LoadWindowStates(); err == nil {
		t.Error("a window state was read without a store")
	}
	if err := a.SaveWindowStates(map[string]mygo.WindowState{"main": {Width: 1}}); err == nil {
		t.Error("a window state was saved without a store")
	}
}

// Focus without a window, as in tests, is a no-op.
func TestFocusWithoutWindow(t *testing.T) {
	a := New()
	a.Focus()
}

// The row projection is reused while the messages' shape holds, and rebuilt when a message appears, gains a part or gains text.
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

	conv.Messages = append(conv.Messages, &agent.Message{ID: 3, Role: agent.RoleAssistant, Text: "done", Done: true})
	a.touch()
	tt.Frame()
	if a.view.rows[conv.ID] == first {
		t.Error("the projection was reused after a message appeared")
	}

	before := a.view.rows[conv.ID]
	conv.Messages[1].Parts = append(conv.Messages[1].Parts, agent.Part{
		Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b",
	})
	a.touch()
	tt.Frame()
	if a.view.rows[conv.ID] == before {
		t.Error("the projection was reused after a part appeared")
	}
	if !tt.HasText("读取 2 个文件") {
		t.Errorf("the two calls did not group: %q", tt.Texts())
	}
}

// A text part that gains text between two calls breaks their run, so the projection is rebuilt then too.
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

	conv.Messages[0].Parts = append(conv.Messages[0].Parts, agent.Part{Type: agent.PartText, Text: "answer", Status: agent.PartDone})
	a.touch()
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

// Closing a temporary conversation drops the rows the view kept for it.
func TestViewForgetsClosedChat(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
		{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
	}}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if len(a.view.openParts) == 0 || len(a.view.rows) == 0 {
		t.Fatalf("nothing kept: parts %d, rows %d", len(a.view.openParts), len(a.view.rows))
	}
	a.closeChat(conv.ID)
	if len(a.view.openParts) != 0 || len(a.view.rows) != 0 {
		t.Errorf("rows after closing: parts %d, rows %d", len(a.view.openParts), len(a.view.rows))
	}
}
