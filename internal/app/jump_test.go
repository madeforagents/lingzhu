package app

import (
	"strings"
	"testing"

	"lingzhu/internal/agent"

	"github.com/egoist/mygo/ui"
)

// Reading older messages offers a way back to the newest one, and taking it
// scrolls there.
func TestJumpToLatest(t *testing.T) {
	a := New()
	conv := a.current()
	for i := 0; i < 40; i++ {
		role := agent.RoleUser
		if i%2 == 1 {
			role = agent.RoleAssistant
		}
		conv.Messages = append(conv.Messages, &agent.Message{
			ID:   uint64(i + 1),
			Role: role,
			Text: "message",
			Done: true,
		})
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if tt.HasText(a.text.JumpToLatest()) {
		t.Fatalf("the offer shows while the newest message is in view: %q", tt.Texts())
	}

	// Scroll away from the end, as reading older messages does.
	list := a.view.listFor(conv.ID)
	list.ScrollTo(0, ui.Start)
	tt.Frame()
	if !tt.HasText(a.text.JumpToLatest()) {
		t.Fatalf("no offer after scrolling away: %q", tt.Texts())
	}

	if err := tt.Click(a.text.JumpToLatest()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !list.AtEnd() {
		t.Error("the list did not go back to the end")
	}
	if tt.HasText(a.text.JumpToLatest()) {
		t.Errorf("the offer stayed after going back: %q", tt.Texts())
	}
}

// The offer floats over the list, so showing it does not resize the list and
// shift what the user is reading.
func TestJumpToLatestFloats(t *testing.T) {
	a := New()
	conv := a.current()
	for i := 0; i < 40; i++ {
		conv.Messages = append(conv.Messages, &agent.Message{
			ID:   uint64(i + 1),
			Role: agent.RoleUser,
			Text: "message",
			Done: true,
		})
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	atEnd, ok := listArea(tt)
	if !ok {
		t.Fatal("no list")
	}

	list := a.view.listFor(conv.ID)
	list.ScrollTo(0, ui.Start)
	tt.Frame()
	scrolled, ok := listArea(tt)
	if !ok {
		t.Fatal("no list after scrolling")
	}
	if scrolled != atEnd {
		t.Errorf("the offer resized the list: %+v, was %+v", scrolled, atEnd)
	}
	button, ok := tt.Find(a.text.JumpToLatest())
	if !ok {
		t.Fatal("no offer")
	}
	if button.Y+button.H > scrolled.Y+scrolled.H || button.Y < scrolled.Y+scrolled.H-60 {
		t.Errorf("the offer is not floating at the list's end: button %+v, list %+v", button, scrolled)
	}
}

// listArea returns the bounds of the view's message list.
func listArea(tt *ui.Tester) (ui.Rect, bool) {
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleList {
			return info.Bounds, true
		}
	}
	return ui.Rect{}, false
}

// The offer measures the last row's box: a nudge stays hidden, a screen away
// shows.
func TestChatScrollDistance(t *testing.T) {
	scroll := chatScroll{
		viewport:     ui.Rect{X: 240, Y: 88, W: 760, H: 505},
		viewportConv: 7,
		lastRow:      ui.Rect{Y: 450, H: 120},
		lastRowConv:  7,
	}
	if scroll.farFromEnd(7, 30, &ui.ListState{}) {
		t.Error("a row at the end counts as far")
	}
	scroll.lastRow.Y += 600
	if !scroll.farFromEnd(7, 30, &ui.ListState{}) {
		t.Error("more than the list's height below the end is not far")
	}
	// Another conversation's measurements do not count.
	if scroll.farFromEnd(8, 30, &ui.ListState{}) {
		t.Error("another conversation's measurements count")
	}
}

// A last row the list no longer builds still bounds the distance with the
// height it had: a long reply scrolled above keeps the offer shown.
func TestChatScrollLastRowHeight(t *testing.T) {
	scroll := chatScroll{
		viewport:     ui.Rect{Y: 88, H: 505},
		viewportConv: 7,
		lastRowH:     1200,
		lastRowHConv: 7,
	}
	if !scroll.farFromEnd(7, 30, &ui.ListState{}) {
		t.Error("a 1200 DIP last row is not far from the end")
	}
	scroll.lastRowH = 100
	if scroll.farFromEnd(7, 30, &ui.ListState{}) {
		t.Error("a short last row is far from the end")
	}
}

// The offer waits until the reader is more than a screen from the end, as
// opencode's timeline does, so a nudge does not crowd the list.
func TestJumpToLatestNeedsDistance(t *testing.T) {
	a := New()
	conv := a.current()
	for i := 0; i < 40; i++ {
		conv.Messages = append(conv.Messages, &agent.Message{
			ID:   uint64(i + 1),
			Role: agent.RoleAssistant,
			Text: "message",
			Done: true,
		})
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if tt.HasText(a.text.JumpToLatest()) {
		t.Fatalf("the offer shows at the end: %q", tt.Texts())
	}

	// A nudge away from the end is not far enough.
	tt.Scroll(500, 300, 0, -200)
	tt.Frame()
	if tt.HasText(a.text.JumpToLatest()) {
		t.Fatalf("the offer shows 200 DIPs from the end: %q", tt.Texts())
	}

	// More than a screen away, it shows.
	tt.Scroll(500, 300, 0, -400)
	tt.Frame()
	if !tt.HasText(a.text.JumpToLatest()) {
		t.Fatalf("no offer 600 DIPs from the end: %q", tt.Texts())
	}

	// Back within a screen, it hides again.
	tt.Scroll(500, 300, 0, 200)
	tt.Frame()
	if tt.HasText(a.text.JumpToLatest()) {
		t.Fatalf("the offer stays 400 DIPs from the end: %q", tt.Texts())
	}
}

// While the view follows a growing reply it pins the end at once, as
// opencode's timeline does, rather than trailing the streamed text with a
// spring that keeps moving it.
func TestFollowPinsTheEnd(t *testing.T) {
	a := New()
	conv := a.current()
	for i := 0; i < 39; i++ {
		conv.Messages = append(conv.Messages, &agent.Message{
			ID:   uint64(i + 1),
			Role: agent.RoleAssistant,
			Text: "message",
			Done: true,
		})
	}
	// A notice shows plain text, so the test measures the row it grows.
	conv.Messages = append(conv.Messages, &agent.Message{
		ID:   40,
		Role: agent.RoleNotice,
		Text: "note",
	})
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	atRest, ok := tt.Find("note")
	if !ok {
		t.Fatalf("no notice in %q", tt.Texts())
	}
	end := atRest.Y + atRest.H
	list := a.view.listFor(conv.ID)
	for k := 1; k <= 20; k++ {
		text := "note\n" + strings.Repeat("line\n", k)
		conv.Messages[39].Text = text
		tt.Frame()
		row, ok := tt.Find(text)
		if !ok {
			t.Fatalf("step %d: no notice in %q", k, tt.Texts())
		}
		if row.Y+row.H != end {
			t.Fatalf("step %d: the notice ends at %v, not pinned at %v", k, row.Y+row.H, end)
		}
		if !list.AtEnd() {
			t.Fatalf("step %d: the list left the end while following", k)
		}
		if tt.HasText(a.text.JumpToLatest()) {
			t.Fatalf("step %d: the offer showed while following: %q", k, tt.Texts())
		}
	}
}
