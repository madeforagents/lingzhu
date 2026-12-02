package convqueue

import (
	"testing"

	"lingzhu/internal/assistant/agent"
)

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
	if q.SteerPrompt(conv.ID) != "later" {
		t.Fatalf("steer %q", q.SteerPrompt(conv.ID))
	}
	q.PauseHeld(conv)
	if len(conv.Queued) != 1 || conv.Queued[0] != "later" || q.SteerPrompt(conv.ID) != "" {
		t.Fatalf("after pause: queue %v steer %q", conv.Queued, q.SteerPrompt(conv.ID))
	}
	conv.Messages[0].Done = true
	q.Resume(conv.ID)
	q.AfterTurn(conv)
	if len(sent) != 1 || sent[0] != "later" {
		t.Fatalf("sent %v", sent)
	}
}
