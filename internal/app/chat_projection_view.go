package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"
)

// rowsFor projects the chosen conversation into list rows in the timeline style the user chose.
func (a *App) rowsFor(conv *agent.Conversation) []viewmodel.Row {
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

// rowsFor projects conv's messages into list rows, reusing the last projection while their shape has not changed.
func (v *viewState) rowsFor(conv *agent.Conversation, separate bool) []viewmodel.Row {
	signature := viewmodel.Signature(conv, separate)
	if cached, ok := v.rows[conv.ID]; ok && cached.signature == signature {
		return cached.rows
	}
	rows := viewmodel.Rows(conv, separate)
	v.rows[conv.ID] = &rowsCache{signature: signature, rows: rows}
	return rows
}
