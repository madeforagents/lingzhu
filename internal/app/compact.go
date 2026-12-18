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
		a.touchScopes(scopeSidebar)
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
		a.postEvent(compactDoneEvent{conv: conv, changed: changed})
	}()
}
