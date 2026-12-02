package views

import (
	"strconv"

	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	"github.com/egoist/mygo/ui"
)

// ProviderEntry is one row of the provider list.
type ProviderEntry struct {
	ID        string
	Name      string
	Preset    provider.PresetID
	Connected bool
	Custom    bool
}

// SettingsForm is the editable values of the selected provider.
type SettingsForm struct {
	Name       *string
	BaseURL    *string
	ChatPath   *string
	ModelsPath *string
	Key        *string
	Advanced   *bool
}

// SettingsProps is the provider settings dialog's state, data and actions.
type SettingsProps struct {
	Open          *bool
	Text          locales.Messages
	Entries       []ProviderEntry
	SelectedID    string
	Preset        provider.PresetID
	Title         string
	Description   string
	KeyOptional   bool
	Form          SettingsForm
	Models        []provider.Model
	Loading       bool
	IsNew         bool
	ConfirmDelete bool
	Connected     bool
	Message       string
	OnSelect      func(string)
	OnAdd         func()
	OnConnect     func()
	OnDisconnect  func()
	OnDelete      func()
	OnToggleModel func(string, bool)
}

// SettingsDialog draws the provider and model settings over the window while open.
func SettingsDialog(c *ui.Context, props SettingsProps) {
	ui.Modal(c, props.Open, func() {
		t := c.Theme()
		ui.Column(c).Width(680).Height(520).Gap(12).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, props.Text.ProviderSettings()).FontSize(18).Bold().Grow(1)
				if ui.Button(c, props.Text.Close()).Clicked() {
					*props.Open = false
				}
			})
			ui.Row(c).Grow(1).Gap(16).AlignItems(ui.Stretch).Children(func() {
				providerList(c, props)
				ui.Scroll(c).Grow(1).PaddingEnd(18).Children(func() {
					providerDetail(c, props)
				})
			})
			if props.Message != "" {
				ui.Text(c, props.Message).
					FontSize(12).
					TextColor(t.Danger).
					LineHeight(1.5)
			}
		})
	})
}

// providerList draws the providers beside their details.
func providerList(c *ui.Context, props SettingsProps) {
	t := c.Theme()
	ui.Column(c).Width(190).Children(func() {
		ui.Scroll(c).Grow(1).Gap(2).Children(func() {
			for _, entry := range props.Entries {
				providerRow(c, props, entry)
			}
			if ui.Button(c, props.Text.AddProvider()).Margin(6, 0, 0, 0).Clicked() {
				props.OnAdd()
			}
			if props.Preset == provider.Custom && !props.IsNew && props.ConfirmDelete {
				ui.Text(c, props.Text.DeleteProviderHint()).
					FontSize(11).
					TextColor(t.Danger).
					LineHeight(1.4)
			}
		})
	})
}

// providerRow draws one provider in the list.
func providerRow(c *ui.Context, props SettingsProps, entry ProviderEntry) {
	t := c.Theme()
	row := ui.ButtonBase(c).
		FillWidth().
		Height(30).
		PaddingX(8).
		Gap(8).
		Radius(6).
		Label(entry.Name)
	if entry.ID == props.SelectedID {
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
		props.OnSelect(entry.ID)
	}
}

// providerDetail draws the selected provider's form. A built-in provider only asks for its key; a custom provider also names its endpoint.
func providerDetail(c *ui.Context, props SettingsProps) {
	f := props.Form
	t := c.Theme()
	custom := props.Preset == provider.Custom
	ui.Column(c).Gap(10).Children(func() {
		ui.Text(c, props.Title).FontSize(16).Bold()
		ui.Text(c, props.Description).
			FontSize(12).
			TextColor(t.TextMuted).
			LineHeight(1.5)

		if !props.Connected {
			if custom {
				ui.Field(c, props.Text.ProviderName(), func() {
					components.QuietTextInput(c, f.Name).Placeholder("").FillWidth()
				})
				ui.Field(c, props.Text.BaseURL(), func() {
					components.QuietTextInput(c, f.BaseURL).Placeholder("").FillWidth()
				})
			}

			hint := ""
			if props.KeyOptional {
				hint = props.Text.KeyOptionalHint()
			}
			field := ui.Field(c, props.Text.ApiKey(), func() {
				placeholder := "sk-…"
				if props.Preset == provider.OpenCodeGo {
					placeholder = "oc_sk_…"
				}
				components.QuietTextInput(c, f.Key).
					Password().
					Placeholder(placeholder).
					FillWidth()
			})
			if hint != "" {
				field.Description(hint)
			}

			if custom {
				ui.Collapsible(c, props.Text.Advanced(), f.Advanced, func() {
					ui.Field(c, props.Text.ChatPath(), func() {
						components.QuietTextInput(c, f.ChatPath).Placeholder("").FillWidth()
					})
					ui.Field(c, props.Text.ModelsPath(), func() {
						components.QuietTextInput(c, f.ModelsPath).Placeholder("").FillWidth()
					}).Description(props.Text.ModelsPathHint())
				})
			}
		}

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if props.Connected {
				if custom {
					label := props.Text.DeleteProvider()
					if props.ConfirmDelete {
						label = props.Text.ConfirmDelete()
					}
					if ui.Button(c, label).Clicked() {
						props.OnDelete()
					}
				} else if ui.Button(c, props.Text.Disconnect()).Clicked() {
					props.OnDisconnect()
				}
			} else {
				components.ContrastButton(c, props.Text.Connect(), props.OnConnect)
			}
			ui.Spacer(c)
			if props.Loading {
				ui.Text(c, props.Text.Loading()).FontSize(12).TextColor(t.TextMuted)
			}
		})

		if props.Connected {
			if len(props.Models) > 0 {
				ui.Text(c, props.Text.ModelsCount(strconv.Itoa(len(props.Models)))).
					FontSize(13).
					Bold().
					Margin(4, 0, 0, 0)
				ui.Column(c).Gap(8).Children(func() {
					for _, model := range props.Models {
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
								props.OnToggleModel(model.ID, !enabled)
							}
						})
					}
				})
			} else {
				ui.Text(c, props.Text.NoModelsConnected()).
					FontSize(12).
					TextColor(t.TextMuted)
			}
		}
	})
}
