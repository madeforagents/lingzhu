package views

import (
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PreferencesProps is the preferences dialog's state and actions.
type PreferencesProps struct {
	Open       *ui.Signal[bool]
	Text       locales.Messages
	Language   *ui.Signal[string]
	Timeline   *ui.Signal[string]
	Grouped    string
	Separate   string
	OnLanguage func(string)
	OnTimeline func(string)
	OnClose    func()
}

// PreferencesDialog draws the app's preferences over the window while open.
func PreferencesDialog(props PreferencesProps) {
	ui.Watch(props.Language.Get, func(value, prev string) {
		if prev != "" && value != prev && props.OnLanguage != nil {
			props.OnLanguage(value)
		}
	})
	ui.Watch(props.Timeline.Get, func(value, prev string) {
		if prev != "" && value != prev && props.OnTimeline != nil {
			props.OnTimeline(value)
		}
	})
	ui.Dialog(props.Open, func(panel ui.Element) {
		panel.Style(s.Width(400), s.Gap(12))
		ui.Text(props.Text.Preferences()).Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Text(props.Text.PreferencesLanguageHint()).
			Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.5))
		ui.Field(props.Text.PreferencesLanguage(), func() {
			ui.RadioGroup(func() {
				ui.Radio(props.Language, "zh-Hans", props.Text.LanguageChinese())
				ui.Radio(props.Language, "en", props.Text.LanguageEnglish())
			}).Style(s.Direction(s.Horizontal), s.Gap(16))
		})
		ui.Field(props.Text.PreferencesTimeline(), func() {
			ui.RadioGroup(func() {
				ui.Radio(props.Timeline, props.Grouped, props.Text.TimelineGrouped())
				ui.Radio(props.Timeline, props.Separate, props.Text.TimelineSeparate())
			}).Style(s.Direction(s.Horizontal), s.Gap(16))
		})
		ui.Text(props.Text.PreferencesTimelineHint()).
			Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.5))
		ui.Row().Style(s.Justify(s.End)).Children(func() {
			components.ContrastButton(props.Text.Close(), func() {
				props.Open.Set(false)
				if props.OnClose != nil {
					props.OnClose()
				}
			})
		})
	})
}
