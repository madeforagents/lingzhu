package views

import (
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	"github.com/egoist/mygo/ui"
)

// PreferencesProps is the preferences dialog's state and actions.
type PreferencesProps struct {
	Open       *bool
	Text       locales.Messages
	Language   *string
	Timeline   *string
	Grouped    string
	Separate   string
	OnLanguage func(string)
	OnTimeline func(string)
	OnClose    func()
}

// PreferencesDialog draws the app's preferences over the window while open.
func PreferencesDialog(c *ui.Context, props PreferencesProps) {
	ui.Modal(c, props.Open, func() {
		t := c.Theme()
		ui.Column(c).Width(400).Gap(12).Children(func() {
			ui.Text(c, props.Text.Preferences()).FontSize(18).Bold()
			ui.Text(c, props.Text.PreferencesLanguageHint()).
				FontSize(12).
				TextColor(t.TextMuted).
				LineHeight(1.5)
			ui.Field(c, props.Text.PreferencesLanguage(), func() {
				ui.RadioGroup(c, func() {
					if ui.Radio(c, props.Language, "zh-Hans", props.Text.LanguageChinese()).Changed() {
						props.OnLanguage("zh-Hans")
					}
					if ui.Radio(c, props.Language, "en", props.Text.LanguageEnglish()).Changed() {
						props.OnLanguage("en")
					}
				}).Row().Gap(16)
			})
			ui.Field(c, props.Text.PreferencesTimeline(), func() {
				ui.RadioGroup(c, func() {
					if ui.Radio(c, props.Timeline, props.Grouped, props.Text.TimelineGrouped()).Changed() {
						props.OnTimeline(props.Grouped)
					}
					if ui.Radio(c, props.Timeline, props.Separate, props.Text.TimelineSeparate()).Changed() {
						props.OnTimeline(props.Separate)
					}
				}).Row().Gap(16)
			})
			ui.Text(c, props.Text.PreferencesTimelineHint()).
				FontSize(11).
				TextColor(t.TextMuted).
				LineHeight(1.5)
			ui.Row(c).Justify(ui.End).Children(func() {
				components.ContrastButton(c, props.Text.Close(), func() {
					*props.Open = false
					if props.OnClose != nil {
						props.OnClose()
					}
				})
			})
		})
	})
}
