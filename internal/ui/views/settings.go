package views

import (
	"strconv"

	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ProviderEntry is one row of the provider list.
type ProviderEntry struct {
	ID        string
	Name      string
	Preset    viewmodel.PresetID
	Connected bool
	Custom    bool
}

// SettingsForm is the editable values of the selected provider.
type SettingsForm struct {
	Name       *ui.Signal[string]
	BaseURL    *ui.Signal[string]
	ChatPath   *ui.Signal[string]
	ModelsPath *ui.Signal[string]
	Key        *ui.Signal[string]
	Advanced   *ui.Signal[bool]
}

// SettingsProps is the provider settings dialog's state, data and actions.
type SettingsProps struct {
	Rev           *ui.Signal[uint64]
	Open          *ui.Signal[bool]
	Text          locales.Messages
	Entries       func() []ProviderEntry
	SelectedID    func() string
	Preset        func() viewmodel.PresetID
	Title         func() string
	Description   func() string
	KeyOptional   func() bool
	Form          SettingsForm
	Models        func() []viewmodel.ProviderModel
	Loading       func() bool
	IsNew         func() bool
	ConfirmDelete func() bool
	Connected     func() bool
	Message       func() string
	OnSelect      func(string)
	OnAdd         func()
	OnConnect     func()
	OnDisconnect  func()
	OnDelete      func()
	OnToggleModel func(string, bool)
	// ManualModel is the hand-typed model ID; OnAddModel stores it.
	ManualModel *ui.Signal[string]
	OnAddModel  func()
}

// SettingsDialog draws the provider and model settings over the window while open.
func SettingsDialog(props SettingsProps) {
	ui.Dialog(props.Open, func(panel ui.Element) {
		components.Dialog(panel, 680, true)
		panel.Style(s.Height(520))
		ui.Dynamic(func() {
			props.Rev.Get()
			components.DialogHeader(props.Text.ProviderSettings(), props.Text.Close(), func() {
				props.Open.Set(false)
			})
			ui.Row().Style(s.Grow(1), s.Gap(16), s.Align(s.Stretch)).Children(func() {
				providerList(props)
				ui.ScrollView().Style(s.Grow(1), s.PaddingEnd(18)).Children(func() {
					providerDetail(props)
				})
			})
			if message := props.Message(); message != "" {
				ui.Text(message).Style(s.FontSize(13), s.TextColor(s.Palette.Danger), s.LineHeight(1.5))
			}
		})
	})
}

// providerList draws the providers beside their details.
func providerList(props SettingsProps) {
	ui.Column().Style(s.Width(190)).Children(func() {
		ui.ScrollView().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.For(props.Entries, func(entry ProviderEntry) string { return entry.ID }, func(entry ProviderEntry) {
				providerRow(props, entry)
			})
			ui.Row().Style(s.Margin(6, 0, 0, 0)).Children(func() {
				components.NeutralButton(props.Text.AddProvider(), func() {
					if props.OnAdd != nil {
						props.OnAdd()
					}
				})
			})
			if props.Preset() == viewmodel.PresetCustom && !props.IsNew() && props.ConfirmDelete() {
				ui.Text(props.Text.DeleteProviderHint()).Style(s.FontSize(11), s.TextColor(s.Palette.Danger), s.LineHeight(1.4))
			}
		})
	})
}

// providerRow draws one provider in the list.
func providerRow(props SettingsProps, entry ProviderEntry) {
	row := ui.ButtonBase().
		Style(
			s.Width(s.Fill), s.Height(30), s.Padding(0, 8), s.Gap(8), s.Radius(6),
			s.Hover(s.Background(components.OverlayHover())),
			s.Dynamic(func() s.Attr {
				if entry.ID == props.SelectedID() {
					return s.Background(components.OverlayPressed())
				}
				return s.Attr{}
			}),
		).
		Label(entry.Name)
	row.OnClick(func() {
		if props.OnSelect != nil {
			props.OnSelect(entry.ID)
		}
	})
	row.Children(func() {
		dot := s.Palette.Text.Alpha(0.25)
		if entry.Connected {
			dot = s.Palette.Success
		}
		ui.Box().Style(s.Width(6), s.Height(6), s.Background(dot), s.Radius(3)).AccessHidden(true)
		ui.Text(entry.Name).Style(s.FontSize(13), s.TextColor(s.Palette.Text), s.MaxLines(1), s.Grow(1))
	})
}

// providerDetail draws the selected provider's form. A built-in provider only asks for its key; a custom provider also names its endpoint.
func providerDetail(props SettingsProps) {
	f := props.Form
	custom := props.Preset() == viewmodel.PresetCustom
	ui.Column().Style(s.Gap(10)).Children(func() {
		ui.Text(func() string { return props.Title() }).Style(s.FontSize(15), s.FontWeight(530))
		ui.Text(props.Description()).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.5))

		if !props.Connected() {
			if custom {
				ui.Field(props.Text.ProviderName(), func() {
					components.QuietTextInput(f.Name).Placeholder("").Style(s.Width(s.Fill))
				})
				ui.Field(props.Text.BaseURL(), func() {
					components.QuietTextInput(f.BaseURL).Placeholder("").Style(s.Width(s.Fill))
				})
			}

			hint := ""
			if props.KeyOptional() {
				hint = props.Text.KeyOptionalHint()
			}
			field := ui.Field(props.Text.ApiKey(), func() {
				placeholder := "sk-…"
				if props.Preset() == viewmodel.PresetOpenCodeGo {
					placeholder = "oc_sk_…"
				}
				in := components.QuietTextInput(f.Key).Placeholder(placeholder)
				in.Password(true)
				in.Style(s.Width(s.Fill))
			})
			if hint != "" {
				field.Description(hint)
			}

			if custom {
				ui.Collapsible(props.Text.Advanced(), f.Advanced, func() {
					ui.Field(props.Text.ChatPath(), func() {
						components.QuietTextInput(f.ChatPath).Placeholder("").Style(s.Width(s.Fill))
					})
					ui.Field(props.Text.ModelsPath(), func() {
						components.QuietTextInput(f.ModelsPath).Placeholder("").Style(s.Width(s.Fill))
					}).Description(props.Text.ModelsPathHint())
				})
			}
		}

		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			if props.Connected() {
				if custom {
					label := props.Text.DeleteProvider()
					if props.ConfirmDelete() {
						label = props.Text.ConfirmDelete()
					}
					components.NeutralButton(label, func() {
						if props.OnDelete != nil {
							props.OnDelete()
						}
					})
				} else {
					components.NeutralButton(props.Text.Disconnect(), func() {
						if props.OnDisconnect != nil {
							props.OnDisconnect()
						}
					})
				}
			} else {
				components.ContrastButton(props.Text.Connect(), props.OnConnect)
			}
			ui.Spacer()
			if props.Loading() {
				ui.Text(props.Text.Loading()).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			}
		})

		if props.Connected() {
			models := props.Models()
			if len(models) > 0 {
				ui.Text(props.Text.ModelsCount(strconv.Itoa(len(models)))).
					Style(s.FontSize(13), s.FontWeight(s.Bold), s.Margin(4, 0, 0, 0))
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.For(models, func(model viewmodel.ProviderModel) string { return model.ID }, func(model viewmodel.ProviderModel) {
						providerModelRow(props, model)
					})
				})
			} else {
				ui.Text(props.Text.NoModelsConnected()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
			if props.ManualModel != nil {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Margin(4, 0, 0, 0)).Children(func() {
					in := components.QuietTextInput(props.ManualModel).Placeholder(props.Text.ManualModelPlaceholder())
					in.Style(s.Grow(1))
					in.OnSubmit(func() {
						if props.OnAddModel != nil {
							props.OnAddModel()
						}
					})
					components.NeutralButton(props.Text.AddModel(), func() {
						if props.OnAddModel != nil {
							props.OnAddModel()
						}
					})
				})
			}
		}
	})
}

// providerModelRow draws one model with a switch that shows it in the pickers.
func providerModelRow(props SettingsProps, model viewmodel.ProviderModel) {
	name := model.Name
	if name == "" {
		name = model.ID
	}
	enabled := ui.NewSignal(!model.Disabled)
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(name).Style(s.FontSize(13), s.MaxLines(1))
			if model.ID != name {
				ui.Text(model.ID).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
			}
		})
		sw := ui.Switch(enabled, name)
		sw.OnChange(func() {
			if props.OnToggleModel != nil {
				props.OnToggleModel(model.ID, !enabled.Peek())
			}
		})
	})
}
