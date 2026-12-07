package app

import (
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// openPreferences shows the app's preferences.
func (a *App) openPreferences() {
	a.view.preferencesOpen.Set(true)
}

// preferencesDialog draws the app's preferences over the window while open.
func (a *App) preferencesDialog() {
	language := ui.NewSignal(a.language)
	timeline := ui.NewSignal(a.timelineStyle)
	ui.Watch(a.view.rev.Get, func(_, _ uint64) {
		language.Set(a.language)
		timeline.Set(a.timelineStyle)
	})
	views.PreferencesDialog(views.PreferencesProps{
		Open:       a.view.preferencesOpen,
		Text:       a.text,
		Language:   language,
		Timeline:   timeline,
		Grouped:    timelineGrouped,
		Separate:   timelineSeparate,
		OnLanguage: a.setLanguage,
		OnTimeline: a.setTimelineStyle,
		OnClose:    func() { a.view.preferencesOpen.Set(false) },
	})
}
