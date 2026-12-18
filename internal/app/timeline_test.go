package app

import (
	"testing"

	"lingzhu/internal/assistant/agent"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A short conversation starts at the top, not above the composer.
func TestFirstMessageStartsAtTop(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "第一条消息", Done: true},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	message, ok := tt.Find("第一条消息")
	if !ok {
		t.Fatalf("no first message in %q", tt.Texts())
	}
	if message.Y > 200 {
		t.Errorf("first message y %.1f, not at the top", message.Y)
	}
}

// A summarized history shows a divider that opens to the summary.
func TestCompactionRow(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "old question", Done: true},
		{ID: 2, Role: agent.RoleUser, Text: "new question", Done: true},
	}
	conv.Summary = "The old question was answered."
	conv.SummaryCutoff = 1
	conv.ContextTokens = 123
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.CompactionDone()) || !tt.HasText(a.text.ContextTokens(123)) {
		t.Fatalf("no compaction row in %q", tt.Texts())
	}
	if tt.HasText(conv.Summary) {
		t.Fatalf("summary shows while closed: %q", tt.Texts())
	}
	if err := tt.Click(a.text.CompactionDone()); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(conv.Summary) {
		t.Errorf("no summary after opening in %q", tt.Texts())
	}
}

// Reading older messages offers a way back to the newest one, and taking it scrolls there.
func TestJumpToLatest(t *testing.T) {
	a := New()
	conv := a.current()
	for i := range 40 {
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

	list := a.view.chatList
	list.ScrollTo(0, s.Start)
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

// The timeline reading place survives a restart with the store.
func TestTimelinePlacePersists(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	conv := a.current()
	a.rememberTimelinePlace(conv.ID, "row-key")
	a.flushTimelinePlaces()
	if err := a.store.Close(); err != nil {
		t.Fatal(err)
	}
	a.store = nil

	b := New()
	b.dataDir = a.dataDir
	defer b.Close()
	if err := b.openStore(); err != nil {
		t.Fatal(err)
	}
	b.loadTimelinePlaces()
	if got := b.timelinePlace(conv.ID); got != "row-key" {
		t.Errorf("timeline place %q after reopen", got)
	}
}

// The timeline style survives a reopen.
func TestTimelineStylePersists(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	a.setTimelineStyle(timelineSeparate)
	if err := a.store.Close(); err != nil {
		t.Fatal(err)
	}
	a.store = nil

	b := New()
	b.dataDir = a.dataDir
	if err := b.openStore(); err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	b.loadTimelineStyle()
	if b.timelineStyle != timelineSeparate {
		t.Errorf("timeline style %q after reopen", b.timelineStyle)
	}
}
