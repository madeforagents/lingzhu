package app

import (
	"strings"
	"testing"

	"lingzhu/internal/agent"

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

// A prompt typed while a reply streams waits, then sends when the reply ends.
func TestQueueWhileBusyThenDrains(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "first", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "working", Done: false},
	}
	if !a.queue(conv, "second") {
		t.Fatal("queue refused")
	}
	if len(conv.Queued) != 1 || conv.Queued[0] != "second" || conv.Draft != "" {
		t.Fatalf("queued %+v draft %q", conv.Queued, conv.Draft)
	}
	conv.Messages[1].Done = true
	a.afterTurn(conv)
	if len(conv.Queued) != 0 {
		t.Errorf("queue after draining %+v", conv.Queued)
	}
	found := false
	for _, message := range conv.Messages {
		if message.Role == agent.RoleUser && message.Text == "second" {
			found = true
		}
	}
	if !found {
		t.Errorf("queued prompt was not sent: %+v", conv.Messages)
	}
}

// Stopping a reply pauses its queue; the next send resumes it.
func TestQueuePausesOnStop(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "first", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "working", Done: false},
	}
	if !a.queue(conv, "second") {
		t.Fatal("queue refused")
	}
	a.stop(conv)
	if !a.queuePaused(conv) || len(conv.Queued) != 1 {
		t.Fatalf("paused %v queued %+v", a.queuePaused(conv), conv.Queued)
	}
	a.afterTurn(conv)
	if len(conv.Queued) != 1 {
		t.Fatalf("paused queue drained: %+v", conv.Queued)
	}
	if !a.sendQueued(conv) {
		t.Fatal("could not resume the queue")
	}
	if len(conv.Queued) != 0 {
		t.Errorf("queue after resuming %+v", conv.Queued)
	}
}

// "Send now" stops the current reply and sends the chosen queued prompt before the rest.
func TestSteerQueued(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "first", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "working", Done: false},
	}
	if !a.queue(conv, "second") || !a.queue(conv, "third") {
		t.Fatal("queue refused")
	}
	if !a.steerQueued(conv, 0) {
		t.Fatal("steer refused")
	}
	if len(conv.Queued) != 1 || conv.Queued[0] != "third" || !a.queuePaused(conv) {
		t.Fatalf("queue after steer %+v paused %v", conv.Queued, a.queuePaused(conv))
	}
	if a.queues.SteerPrompt(conv.ID) != "second" {
		t.Fatalf("steer prompt %q", a.queues.SteerPrompt(conv.ID))
	}
	a.afterTurn(conv)
	if len(conv.Queued) != 0 {
		t.Errorf("queue after steering %+v", conv.Queued)
	}
	var order []string
	for _, message := range conv.Messages {
		if message.Role == agent.RoleUser {
			order = append(order, message.Text)
		}
	}
	if strings.Join(order, ",") != "first,second,third" {
		t.Errorf("user order %v", order)
	}
}

// The queue shows its prompts above the composer, and one can be removed.
func TestQueueView(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "first", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "working", Done: false},
	}
	if !a.queue(conv, "second") {
		t.Fatal("queue refused")
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.QueueTitle(1)) || !tt.HasText("second") {
		t.Fatalf("no queue in %q", tt.Texts())
	}
	if err := tt.Click(a.text.QueueRemove()); err != nil {
		t.Fatal(err)
	}
	if len(conv.Queued) != 0 {
		t.Errorf("queue after removing %+v", conv.Queued)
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

// Focus without a window, as in tests, is a no-op.
func TestFocusWithoutWindow(t *testing.T) {
	a := New()
	a.Focus()
}

// The queue is saved with the conversation and waits for the user after a restart.
func TestQueueRestoresPaused(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	conv := a.current()
	conv.Queued = []string{"queued after restart"}
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleUser, Text: "first", Done: true}}
	a.saveChats()
	a.Close()

	b := New()
	b.dataDir = a.dataDir
	defer b.Close()
	if err := b.openStore(); err != nil {
		t.Fatal(err)
	}
	b.loadChats()
	if len(b.chats) != 1 || len(b.chats[0].Queued) != 1 || b.chats[0].Queued[0] != "queued after restart" {
		t.Fatalf("restored queue %+v", b.chats)
	}
	if !b.queuePaused(b.chats[0]) {
		t.Error("restored queue is not paused")
	}
	if !strings.Contains(b.chats[0].Queued[0], "restart") {
		t.Errorf("queue text %q", b.chats[0].Queued[0])
	}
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
	tt.Frame()
	if a.view.rows[conv.ID] == first {
		t.Error("the projection was reused after a message appeared")
	}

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
	if len(a.view.openParts) == 0 || len(a.view.lists) == 0 {
		t.Fatalf("nothing kept: parts %d, lists %d", len(a.view.openParts), len(a.view.lists))
	}
	a.closeChat(conv.ID)
	if len(a.view.openParts) != 0 || len(a.view.lists) != 0 {
		t.Errorf("rows after closing: parts %d, lists %d", len(a.view.openParts), len(a.view.lists))
	}
}

// Reading older messages offers a way back to the newest one, and taking it scrolls there.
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
