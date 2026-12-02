package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"
)

// rowsFor projects the chosen conversation into list rows in the timeline style the user chose.
func (a *App) rowsFor(conv *agent.Conversation) []present.Row {
	return a.view.rowsFor(conv, a.timelineStyle == present.TimelineSeparate)
}

// rowsFor projects conv's messages into list rows, reusing the last projection while their shape has not changed.
func (v *viewState) rowsFor(conv *agent.Conversation, separate bool) []present.Row {
	signature := present.Signature(conv, separate)
	if cached, ok := v.rows[conv.ID]; ok && cached.signature == signature {
		return cached.rows
	}
	rows := present.Rows(conv, separate)
	v.rows[conv.ID] = &rowsCache{signature: signature, rows: rows}
	return rows
}
