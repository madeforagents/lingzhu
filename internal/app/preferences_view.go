package app

import (
	"lingzhu/internal/components"

	"github.com/egoist/mygo/ui"
)

// openPreferences shows the app's preferences.
func (a *App) openPreferences() {
	a.view.preferencesOpen = true
}

// preferencesDialog draws the app's preferences over the window while open.
func (a *App) preferencesDialog(c *ui.Context) {
	ui.Modal(c, &a.view.preferencesOpen, func() {
		t := c.Theme()
		ui.Column(c).Width(400).Gap(12).Children(func() {
			ui.Text(c, a.text.Preferences()).FontSize(18).Bold()
			ui.Text(c, a.text.PreferencesLanguageHint()).
				FontSize(12).
				TextColor(t.TextMuted).
				LineHeight(1.5)
			ui.Field(c, a.text.PreferencesLanguage(), func() {
				ui.RadioGroup(c, func() {
					if ui.Radio(c, &a.view.language, "zh-Hans", a.text.LanguageChinese()).Changed() {
						a.setLanguage("zh-Hans")
					}
					if ui.Radio(c, &a.view.language, "en", a.text.LanguageEnglish()).Changed() {
						a.setLanguage("en")
					}
				}).Row().Gap(16)
			})
			ui.Field(c, a.text.PreferencesTimeline(), func() {
				ui.RadioGroup(c, func() {
					if ui.Radio(c, &a.timelineStyle, timelineGrouped, a.text.TimelineGrouped()).Changed() {
						a.setTimelineStyle(timelineGrouped)
					}
					if ui.Radio(c, &a.timelineStyle, timelineSeparate, a.text.TimelineSeparate()).Changed() {
						a.setTimelineStyle(timelineSeparate)
					}
				}).Row().Gap(16)
			})
			ui.Text(c, a.text.PreferencesTimelineHint()).
				FontSize(11).
				TextColor(t.TextMuted).
				LineHeight(1.5)
			ui.Row(c).Justify(ui.End).Children(func() {
				components.ContrastButton(c, a.text.Close(), func() {
					a.view.preferencesOpen = false
				})
			})
		})
	})
}
