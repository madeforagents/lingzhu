package views

import (
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	"github.com/egoist/mygo/ui"
)

// ModelOption is one choice of the conversation model.
type ModelOption struct {
	Ref   provider.Ref
	Label string
}

// ModelPickerProps is the model picker's state, choices and actions.
type ModelPickerProps struct {
	Open     *bool
	Text     locales.Messages
	Options  []ModelOption
	Ref      *provider.Ref
	Label    string
	OnManage func()
	OnChoose func(provider.Ref)
}

// ModelPickerDialog chooses the model for one conversation, or opens provider settings when none exist.
func ModelPickerDialog(c *ui.Context, props ModelPickerProps) {
	ui.Modal(c, props.Open, func() {
		t := c.Theme()
		ui.Column(c).Width(460).Gap(12).Children(func() {
			ui.Text(c, props.Text.ChooseModel()).FontSize(18).Bold()
			ui.Text(c, props.Text.ChooseModelHint()).
				FontSize(12).
				TextColor(t.TextMuted).
				LineHeight(1.5)
			if len(props.Options) == 0 {
				if ui.Button(c, props.Text.ManageProviders()).Clicked() {
					props.OnManage()
				}
			} else {
				sel := ui.SelectBase(c, props.Ref)
				sel.Trigger.
					FillWidth().
					Height(34).
					PaddingX(10).
					Radius(7).
					Border(1, t.Border).
					Gap(6).
					Children(func() {
						ui.Text(c, props.Label).FontSize(13).MaxLines(1).Grow(1)
						ui.Text(c, "▾").FontSize(11).TextColor(t.TextMuted)
					})
				sel.Popup(func(panel ui.Element) {
					components.MenuPanel(c, panel)
					ui.Scroll(c).Shrink(1).MaxHeight(300).Children(func() {
						for _, opt := range props.Options {
							item := sel.Item(opt.Ref).Height(30).Padding(0, 10).Radius(4)
							if item.Highlighted() || *props.Ref == opt.Ref {
								item.Background(t.Surface)
							}
							item.Children(func() {
								ui.Text(c, opt.Label).FontSize(12).MaxLines(1)
							})
						}
					})
				})
				if sel.Trigger.Changed() {
					props.OnChoose(*props.Ref)
				}
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if len(props.Options) > 0 {
					if ui.Button(c, props.Text.ManageProviders()).Clicked() {
						props.OnManage()
					}
				}
				ui.Spacer(c)
				if ui.Button(c, props.Text.Close()).Clicked() {
					*props.Open = false
				}
			})
		})
	})
}
