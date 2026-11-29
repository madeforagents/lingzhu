package app

import (
	"strconv"

	"lingzhu/internal/components"
	"lingzhu/internal/provider"

	"github.com/egoist/mygo/ui"
)

// settingsDialog draws the provider and model settings over the window
// while open.
func (a *App) settingsDialog(c *ui.Context) {
	ui.Modal(c, &a.view.settingsOpen, func() {
		t := c.Theme()
		ui.Column(c).Width(680).Height(520).Gap(12).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.text.ProviderSettings()).FontSize(18).Bold().Grow(1)
				if ui.Button(c, a.text.Close()).Clicked() {
					a.view.settingsOpen = false
				}
			})
			ui.Row(c).Grow(1).Gap(16).AlignItems(ui.Stretch).Children(func() {
				a.providerList(c)
				ui.Scroll(c).Grow(1).PaddingEnd(18).Children(func() {
					a.providerDetail(c)
				})
			})
			if msg := a.providerMessage(); msg != "" {
				ui.Text(c, msg).
					FontSize(12).
					TextColor(t.Danger).
					LineHeight(1.5)
			}
		})
	})
}

// providerList draws the providers beside their details.
func (a *App) providerList(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(190).Children(func() {
		ui.Scroll(c).Grow(1).Gap(2).Children(func() {
			for _, entry := range a.providerEntries() {
				a.providerRow(c, entry)
			}
			if ui.Button(c, a.text.AddProvider()).Margin(6, 0, 0, 0).Clicked() {
				a.beginAddProvider()
			}
			if a.view.form.preset == provider.Custom && !a.view.form.isNew && a.view.form.confirmDelete {
				ui.Text(c, a.text.DeleteProviderHint()).
					FontSize(11).
					TextColor(t.Danger).
					LineHeight(1.4)
			}
		})
	})
}

// providerRow draws one provider in the list.
func (a *App) providerRow(c *ui.Context, entry providerEntry) {
	t := c.Theme()
	row := ui.ButtonBase(c).
		FillWidth().
		Height(30).
		PaddingX(8).
		Gap(8).
		Radius(6).
		Label(entry.Name)
	if entry.ID == a.view.form.id {
		row.Background(t.Surface)
	}
	row.Children(func() {
		dot := t.Text.Alpha(0.25)
		if entry.Connected {
			dot = t.Success
		}
		ui.Box(c).Size(6, 6).Background(dot).Radius(3).AccessHidden(true)
		ui.Text(c, entry.Name).
			FontSize(13).
			TextColor(t.Text).
			MaxLines(1).
			Grow(1)
	})
	if row.Clicked() {
		a.selectProvider(entry.ID)
	}
}

// providerDetail draws the selected provider's form. A built-in provider
// only asks for its key; a custom provider also names its endpoint.
func (a *App) providerDetail(c *ui.Context) {
	f := &a.view.form
	t := c.Theme()
	custom := f.preset == provider.Custom
	connected := a.providerConnected()
	ui.Column(c).Gap(10).Children(func() {
		ui.Text(c, a.providerTitle()).FontSize(16).Bold()
		ui.Text(c, a.providerDescription()).
			FontSize(12).
			TextColor(t.TextMuted).
			LineHeight(1.5)

		if !connected {
			if custom {
				ui.Field(c, a.text.ProviderName(), func() {
					components.QuietTextInput(c, &f.name).Placeholder("").FillWidth()
				})
				ui.Field(c, a.text.BaseURL(), func() {
					components.QuietTextInput(c, &f.baseURL).Placeholder("").FillWidth()
				})
			}

			hint := ""
			if !a.providerPreset().KeyRequired {
				hint = a.text.KeyOptionalHint()
			}
			field := ui.Field(c, a.text.ApiKey(), func() {
				placeholder := "sk-…"
				if f.preset == provider.OpenCodeGo {
					placeholder = "oc_sk_…"
				}
				components.QuietTextInput(c, &f.key).
					Password().
					Placeholder(placeholder).
					FillWidth()
			})
			if hint != "" {
				field.Description(hint)
			}

			if custom {
				ui.Collapsible(c, a.text.Advanced(), &a.view.advanced, func() {
					ui.Field(c, a.text.ChatPath(), func() {
						components.QuietTextInput(c, &f.chatPath).Placeholder("").FillWidth()
					})
					ui.Field(c, a.text.ModelsPath(), func() {
						components.QuietTextInput(c, &f.modelsPath).Placeholder("").FillWidth()
					}).Description(a.text.ModelsPathHint())
				})
			}
		}

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if connected {
				if custom {
					label := a.text.DeleteProvider()
					if f.confirmDelete {
						label = a.text.ConfirmDelete()
					}
					if ui.Button(c, label).Clicked() {
						a.deleteCustomProvider()
					}
				} else if ui.Button(c, a.text.Disconnect()).Clicked() {
					a.disconnectProvider()
				}
			} else {
				components.ContrastButton(c, a.text.Connect(), a.connectProvider)
			}
			ui.Spacer(c)
			if f.loading {
				ui.Text(c, a.text.Loading()).FontSize(12).TextColor(t.TextMuted)
			}
		})

		if connected {
			if len(f.models) > 0 {
				ui.Text(c, a.text.ModelsCount(strconv.Itoa(len(f.models)))).
					FontSize(13).
					Bold().
					Margin(4, 0, 0, 0)
				ui.Column(c).Gap(8).Children(func() {
					for _, model := range f.models {
						name := model.Name
						if name == "" {
							name = model.ID
						}
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Gap(2).Grow(1).Children(func() {
								ui.Text(c, name).FontSize(13).MaxLines(1)
								if model.ID != name {
									ui.Text(c, model.ID).
										FontSize(11).
										TextColor(t.TextMuted).
										MaxLines(1)
								}
							})
							enabled := !model.Disabled
							if ui.Switch(c, &enabled).Label(name).Changed() {
								a.setModelDisabled(model.ID, !enabled)
							}
						})
					}
				})
			} else {
				ui.Text(c, a.text.NoModelsConnected()).
					FontSize(12).
					TextColor(t.TextMuted)
			}
		}

	})
}

// providerTitle names the selected provider.
func (a *App) providerTitle() string {
	if a.view.form.isNew {
		return a.text.AddProvider()
	}
	if a.view.form.name != "" {
		return a.view.form.name
	}
	return a.providerPreset().Name
}

// providerDescription names what the selected provider offers, in the
// style of opencode's provider notes.
func (a *App) providerDescription() string {
	switch a.view.form.preset {
	case provider.OpenAI:
		return a.text.OpenAIDescription()
	case provider.DeepSeek:
		return a.text.DeepSeekDescription()
	case provider.OpenCodeGo:
		return a.text.OpenCodeGoDescription()
	default:
		return a.text.CustomProviderDescription()
	}
}
