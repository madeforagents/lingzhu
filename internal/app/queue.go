package app

import (
	"lingzhu/internal/assistant/agent"
)

// queue adds text to conv, sending it at once when the conversation is idle and holding it until the reply ends when it is not.
func (a *App) queue(conv *agent.Conversation, text string) bool {
	return a.queues.Enqueue(conv, text)
}

// sendQueued sends the first waiting prompt, keeping the user's draft.
func (a *App) sendQueued(conv *agent.Conversation) bool {
	return a.queues.SendQueued(conv)
}

// steerQueued sends one waiting prompt now, stopping a running reply first.
func (a *App) steerQueued(conv *agent.Conversation, index int) bool {
	return a.queues.Steer(conv, index)
}

// removeQueued drops one waiting prompt.
func (a *App) removeQueued(conv *agent.Conversation, index int) {
	a.queues.Remove(conv, index)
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

// finishTurn saves a finished reply and continues its queue; a test send reaches this from send.
func (a *App) finishTurn(conv *agent.Conversation, async bool) {
	a.update(func() {
		a.saveChats()
		if async {
			a.afterTurn(conv)
		}
	})
}
