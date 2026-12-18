package app

import (
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/ui/views"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// captureTimelinePlace saves where the current conversation's timeline was being read, as switching away or closing does.
func (a *App) captureTimelinePlace() {
	conv := a.current()
	list := a.view.chatList
	if conv == nil || list == nil {
		return
	}
	rows := a.rowsFor(conv)
	first, _ := list.Visible()
	if first >= 0 && first < len(rows) {
		a.rememberTimelinePlace(conv.ID, views.RowIdentity(rows[first]))
	}
}

// openFind shows the current conversation's find bar.
func (a *App) openFind() {
	if a.current() != nil {
		a.view.findOpen.Set(true)
	}
}

// jumpMessage scrolls to the previous or next user prompt in the current timeline.
func (a *App) jumpMessage(delta int) {
	conv := a.current()
	list := a.view.chatList
	if conv == nil || delta == 0 || list == nil || !list.Valid() {
		return
	}
	rows := a.rowsFor(conv)
	first, last := list.Visible()
	if delta < 0 {
		for i := min(first, len(rows)) - 1; i >= 0; i-- {
			if isUserPromptRow(rows[i]) {
				list.ScrollTo(i, s.Start, ui.Smooth)
				return
			}
		}
		return
	}
	for i := max(last, first+1); i < len(rows); i++ {
		if isUserPromptRow(rows[i]) {
			list.ScrollTo(i, s.Start, ui.Smooth)
			return
		}
	}
}

// isUserPromptRow reports whether row is one of the user's own prompts.
func isUserPromptRow(row viewmodel.Row) bool {
	return row.Kind == viewmodel.RowMessage && row.Message != nil && row.Message.Role == viewmodel.RoleUser
}
