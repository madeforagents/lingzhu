// Package views draws the app's dialogs from props, without importing the app package.
package views

import (
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// AppearanceProps is the appearance dialog's theme choice and close action.
type AppearanceProps struct {
	Open       *ui.Signal[bool]
	Text       locales.Messages
	Theme      *ui.Signal[string]
	ThemeNames []string
	OnTheme    func(string)
	OnClose    func()
}

// AppearanceDialog shows the appearance settings over the window.
func AppearanceDialog(props AppearanceProps) {
	ui.Watch(props.Theme.Get, func(value, prev string) {
		if value != prev && props.OnTheme != nil {
			props.OnTheme(value)
		}
	})
	ui.Dialog(props.Open, func(panel ui.Element) {
		panel.Style(s.Width(360), s.Gap(12))
		ui.Text(props.Text.Appearance()).Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Field(props.Text.AppearanceTheme(), func() {
			ui.RadioGroup(func() {
				for _, name := range props.ThemeNames {
					ui.Radio(props.Theme, name, themeLabel(props.Text, name))
				}
			}).Style(s.Direction(s.Horizontal), s.Gap(16))
		})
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

// themeLabel names a theme for its radio.
func themeLabel(text locales.Messages, name string) string {
	switch name {
	case "slate":
		return text.ThemeSlate()
	case "sepia":
		return text.ThemeSepia()
	default:
		return text.ThemeDefault()
	}
}
