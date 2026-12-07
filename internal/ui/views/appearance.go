// Package views draws the app's dialogs from props, without importing the app package.
package views

import (
	"lingzhu/internal/ui/components"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// AppearanceProps is the appearance dialog's text and close action.
type AppearanceProps struct {
	Open        *ui.Signal[bool]
	Title       string
	Placeholder string
	CloseLabel  string
	OnClose     func()
}

// AppearanceDialog shows the appearance settings over the window.
func AppearanceDialog(props AppearanceProps) {
	ui.Dialog(props.Open, func(panel ui.Element) {
		panel.Style(s.Width(360), s.Gap(12))
		ui.Text(props.Title).Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Text(props.Placeholder).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.5))
		ui.Row().Style(s.Justify(s.End)).Children(func() {
			components.ContrastButton(props.CloseLabel, func() {
				props.Open.Set(false)
				if props.OnClose != nil {
					props.OnClose()
				}
			})
		})
	})
}
