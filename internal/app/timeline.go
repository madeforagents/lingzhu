package app

import "lingzhu/internal/ui/viewmodel"

// Timeline styles: grouped folds a run of calls into one activity row, and separate lists reads and file changes on rows of their own.
const (
	timelineGrouped  = viewmodel.TimelineGrouped
	timelineSeparate = viewmodel.TimelineSeparate
)

// loadTimelineStyle reads how the timeline shows tool calls.
func (a *App) loadTimelineStyle() {
	if a.store == nil {
		return
	}
	style, err := a.store.LoadTimelineStyle()
	if err != nil {
		a.loadErr = a.text.ErrLoadSettings() + err.Error()
		return
	}
	if style == timelineSeparate {
		a.timelineStyle = timelineSeparate
	}
}

// setTimelineStyle shows tool calls the chosen way and remembers it.
func (a *App) setTimelineStyle(style string) {
	a.timelineStyle = style
	if a.store == nil {
		return
	}
	if err := a.store.SaveTimelineStyle(style); err != nil {
		a.settingsErr = a.text.ErrSaveSettings() + err.Error()
	}
	a.touch()
}
