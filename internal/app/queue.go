package app

import (
	"strings"

	"lingzhu/internal/agent"
)

// queue adds text to conv, sending it at once when the conversation is idle and holding it until the reply ends when it is not.
func (a *App) queue(conv *agent.Conversation, text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	if !conv.Busy() {
		return a.send(conv, text)
	}
	conv.Queued = append(conv.Queued, text)
	conv.Draft = ""
	delete(a.pausedQueues, conv.ID)
	a.saveChats()
	return true
}

// sendQueued sends the first waiting prompt, keeping the user's draft, and reports whether one went.
func (a *App) sendQueued(conv *agent.Conversation) bool {
	if len(conv.Queued) == 0 || conv.Busy() {
		return false
	}
	text := conv.Queued[0]
	draft := conv.Draft
	conv.Queued = conv.Queued[1:]
	if !a.send(conv, text) {
		conv.Queued = append([]string{text}, conv.Queued...)
		conv.Draft = draft
		a.pausedQueues[conv.ID] = true
		a.saveChats()
		return false
	}
	conv.Draft = draft
	delete(a.pausedQueues, conv.ID)
	a.saveChats()
	return true
}

// steerQueued sends one waiting prompt now: an idle conversation sends it at once, and a running one stops first, then sends it before the rest.
func (a *App) steerQueued(conv *agent.Conversation, index int) bool {
	if index < 0 || index >= len(conv.Queued) {
		return false
	}
	text := conv.Queued[index]
	conv.Queued = removeQueuedAt(conv.Queued, index)
	if !conv.Busy() {
		if !a.send(conv, text) {
			conv.Queued = insertQueuedAt(conv.Queued, index, text)
			a.saveChats()
			return false
		}
		a.saveChats()
		return true
	}
	if previous := a.steerQueues[conv.ID]; previous != "" {
		conv.Queued = append([]string{previous}, conv.Queued...)
	}
	a.steerQueues[conv.ID] = text
	a.pausedQueues[conv.ID] = true
	conv.Stop()
	a.saveChats()
	return true
}

// removeQueued drops one waiting prompt.
func (a *App) removeQueued(conv *agent.Conversation, index int) {
	if index < 0 || index >= len(conv.Queued) {
		return
	}
	conv.Queued = removeQueuedAt(conv.Queued, index)
	if len(conv.Queued) == 0 {
		delete(a.pausedQueues, conv.ID)
	}
	a.saveChats()
}

// removeQueuedAt returns a copy of items without the one at index.
func removeQueuedAt(items []string, index int) []string {
	out := make([]string, 0, len(items)-1)
	out = append(out, items[:index]...)
	out = append(out, items[index+1:]...)
	return out
}

// insertQueuedAt returns a copy of items with text at index.
func insertQueuedAt(items []string, index int, text string) []string {
	if index > len(items) {
		index = len(items)
	}
	out := make([]string, 0, len(items)+1)
	out = append(out, items[:index]...)
	out = append(out, text)
	out = append(out, items[index:]...)
	return out
}

// queuePaused reports whether a conversation's queue waits for the user.
func (a *App) queuePaused(conv *agent.Conversation) bool {
	return a.pausedQueues[conv.ID]
}

// pauseQueue holds queued prompts after the user stops a reply. A steer waiting for the old reply goes back to the front of the queue.
func (a *App) pauseQueue(conv *agent.Conversation) {
	if text, ok := a.steerQueues[conv.ID]; ok {
		delete(a.steerQueues, conv.ID)
		conv.Queued = append([]string{text}, conv.Queued...)
	}
	if len(conv.Queued) > 0 {
		a.pausedQueues[conv.ID] = true
	}
}

// afterTurn sends a steered prompt or the next queued one once a reply has ended, unless the queue was paused or its conversation is gone.
func (a *App) afterTurn(conv *agent.Conversation) {
	if a.closed || conv.Closed || conv.Busy() || a.conversation(conv.ID) != conv {
		return
	}
	if notices := a.pendingNotices[conv.ID]; len(notices) > 0 {
		notice := notices[0]
		if len(notices) == 1 {
			delete(a.pendingNotices, conv.ID)
		} else {
			a.pendingNotices[conv.ID] = notices[1:]
		}
		if !a.wake(conv, notice.text, notice.card) {
			a.pendingNotices[conv.ID] = append([]pendingNotice{notice}, a.pendingNotices[conv.ID]...)
		}
		return
	}
	if text, ok := a.steerQueues[conv.ID]; ok {
		delete(a.steerQueues, conv.ID)
		delete(a.pausedQueues, conv.ID)
		if !a.send(conv, text) {
			conv.Queued = append([]string{text}, conv.Queued...)
			a.pausedQueues[conv.ID] = true
			a.saveChats()
		}
		return
	}
	if len(conv.Queued) == 0 || a.queuePaused(conv) {
		return
	}
	a.sendQueued(conv)
}

// finishTurn saves a finished reply and continues its queue; a test send reaches this from send.
func (a *App) finishTurn(conv *agent.Conversation, async bool) {
	a.update(func() {
		a.saveChats()
		if async {
			a.afterTurn(conv)
		}
	})
}
