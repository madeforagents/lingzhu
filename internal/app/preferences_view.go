package app

import (
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// openPreferences shows the app's preferences.
func (a *App) openPreferences() {
	a.view.preferencesOpen = true
}

// preferencesDialog draws the app's preferences over the window while open.
func (a *App) preferencesDialog(c *ui.Context) {
	language := a.language
	timeline := a.timelineStyle
	views.PreferencesDialog(c, views.PreferencesProps{
		Open:       &a.view.preferencesOpen,
		Text:       a.text,
		Language:   &language,
		Timeline:   &timeline,
		Grouped:    timelineGrouped,
		Separate:   timelineSeparate,
		OnLanguage: a.setLanguage,
		OnTimeline: a.setTimelineStyle,
		OnClose:    func() { a.view.preferencesOpen = false },
	})
}
