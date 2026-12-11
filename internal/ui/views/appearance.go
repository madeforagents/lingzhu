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
	close := func() {
		props.Open.Set(false)
		if props.OnClose != nil {
			props.OnClose()
		}
	}
	ui.Dialog(props.Open, func(panel ui.Element) {
		components.Dialog(panel, 400, false)
		components.DialogHeader(props.Text.Appearance(), props.Text.Close(), close)
		ui.Field(props.Text.AppearanceTheme(), func() {
			ui.RadioGroup(func() {
				for _, name := range props.ThemeNames {
					ui.Radio(props.Theme, name, themeLabel(props.Text, name))
				}
			}).Style(s.Direction(s.Horizontal), s.Gap(16))
		})
		ui.Row().Style(s.Justify(s.End)).Children(func() {
			components.ContrastButton(props.Text.Close(), close)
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
