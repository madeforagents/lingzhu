package app

import (
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"

	"github.com/egoist/mygo/ui"
)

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

// Queued prompts can be reordered, and a removal can be undone from the queue panel.
func TestQueueMoveAndUndoView(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "first", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "working", Done: false},
	}
	if !a.queue(conv, "second") || !a.queue(conv, "third") {
		t.Fatal("queue refused")
	}
	a.moveQueued(conv, 1, -1)
	if len(conv.Queued) != 2 || conv.Queued[0] != "third" || conv.Queued[1] != "second" {
		t.Fatalf("after move %+v", conv.Queued)
	}
	a.removeQueued(conv, 0)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.QueueUndo()) {
		t.Fatalf("no undo action in %q", tt.Texts())
	}
	if err := tt.Click(a.text.QueueUndo()); err != nil {
		t.Fatal(err)
	}
	if len(conv.Queued) != 2 || conv.Queued[0] != "third" || conv.Queued[1] != "second" {
		t.Fatalf("after undo %+v", conv.Queued)
	}
}

// Queue-first adds a prompt ahead of the others while a reply streams.
func TestQueueFirst(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "first", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "working", Done: false},
	}
	if !a.queue(conv, "second") || !a.queueFirst(conv, "first queued") {
		t.Fatal("queue refused")
	}
	if len(conv.Queued) != 2 || conv.Queued[0] != "first queued" || conv.Queued[1] != "second" {
		t.Fatalf("queued %+v", conv.Queued)
	}
}

// A queued prompt can be edited in the composer, restoring the draft it replaced once sent.
func TestQueueEdit(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "first", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "working", Done: false},
	}
	if !a.queue(conv, "queued text") {
		t.Fatal("queue refused")
	}
	a.setDraft(conv, "draft in progress")
	if !a.editQueued(conv, 0) {
		t.Fatal("edit refused")
	}
	if len(conv.Queued) != 0 || conv.Draft != "queued text" {
		t.Fatalf("after edit: queue %+v draft %q", conv.Queued, conv.Draft)
	}
	conv.Messages[1].Done = true
	if !a.send(conv, conv.Draft) {
		t.Fatal("send refused")
	}
	if got := a.view.draftFor(conv).Peek(); got != "draft in progress" {
		t.Errorf("draft restored %q", got)
	}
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
