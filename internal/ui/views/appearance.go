// Package views draws the app's dialogs from props, without importing the app package.
package views

import (
	"lingzhu/internal/ui/components"

	"github.com/egoist/mygo/ui"
)

// AppearanceProps is the appearance dialog's text and close action.
type AppearanceProps struct {
	Open        *bool
	Title       string
	Placeholder string
	CloseLabel  string
	OnClose     func()
}

// AppearanceDialog shows the appearance settings over the window.
func AppearanceDialog(c *ui.Context, props AppearanceProps) {
	ui.Modal(c, props.Open, func() {
		t := c.Theme()
		ui.Column(c).Width(360).Gap(12).Children(func() {
			ui.Text(c, props.Title).FontSize(18).Bold()
			ui.Text(c, props.Placeholder).
				FontSize(12).
				TextColor(t.TextMuted).
				LineHeight(1.5)
			ui.Row(c).Justify(ui.End).Children(func() {
				components.ContrastButton(c, props.CloseLabel, func() {
					*props.Open = false
					if props.OnClose != nil {
						props.OnClose()
					}
				})
			})
		})
	})
}
