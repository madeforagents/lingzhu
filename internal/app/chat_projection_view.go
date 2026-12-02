package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"
)

// rowsFor projects the chosen conversation into list rows in the timeline style the user chose.
func (a *App) rowsFor(conv *agent.Conversation) []viewmodel.Row {
	return a.view.rowsFor(conv, a.timelineStyle == viewmodel.TimelineSeparate)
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
