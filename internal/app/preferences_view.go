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
	notifications := ui.NewSignal(a.notifications)
	blocked := ui.NewSignal(a.notificationsBlocked)
	ui.Watch(a.view.preferencesRev.Get, func(_, _ uint64) {
		language.Set(a.language)
		timeline.Set(a.timelineStyle)
		notifications.Set(a.notifications)
		blocked.Set(a.notificationsBlocked)
	})
	searchName := a.searchProviderName
	if searchName == "" {
		searchName = searchAuto
	}
	search := ui.NewSignal(searchName)
	searchKey := ui.NewSignal(a.searchKeyFor(searchName))
	ui.Watch(search.Get, func(value, prev string) {
		if prev != "" && value != prev {
			a.setSearchProvider(value)
			searchKey.Set(a.searchKeyFor(value))
		}
	})
	views.PreferencesDialog(views.PreferencesProps{
		Open:                 a.view.preferencesOpen,
		Text:                 a.text,
		Language:             language,
		Timeline:             timeline,
		Notifications:        notifications,
		NotificationsBlocked: blocked,
		Grouped:              timelineGrouped,
		Separate:             timelineSeparate,
		OnLanguage:           a.setLanguage,
		OnTimeline:           a.setTimelineStyle,
		OnNotifications:      a.setNotifications,
		OnClose: func() {
			a.saveSearchKey(search.Peek(), searchKey.Peek())
			a.view.preferencesOpen.Set(false)
			a.touchScopes(scopePreferences)
		},
		Rev: a.view.preferencesRev,
		Rules: func() []views.SavedRuleEntry {
			a.view.preferencesRev.Get()
			rules := a.savedRulesSnapshot()
			out := make([]views.SavedRuleEntry, len(rules))
			for i, rule := range rules {
				out[i] = views.SavedRuleEntry{Action: rule.Action, Resource: rule.Resource}
			}
			return out
		},
		OnDeleteRule: a.deleteSavedRule,
		Search:       search,
		SearchKey:    searchKey,
	})
}
