package app

import (
	"context"
	"time"

	"lingzhu/internal/assistant/agent"
)

// compactNow summarizes conv's older history on demand, off the UI thread.
func (a *App) compactNow(conv *agent.Conversation) {
	if conv.Busy() {
		a.chatErr = a.text.CompactBusy()
		a.touch()
		return
	}
	if a.modelFor(conv) == nil {
		a.openModelPicker(conv)
		return
	}
	opts := a.sendOptions(conv, a.postFor())
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		changed := conv.CompactNow(ctx, opts)
		a.update(func() {
			if a.closed || a.conversation(conv.ID) != conv {
				return
			}
			if !changed {
				a.chatErr = a.text.CompactNothing()
			}
			a.saveChats()
			a.touch()
		})
	}()
}
