package app

import (
	"lingzhu/internal/assistant/agent"
)

// queue adds text to conv, sending it at once when the conversation is idle and holding it until the reply ends when it is not.
func (a *App) queue(conv *agent.Conversation, text string) bool {
	ok := a.queues.Enqueue(conv, text)
	if ok {
		a.saveDraftText(conv)
		a.restoreQueueEditDraft(conv)
		a.touchScopes(scopeChat)
	}
	return ok
}

// editQueued takes a waiting prompt back into the composer, stashing the draft it replaces.
func (a *App) editQueued(conv *agent.Conversation, index int) bool {
	if index < 0 || index >= len(conv.Queued) {
		return false
	}
	text := conv.Queued[index]
	if !a.queues.Remove(conv, index) {
		return false
	}
	if a.queueEditStash == nil {
		a.queueEditStash = map[uint64]string{}
	}
	if _, held := a.queueEditStash[conv.ID]; !held {
		a.queueEditStash[conv.ID] = conv.Draft
	}
	a.setDraft(conv, text)
	a.saveDraftText(conv)
	a.touchScopes(scopeChat)
	return true
}

// restoreQueueEditDraft puts back a draft replaced by editing a queued prompt, once that prompt leaves the composer.
func (a *App) restoreQueueEditDraft(conv *agent.Conversation) {
	old, ok := a.queueEditStash[conv.ID]
	if !ok {
		return
	}
	delete(a.queueEditStash, conv.ID)
	if old != "" {
		a.setDraft(conv, old)
		a.saveDraftText(conv)
	}
}

// queueFirst adds text to the front of conv's queue, or sends it at once when the conversation is idle.
func (a *App) queueFirst(conv *agent.Conversation, text string) bool {
	ok := a.queues.EnqueueFirst(conv, text)
	if ok {
		a.saveDraftText(conv)
		a.restoreQueueEditDraft(conv)
		a.touchScopes(scopeChat)
	}
	return ok
}

// sendQueued sends the first waiting prompt, keeping the user's draft.
func (a *App) sendQueued(conv *agent.Conversation) bool {
	ok := a.queues.SendQueued(conv)
	if ok {
		a.saveDraftText(conv)
		a.touchScopes(scopeConversation | scopeSidebar)
	}
	return ok
}

// steerQueued sends one waiting prompt now, stopping a running reply first.
func (a *App) steerQueued(conv *agent.Conversation, index int) bool {
	ok := a.queues.Steer(conv, index)
	if ok {
		a.saveDraftText(conv)
		a.touchScopes(scopeConversation | scopeSidebar)
	}
	return ok
}

// removeQueued drops one waiting prompt.
func (a *App) removeQueued(conv *agent.Conversation, index int) {
	if a.queues.Remove(conv, index) {
		a.touchScopes(scopeChat)
	}
}

// moveQueued swaps a waiting prompt with a neighbor.
func (a *App) moveQueued(conv *agent.Conversation, index, delta int) {
	if a.queues.Move(conv, index, delta) {
		a.touchScopes(scopeChat)
	}
}

// undoQueued restores the last removed waiting prompt.
func (a *App) undoQueued(conv *agent.Conversation) bool {
	if !a.queues.Undo(conv) {
		return false
	}
	a.touchScopes(scopeChat)
	return true
}

// canUndoQueued reports whether a removed prompt waits to be restored.
func (a *App) canUndoQueued(conv *agent.Conversation) bool {
	return a.queues.CanUndo(conv)
}

// queuePaused reports whether a conversation's queue waits for the user.
func (a *App) queuePaused(conv *agent.Conversation) bool {
	return a.queues.Paused(conv)
}

// pauseQueue holds queued prompts after the user stops a reply.
func (a *App) pauseQueue(conv *agent.Conversation) {
	a.queues.PauseHeld(conv)
}

// afterTurn sends a steered prompt or the next queued one once a reply has ended.
func (a *App) afterTurn(conv *agent.Conversation) {
	a.queues.AfterTurn(conv)
}
