package app

import (
	"lingzhu/internal/components"

	"github.com/egoist/mygo/ui"
)

// settingsDialog draws the model settings over the window while open.
func (a *App) settingsDialog(c *ui.Context) {
	ui.Modal(c, &a.view.settingsOpen, func() {
		t := c.Theme()
		ui.Column(c).Width(400).Gap(12).Children(func() {
			ui.Text(c, a.text.ModelSettings()).FontSize(18).Bold()
			ui.Text(c, a.text.ModelDescription()).
				FontSize(12).
				TextColor(t.TextMuted).
				LineHeight(1.5)
			ui.Field(c, a.text.BaseURL(), func() {
				ui.TextInput(c, &a.view.form.baseURL).
					Placeholder("https://api.deepseek.com/v1").
					FillWidth().
					AutoFocus()
			})
			ui.Field(c, a.text.Model(), func() {
				ui.TextInput(c, &a.view.form.model).
					Placeholder("deepseek-chat").
					FillWidth()
			})
			hint := a.text.KeyHint()
			if a.view.form.keySet {
				hint = a.text.KeySavedHint()
			}
			ui.Field(c, a.text.ApiKey(), func() {
				ui.TextInput(c, &a.view.form.key).
					Password().
					Placeholder("sk-…").
					FillWidth()
			}).Description(hint)
			if msg := a.settingsMessage(); msg != "" {
				ui.Text(c, msg).
					FontSize(12).
					TextColor(t.Danger).
					LineHeight(1.5)
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if a.view.form.keySet {
					if ui.Button(c, a.text.ClearKey()).Clicked() {
						a.clearAPIKey()
					}
				}
				ui.Spacer(c)
				if ui.Button(c, a.text.Cancel()).Clicked() {
					a.view.settingsOpen = false
				}
				components.ContrastButton(c, a.text.Save(), a.saveSettings)
			})
		})
	})
}
