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
		_, height := c.Size()
		ui.Column(c).Width(520).Gap(14).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, props.Text.QuestionTitle()).FontSize(18).Bold().Grow(1)
				if prompt.Total > 1 {
					components.Badge(c, components.BadgeProps{
						Label: props.Text.QuestionProgress(prompt.Index+1, prompt.Total),
					})
				}
				if prompt.Multiple {
					components.Badge(c, components.BadgeProps{Label: props.Text.QuestionMultiple()})
				}
			})
			ui.Scroll(c).FillWidth().MaxHeight(min(float32(420), height*0.55)).Gap(12).Children(func() {
				if prompt.Header != "" {
					ui.Text(c, prompt.Header).FontSize(12).TextColor(t.TextMuted)
				}
				ui.Text(c, prompt.Question).
					FontSize(15).
					FontWeight(560).
					LineHeight(1.45)
				if len(prompt.Options) > 0 {
					options := ui.Column(c).FillWidth().Gap(6)
					if prompt.Multiple {
						options.Role(ui.RoleGroup).Label(prompt.Question)
					} else {
						options.Role(ui.RoleRadioGroup).Label(prompt.Question)
					}
					options.Children(func() {
						for i := range prompt.Options {
							questionOption(c, props, i)
						}
					})
				}
				questionCustomInput(c, props)
			})
			ui.Row(c).
				FillWidth().
				AlignItems(ui.Center).
				Gap(8).
				Padding(12, 0, 0, 0).
				BorderWidth(1, 0, 0, 0).
				BorderColor(t.Border).
				Children(func() {
					skip := ui.ButtonBase(c).
						Height(32).
						Padding(0, 10).
						Radius(6).
						Label(props.Text.QuestionSkip())
					if skip.Hovered() {
						skip.Background(t.SurfaceHover)
					}
					skip.Children(func() {
						ui.Text(c, props.Text.QuestionSkip()).FontSize(13).TextColor(t.TextMuted)
					})
					if props.OnSkip != nil {
						skip.OnClick(props.OnSkip)
					}
					ui.Spacer(c)
					label := props.Text.QuestionNext()
					if prompt.Index == prompt.Total-1 {
						label = props.Text.QuestionSubmit()
					}
					components.ContrastButton(c, label, func() {
						submitQuestion(c, props)
					})
				})
		})
	})
	if modal.Dismissed() && props.Prompt != nil && props.OnDismiss != nil {
		props.OnDismiss()
	}
}

// questionCustomInput draws the free-form answer field.
func questionCustomInput(c *ui.Context, props QuestionProps) {
	prompt := props.Prompt
	in := components.QuietTextInput(c.Key(prompt.Index), prompt.Custom).
		FillWidth().
		Height(34).
		Placeholder(props.Text.QuestionOther()).
		Label(props.Text.QuestionOther())
	if len(prompt.Options) == 0 {
		in.AutoFocus()
	}
	if in.Changed() && props.OnCustom != nil && prompt.Custom != nil {
		props.OnCustom(*prompt.Custom)
	}
	in.OnTextKey(func(k ui.TextKey) bool {
		if k.Key == ui.KeyEnter && k.Mods == 0 {
			submitQuestion(c, props)
			return true
		}
		return false
	})
}

// submitQuestion commits the custom answer before advancing.
func submitQuestion(c *ui.Context, props QuestionProps) {
	if props.Prompt != nil && props.Prompt.Custom != nil && props.OnCustom != nil {
		props.OnCustom(*props.Prompt.Custom)
	}
	if props.OnSubmit != nil {
		props.OnSubmit()
	}
}

// questionOption draws one choice, marked while selected.
func questionOption(c *ui.Context, props QuestionProps, option int) {
	t := c.Theme()
	prompt := props.Prompt
	choice := prompt.Options[option]
	selected := prompt.Selected(option)
	role := ui.RoleRadio
	if prompt.Multiple {
		role = ui.RoleCheckBox
	}
	row := ui.ButtonBase(c).
		FillWidth().
		Justify(ui.Start).
		Padding(9, 10).
		Radius(8).
		Background(t.Surface).
		Border(1, t.Border).
		Label(choice.Label).
		Role(role).
		AccessSelected(selected)
	if selected {
		row.Background(t.Text.Alpha(0.07)).BorderColor(t.Text.Alpha(0.28))
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Box(c).Size(16, 16).Shrink(0).AccessHidden(true).Draw(func(painter *ui.Painter, r ui.Rect) {
			drawChoiceGlyph(painter, r, prompt.Multiple, selected, t.Text, t.TextMuted)
		})
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, choice.Label).FontSize(13).FontWeight(500).TextColor(t.Text)
			if choice.Description != "" {
				ui.Text(c, choice.Description).
					FontSize(11).
					TextColor(t.TextMuted).
					LineHeight(1.4)
			}
		})
	})
	if props.OnToggle != nil {
		row.OnClick(func() { props.OnToggle(option) })
	}
}

// drawChoiceGlyph draws a radio or checkbox selection mark.
func drawChoiceGlyph(p *ui.Painter, r ui.Rect, multiple, selected bool, ink, muted ui.Color) {
	box := ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
	if multiple {
		if selected {
			p.Fill(box, ink, 3)
			p.StrokePolyline([][2]float32{
				{box.X + 3.5, box.Y + 8},
				{box.X + 6.5, box.Y + 11},
				{box.X + 12.5, box.Y + 5},
			}, 1.6, p.Theme().Background)
			return
		}
		p.Stroke(box, muted, 3, 1.2)
		return
	}
	color := muted
	if selected {
		color = ink
	}
	p.Stroke(box, color, box.W/2, 1.2)
	if selected {
		inner := ui.Rect{X: box.X + 5, Y: box.Y + 5, W: box.W - 10, H: box.H - 10}
		p.Fill(inner, ink, inner.W/2)
	}
}
