package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"
)

// rowsFor projects the chosen conversation into list rows, counting the messages it shows.
func (a *App) rowsFor(conv *agent.Conversation) []viewmodel.Row {
	a.view.noteArrivals(conv)
	return a.view.rowsFor(conv.View(), a.timelineStyle == viewmodel.TimelineSeparate)
}

// turnView projects the conversation and its waiting dialogs into the timeline's current phase.
func (a *App) turnView(conv *agent.Conversation) viewmodel.TurnView {
	signals := viewmodel.TurnSignals{}
	if prompt := a.permission.Current(); prompt != nil && prompt.convID == conv.ID {
		signals.WaitingApproval = true
	}
	if prompt := a.question.Current(); prompt != nil && prompt.convID == conv.ID {
		signals.WaitingAnswer = true
	}
	signals.Stopping = conv.Stopping()
	return viewmodel.DeriveTurnView(conv.View(), signals)
}

// costLabel prices the conversation from its current view.
func (a *App) costLabel(conv *agent.Conversation) string {
	return viewmodel.TotalCostLabel(conv.View())
}

// contextTokens reads the last request size from the conversation's current view.
func (a *App) contextTokens(conv *agent.Conversation) int {
	return conv.View().ContextTokens
}

// compactionSummary reads the summary from the conversation's current view.
func (a *App) compactionSummary(conv *agent.Conversation) string {
	return conv.View().Summary
}

// emptyConversation reports whether the conversation still has its welcome draft.
func (a *App) emptyConversation(conv *agent.Conversation) bool {
	view := conv.View()
	return view.Temporary && len(view.Messages) == 0
}

// syncTimeline refreshes the chosen conversation's projection and wakes only the messages whose content changed.
func (a *App) syncTimeline() (content, structural bool) {
	conv := a.current()
	if conv == nil {
		return false, false
	}
	cache := a.view.projectionFor(conv.ID)
	_, changed, rebuilt := cache.projection.Update(conv.View(), a.timelineStyle == viewmodel.TimelineSeparate)
	a.view.noteArrivals(conv)
	for _, id := range changed {
		bumpSignal(a.view.messageRev(conv.ID, id))
	}
	return len(changed) > 0 || rebuilt, rebuilt
}

// projectionFor returns a conversation's timeline projection, making one on first use.
func (v *viewState) projectionFor(id uint64) *rowsCache {
	cache := v.rows[id]
	if cache == nil {
		cache = &rowsCache{}
		v.rows[id] = cache
	}
	return cache
}

// rowsFor projects conv's messages into list rows, updating its incremental projection.
func (v *viewState) rowsFor(conv *agent.Conversation, separate bool) []viewmodel.Row {
	rows, _, _ := v.projectionFor(conv.ID).projection.Update(conv, separate)
	return rows
}
