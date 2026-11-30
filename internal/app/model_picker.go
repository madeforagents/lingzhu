package app

import (
	"lingzhu/internal/components"

	"github.com/egoist/mygo/ui"
)

// modelPickerDialog chooses the model for one conversation.
func (a *App) modelPickerDialog(c *ui.Context) {
	ui.Modal(c, &a.view.modelPickerOpen, func() {
		t := c.Theme()
		ui.Column(c).Width(460).Gap(12).Children(func() {
			ui.Text(c, a.text.ChooseModel()).FontSize(18).Bold()
			ui.Text(c, a.text.ChooseModelHint()).
				FontSize(12).
				TextColor(t.TextMuted).
				LineHeight(1.5)
			options := a.modelOptions()
			if len(options) > 0 {
				if ref := a.view.modelPickerRef; ref.Provider != "" {
					found := false
					for _, opt := range options {
						if opt.Ref == ref {
							found = true
							break
						}
					}
					if !found {
						if _, ok := a.providerByID(ref.Provider); ok {
							options = append([]modelOption{{Ref: ref, Label: a.modelName(ref)}}, options...)
						}
					}
				}
			}
			manage := func() {
				a.view.modelPickerOpen = false
				a.openSettings()
			}
			if len(options) == 0 {
				// Nothing can be chosen yet: the settings action takes the
				// dropdown's place instead of opening an empty popup.
				if ui.Button(c, a.text.ManageProviders()).Clicked() {
					manage()
				}
			} else {
				sel := ui.SelectBase(c, &a.view.modelPickerRef)
				sel.Trigger.
					FillWidth().
					Height(34).
					PaddingX(10).
					Radius(7).
					Border(1, t.Border).
					Gap(6).
					Children(func() {
						ui.Text(c, a.modelPickerLabel()).FontSize(13).MaxLines(1).Grow(1)
						ui.Text(c, "▾").FontSize(11).TextColor(t.TextMuted)
					})
				sel.Popup(func(panel ui.Element) {
					components.MenuPanel(c, panel)
					ui.Scroll(c).Shrink(1).MaxHeight(300).Children(func() {
						for _, opt := range options {
							item := sel.Item(opt.Ref).Height(30).Padding(0, 10).Radius(4)
							if item.Highlighted() || a.view.modelPickerRef == opt.Ref {
								item.Background(t.Surface)
							}
							item.Children(func() {
								ui.Text(c, opt.Label).FontSize(12).MaxLines(1)
							})
						}
					})
				})
				if sel.Trigger.Changed() {
					a.chooseModel(a.view.modelPickerRef)
				}
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if len(options) > 0 {
					if ui.Button(c, a.text.ManageProviders()).Clicked() {
						manage()
					}
				}
				ui.Spacer(c)
				if ui.Button(c, a.text.Close()).Clicked() {
					a.view.modelPickerOpen = false
				}
			})
		})
	})
}

// modelPickerLabel names the picker's current choice.
func (a *App) modelPickerLabel() string {
	if a.view.modelPickerRef.Provider == "" || a.view.modelPickerRef.Model == "" {
		return a.text.NoModelsHint()
	}
	return a.modelName(a.view.modelPickerRef)
}
