package app

import (
	"lingzhu/internal/assistant/agent"
)

// queue adds text to conv, sending it at once when the conversation is idle and holding it until the reply ends when it is not.
func (a *App) queue(conv *agent.Conversation, text string) bool {
	ok := a.queues.Enqueue(conv, text)
	if ok {
		a.saveDraftText(conv)
		a.touch()
	}
	return ok
}

// queueFirst adds text to the front of conv's queue, or sends it at once when the conversation is idle.
func (a *App) queueFirst(conv *agent.Conversation, text string) bool {
	ok := a.queues.EnqueueFirst(conv, text)
	if ok {
		a.saveDraftText(conv)
		a.touch()
	}
	return ok
}

// sendQueued sends the first waiting prompt, keeping the user's draft.
func (a *App) sendQueued(conv *agent.Conversation) bool {
	ok := a.queues.SendQueued(conv)
	if ok {
		a.saveDraftText(conv)
		a.touch()
	}
	return ok
}

// steerQueued sends one waiting prompt now, stopping a running reply first.
func (a *App) steerQueued(conv *agent.Conversation, index int) bool {
	ok := a.queues.Steer(conv, index)
	if ok {
		a.saveDraftText(conv)
		a.touch()
	}
	return ok
}

// removeQueued drops one waiting prompt.
func (a *App) removeQueued(conv *agent.Conversation, index int) {
	if a.queues.Remove(conv, index) {
		a.touch()
	}
}

// moveQueued swaps a waiting prompt with a neighbor.
func (a *App) moveQueued(conv *agent.Conversation, index, delta int) {
	if a.queues.Move(conv, index, delta) {
		a.touch()
	}
}

// undoQueued restores the last removed waiting prompt.
func (a *App) undoQueued(conv *agent.Conversation) bool {
	if !a.queues.Undo(conv) {
		return false
	}
	a.touch()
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
