package app

import (
	"lingzhu/internal/components"

	"github.com/egoist/mygo/ui"
)

// appearanceDialog shows the appearance settings over the window. Its
// options are not built yet; the dialog names them as coming.
func (a *App) appearanceDialog(c *ui.Context) {
	ui.Modal(c, &a.view.appearanceOpen, func() {
		t := c.Theme()
		ui.Column(c).Width(360).Gap(12).Children(func() {
			ui.Text(c, a.text.Appearance()).FontSize(18).Bold()
			ui.Text(c, a.text.AppearancePlaceholder()).
				FontSize(12).
				TextColor(t.TextMuted).
				LineHeight(1.5)
			ui.Row(c).Justify(ui.End).Children(func() {
				components.ContrastButton(c, a.text.Close(), func() {
					a.view.appearanceOpen = false
				})
			})
		})
	})
}
