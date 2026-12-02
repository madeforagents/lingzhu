package views

import (
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	"github.com/egoist/mygo/ui"
)

// QuestionOption is one choice of a question.
type QuestionOption struct {
	Label       string
	Description string
}

// QuestionPrompt is the question the dialog shows.
type QuestionPrompt struct {
	Header   string
	Question string
	Options  []QuestionOption
	Multiple bool
	Index    int
	Total    int
	Selected func(int) bool
	Custom   *string
}

// QuestionProps is the question dialog's state and actions.
type QuestionProps struct {
	Open      *bool
	Prompt    *QuestionPrompt
	Text      locales.Messages
	OnToggle  func(int)
	OnCustom  func(string)
	OnSubmit  func()
	OnSkip    func()
	OnDismiss func()
}

// QuestionDialog asks the agent's questions one at a time.
func QuestionDialog(c *ui.Context, props QuestionProps) {
	modal := ui.Modal(c, props.Open, func() {
		prompt := props.Prompt
		if prompt == nil {
			return
		}
		t := c.Theme()
		ui.Column(c).Width(480).Gap(12).Children(func() {
			ui.Text(c, props.Text.QuestionTitle()).FontSize(18).Bold()
			if prompt.Total > 1 {
				ui.Text(c, props.Text.QuestionProgress(prompt.Index+1, prompt.Total)).
					FontSize(11).
					TextColor(t.TextMuted)
			}
			if prompt.Header != "" {
				ui.Text(c, prompt.Header).
					FontSize(12).
					TextColor(t.TextMuted)
			}
			ui.Text(c, prompt.Question).
				FontSize(15).
				FontWeight(560).
				LineHeight(1.45)
			if len(prompt.Options) > 0 {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					for i := range prompt.Options {
						questionOption(c, props, i)
					}
				})
			}
			in := components.QuietTextInput(c.Key(prompt.Index), prompt.Custom).
				AutoFocus().
				Placeholder(props.Text.QuestionOther()).
				Label(props.Text.QuestionOther())
			if in.Changed() && props.OnCustom != nil {
				props.OnCustom(*prompt.Custom)
			}
			in.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEnter && k.Mods == 0 {
					if props.OnCustom != nil {
						props.OnCustom(*prompt.Custom)
					}
					props.OnSubmit()
					return true
				}
				return false
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.Button(c, props.Text.QuestionSkip()).Clicked() {
					props.OnSkip()
				}
				ui.Spacer(c)
				label := props.Text.QuestionNext()
				if prompt.Index == prompt.Total-1 {
					label = props.Text.QuestionSubmit()
				}
				components.ContrastButton(c, label, func() {
					if props.OnCustom != nil {
						props.OnCustom(*prompt.Custom)
					}
					props.OnSubmit()
				})
			})
		})
	})
	if modal.Dismissed() && props.Prompt != nil {
		props.OnDismiss()
	}
}

// questionOption draws one choice, marked while selected.
func questionOption(c *ui.Context, props QuestionProps, option int) {
	t := c.Theme()
	prompt := props.Prompt
	choice := prompt.Options[option]
	selected := prompt.Selected(option)
	row := ui.ButtonBase(c).
		FillWidth().
		Justify(ui.Start).
		Padding(8, 10).
		Radius(7).
		Background(t.Surface).
		Label(choice.Label)
	if selected {
		row.Background(t.Text.Alpha(0.10))
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(9).Children(func() {
			glyph, color := "○", t.TextMuted
			if selected {
				glyph, color = "●", t.Text
			} else if prompt.Multiple {
				glyph = "□"
			}
			ui.Text(c, glyph).FontSize(12).TextColor(color).Width(14)
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, choice.Label).FontSize(13).TextColor(t.Text)
				if choice.Description != "" {
					ui.Text(c, choice.Description).
						FontSize(11).
						TextColor(t.TextMuted).
						LineHeight(1.4)
				}
			})
		})
	})
	if row.Clicked() {
		props.OnToggle(option)
	}
}
