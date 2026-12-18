package convqueue

import (
	"testing"

	"lingzhu/internal/assistant/agent"
)

// Queue-first insertion puts a prompt ahead of the rest, and move swaps neighbors.
func TestQueueFirstAndMove(t *testing.T) {
	conv := &agent.Conversation{ID: 1}
	q := NewQueue(
		func(*agent.Conversation, string) bool { return true },
		func(*agent.Conversation, string, *agent.NoticeCard) bool { return true },
		func() {},
		func(uint64) *agent.Conversation { return conv },
		func() bool { return false },
	)
	conv.Messages = []*agent.Message{{Role: agent.RoleAssistant, Done: false}}
	if !q.Enqueue(conv, "second") || !q.Enqueue(conv, "third") || !q.EnqueueFirst(conv, "first") {
		t.Fatal("queue refused a prompt")
	}
	if len(conv.Queued) != 3 || conv.Queued[0] != "first" || conv.Queued[1] != "second" || conv.Queued[2] != "third" {
		t.Fatalf("queued %v", conv.Queued)
	}
	if !q.Move(conv, 2, -1) {
		t.Fatal("move refused")
	}
	if conv.Queued[1] != "third" || conv.Queued[2] != "second" {
		t.Fatalf("after move %v", conv.Queued)
	}
	if q.Move(conv, 0, -1) || q.Move(conv, 2, 1) {
		t.Error("move went out of bounds")
	}
}

// Removing a queued prompt can be undone back to its place.
func TestQueueRemoveUndo(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Queued: []string{"first", "second"}}
	q := NewQueue(
		func(*agent.Conversation, string) bool { return true },
		func(*agent.Conversation, string, *agent.NoticeCard) bool { return true },
		func() {},
		func(uint64) *agent.Conversation { return conv },
		func() bool { return false },
	)
	if !q.Remove(conv, 0) || len(conv.Queued) != 1 || conv.Queued[0] != "second" {
		t.Fatalf("after remove %v", conv.Queued)
	}
	if !q.CanUndo(conv) || !q.Undo(conv) {
		t.Fatal("undo refused")
	}
	if len(conv.Queued) != 2 || conv.Queued[0] != "first" || conv.Queued[1] != "second" {
		t.Fatalf("after undo %v", conv.Queued)
	}
	if q.CanUndo(conv) || q.Undo(conv) {
		t.Error("undo repeated")
	}
}

// A busy conversation holds prompts until its reply ends, then sends them in order.
func TestQueueHoldsAndSends(t *testing.T) {
	var sent []string
	conv := &agent.Conversation{ID: 1}
	q := NewQueue(
		func(_ *agent.Conversation, text string) bool {
			sent = append(sent, text)
			return true
		},
		func(*agent.Conversation, string, *agent.NoticeCard) bool { return true },
		func() {},
		func(uint64) *agent.Conversation { return conv },
		func() bool { return false },
	)

	conv.Messages = []*agent.Message{{Role: agent.RoleAssistant, Done: false}}
	if !q.Enqueue(conv, "first") || !q.Enqueue(conv, "second") {
		t.Fatal("queue refused a prompt")
	}
	if len(sent) != 0 || len(conv.Queued) != 2 {
		t.Fatalf("sent %v, queued %v", sent, conv.Queued)
	}
	conv.Messages[0].Done = true
	q.SendQueued(conv)
	if len(sent) != 1 || sent[0] != "first" {
		t.Fatalf("sent %v", sent)
	}
	q.SendQueued(conv)
	if len(sent) != 2 || sent[1] != "second" {
		t.Fatalf("sent %v", sent)
	}
}

// A background notice runs before a queued prompt.
func TestQueueNoticeBeforePrompts(t *testing.T) {
	var sent, woken []string
	conv := &agent.Conversation{ID: 1}
	q := NewQueue(
		func(_ *agent.Conversation, text string) bool {
			sent = append(sent, text)
			return true
		},
		func(_ *agent.Conversation, text string, _ *agent.NoticeCard) bool {
			woken = append(woken, text)
			return true
		},
		func() {},
		func(uint64) *agent.Conversation { return conv },
		func() bool { return false },
	)
	conv.Messages = []*agent.Message{{Role: agent.RoleAssistant, Done: false}}
	q.AddNotice(conv.ID, Notice{Text: "notice"})
	if !q.Enqueue(conv, "next") {
		t.Fatal("queue refused a prompt")
	}
	conv.Messages[0].Done = true
	q.AfterTurn(conv)
	if len(woken) != 1 || woken[0] != "notice" || len(sent) != 0 {
		t.Fatalf("woken %v sent %v", woken, sent)
	}
	q.AfterTurn(conv)
	if len(sent) != 1 || sent[0] != "next" {
		t.Fatalf("sent %v", sent)
	}
}

// A steer stops the reply, goes before the rest of the queue, and the queue continues after it.
func TestQueueSteerAfterTurn(t *testing.T) {
	var sent []string
	conv := &agent.Conversation{ID: 1}
	q := NewQueue(
		func(_ *agent.Conversation, text string) bool {
			sent = append(sent, text)
			return true
		},
		func(*agent.Conversation, string, *agent.NoticeCard) bool { return true },
		func() {},
		func(uint64) *agent.Conversation { return conv },
		func() bool { return false },
	)
	conv.Messages = []*agent.Message{{Role: agent.RoleAssistant, Done: false}}
	conv.Queued = []string{"first", "second"}
	if !q.Steer(conv, 1) {
		t.Fatal("steer refused")
	}
	if len(conv.Queued) != 1 || conv.Queued[0] != "first" {
		t.Fatalf("after steer: queue %v", conv.Queued)
	}
	q.AfterTurn(conv)
	q.AfterTurn(conv)
	if len(sent) != 2 || sent[0] != "second" || sent[1] != "first" {
		t.Fatalf("sent %v", sent)
	}
}

// A queued prompt that fails to send goes back to the queue with its draft and pauses it.
func TestQueueSendQueuedRestoresOnFailure(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Queued: []string{"next"}, Draft: "draft"}
	q := NewQueue(
		func(*agent.Conversation, string) bool { return false },
		func(*agent.Conversation, string, *agent.NoticeCard) bool { return true },
		func() {},
		func(uint64) *agent.Conversation { return conv },
		func() bool { return false },
	)
	if q.SendQueued(conv) {
		t.Fatal("send succeeded")
	}
	if len(conv.Queued) != 1 || conv.Queued[0] != "next" || conv.Draft != "draft" || !q.Paused(conv) {
		t.Errorf("queue %v draft %q paused %v", conv.Queued, conv.Draft, q.Paused(conv))
	}
}

// A steer is held until the interrupted reply ends, then goes first.
func TestQueuePauseKeepsSteer(t *testing.T) {
	var sent []string
	conv := &agent.Conversation{ID: 1}
	q := NewQueue(
		func(_ *agent.Conversation, text string) bool {
			sent = append(sent, text)
			return true
		},
		func(*agent.Conversation, string, *agent.NoticeCard) bool { return true },
		func() {},
		func(uint64) *agent.Conversation { return conv },
		func() bool { return false },
	)
	conv.Messages = []*agent.Message{{Role: agent.RoleAssistant, Done: false}}
	conv.Queued = []string{"later"}
	if !q.Steer(conv, 0) {
		t.Fatal("steer refused")
	}
	q.PauseHeld(conv)
	if len(conv.Queued) != 1 || conv.Queued[0] != "later" {
		t.Fatalf("after pause: queue %v", conv.Queued)
	}
	conv.Messages[0].Done = true
	q.Resume(conv.ID)
	q.AfterTurn(conv)
	if len(sent) != 1 || sent[0] != "later" {
		t.Fatalf("sent %v", sent)
	}
}
