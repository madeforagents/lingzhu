// Package convqueue keeps the prompts a conversation holds while a reply runs.
package convqueue

import (
	"strings"

	"lingzhu/internal/assistant/agent"
)

// Notice is a background result waiting for a busy conversation to end.
type Notice struct {
	Text string
	Card *agent.NoticeCard
}

// Queue keeps queued prompts, paused queues, steers and pending notices by conversation.
type Queue struct {
	paused  map[uint64]bool
	steer   map[uint64]string
	notices map[uint64][]Notice
	undo    map[uint64]removedPrompt

	send   func(*agent.Conversation, string) bool
	wake   func(*agent.Conversation, string, *agent.NoticeCard) bool
	save   func()
	find   func(uint64) *agent.Conversation
	closed func() bool
}

// NewQueue wires a queue to the app's sends, saves and lookups.
func NewQueue(
	send func(*agent.Conversation, string) bool,
	wake func(*agent.Conversation, string, *agent.NoticeCard) bool,
	save func(),
	find func(uint64) *agent.Conversation,
	closed func() bool,
) *Queue {
	return &Queue{
		paused:  map[uint64]bool{},
		steer:   map[uint64]string{},
		notices: map[uint64][]Notice{},
		undo:    map[uint64]removedPrompt{},
		send:    send,
		wake:    wake,
		save:    save,
		find:    find,
		closed:  closed,
	}
}

// Reset forgets what a fresh load replaces.
func (q *Queue) Reset() {
	q.paused = map[uint64]bool{}
	q.steer = map[uint64]string{}
	q.undo = map[uint64]removedPrompt{}
}

// Pause marks a conversation's queue as waiting for the user.
func (q *Queue) Pause(id uint64) {
	q.paused[id] = true
}

// Resume clears a conversation's paused queue.
func (q *Queue) Resume(id uint64) {
	delete(q.paused, id)
}

// Paused reports whether a conversation's queue waits for the user.
func (q *Queue) Paused(conv *agent.Conversation) bool {
	return q.paused[conv.ID]
}

// Clear drops everything held for a conversation.
func (q *Queue) Clear(id uint64) {
	delete(q.paused, id)
	delete(q.steer, id)
	delete(q.notices, id)
	delete(q.undo, id)
}

// AddNotice holds a background result until the conversation is free.
func (q *Queue) AddNotice(id uint64, notice Notice) {
	q.notices[id] = append(q.notices[id], notice)
}

// Enqueue adds text to conv, sending it at once when the conversation is idle and holding it until the reply ends when it is not.
func (q *Queue) Enqueue(conv *agent.Conversation, text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	if !conv.Busy() {
		return q.send(conv, text)
	}
	conv.Queued = append(conv.Queued, text)
	conv.Draft = ""
	delete(q.paused, conv.ID)
	q.save()
	return true
}

// EnqueueFirst adds text to the front of conv's queue, or sends it at once when the conversation is idle.
func (q *Queue) EnqueueFirst(conv *agent.Conversation, text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	if !conv.Busy() {
		return q.send(conv, text)
	}
	conv.Queued = append([]string{text}, conv.Queued...)
	conv.Draft = ""
	delete(q.paused, conv.ID)
	q.save()
	return true
}

// SendQueued sends the first waiting prompt, keeping the user's draft, and reports whether one went.
func (q *Queue) SendQueued(conv *agent.Conversation) bool {
	if len(conv.Queued) == 0 || conv.Busy() {
		return false
	}
	text := conv.Queued[0]
	draft := conv.Draft
	conv.Queued = conv.Queued[1:]
	if !q.send(conv, text) {
		conv.Queued = append([]string{text}, conv.Queued...)
		conv.Draft = draft
		q.paused[conv.ID] = true
		q.save()
		return false
	}
	conv.Draft = draft
	delete(q.paused, conv.ID)
	q.save()
	return true
}

// Steer sends one waiting prompt now: an idle conversation sends it at once, and a running one stops first, then sends it before the rest.
func (q *Queue) Steer(conv *agent.Conversation, index int) bool {
	if index < 0 || index >= len(conv.Queued) {
		return false
	}
	text := conv.Queued[index]
	conv.Queued = removeAt(conv.Queued, index)
	if !conv.Busy() {
		if !q.send(conv, text) {
			conv.Queued = insertAt(conv.Queued, index, text)
			q.save()
			return false
		}
		q.save()
		return true
	}
	if previous := q.steer[conv.ID]; previous != "" {
		conv.Queued = append([]string{previous}, conv.Queued...)
		delete(q.steer, conv.ID)
	}
	if conv.RunningTool() && conv.QueueSteer(text) {
		q.save()
		return true
	}
	q.steer[conv.ID] = text
	q.paused[conv.ID] = true
	conv.Stop()
	q.save()
	return true
}

// Remove drops one waiting prompt and remembers it for undo.
func (q *Queue) Remove(conv *agent.Conversation, index int) bool {
	if index < 0 || index >= len(conv.Queued) {
		return false
	}
	q.undo[conv.ID] = removedPrompt{index: index, text: conv.Queued[index]}
	conv.Queued = removeAt(conv.Queued, index)
	if len(conv.Queued) == 0 {
		delete(q.paused, conv.ID)
	}
	q.save()
	return true
}

// Undo puts the last removed prompt back at its place and reports whether one returned.
func (q *Queue) Undo(conv *agent.Conversation) bool {
	if _, ok := q.undo[conv.ID]; !ok {
		return false
	}
	conv.Queued = insertAt(conv.Queued, q.undo[conv.ID].index, q.undo[conv.ID].text)
	delete(q.undo, conv.ID)
	q.save()
	return true
}

// CanUndo reports whether a removed prompt waits to be restored.
func (q *Queue) CanUndo(conv *agent.Conversation) bool {
	_, ok := q.undo[conv.ID]
	return ok
}

// Move swaps a queued prompt with its neighbor in direction delta and reports whether it moved.
func (q *Queue) Move(conv *agent.Conversation, index, delta int) bool {
	next := index + delta
	if index < 0 || index >= len(conv.Queued) || next < 0 || next >= len(conv.Queued) || delta == 0 {
		return false
	}
	conv.Queued[index], conv.Queued[next] = conv.Queued[next], conv.Queued[index]
	q.save()
	return true
}

// removedPrompt is one prompt taken out of a queue and where it stood.
type removedPrompt struct {
	index int
	text  string
}

// PauseHeld holds queued prompts after the user stops a reply. A steer waiting for the old reply goes back to the front of the queue.
func (q *Queue) PauseHeld(conv *agent.Conversation) {
	if text, ok := q.steer[conv.ID]; ok {
		delete(q.steer, conv.ID)
		conv.Queued = append([]string{text}, conv.Queued...)
	}
	if len(conv.Queued) > 0 {
		q.paused[conv.ID] = true
	}
}

// AfterTurn sends a steered prompt or the next queued one once a reply has ended, unless the queue was paused or its conversation is gone.
func (q *Queue) AfterTurn(conv *agent.Conversation) {
	if q.closed() || conv.Closed || conv.Busy() || q.find(conv.ID) != conv {
		return
	}
	if notices := q.notices[conv.ID]; len(notices) > 0 {
		notice := notices[0]
		if len(notices) == 1 {
			delete(q.notices, conv.ID)
		} else {
			q.notices[conv.ID] = notices[1:]
		}
		if !q.wake(conv, notice.Text, notice.Card) {
			q.notices[conv.ID] = append([]Notice{notice}, q.notices[conv.ID]...)
		}
		return
	}
	if text, ok := q.steer[conv.ID]; ok {
		delete(q.steer, conv.ID)
		delete(q.paused, conv.ID)
		if !q.send(conv, text) {
			conv.Queued = append([]string{text}, conv.Queued...)
			q.paused[conv.ID] = true
			q.save()
		}
		return
	}
	if len(conv.Queued) == 0 || q.paused[conv.ID] {
		return
	}
	q.SendQueued(conv)
}

// removeAt returns a copy of items without the one at index.
func removeAt(items []string, index int) []string {
	out := make([]string, 0, len(items)-1)
	out = append(out, items[:index]...)
	out = append(out, items[index+1:]...)
	return out
}

// insertAt returns a copy of items with text at index.
func insertAt(items []string, index int, text string) []string {
	if index > len(items) {
		index = len(items)
	}
	out := make([]string, 0, len(items)+1)
	out = append(out, items[:index]...)
	out = append(out, text)
	out = append(out, items[index:]...)
	return out
}
