package views

import (
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	s "github.com/egoist/mygo/style"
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
}

// QuestionProps is the question dialog's state and actions.
type QuestionProps struct {
	Open      *ui.Signal[bool]
	Prompt    func() *QuestionPrompt
	Custom    *ui.Signal[string]
	Text      locales.Messages
	OnToggle  func(int)
	OnCustom  func(string)
	OnSubmit  func()
	OnSkip    func()
	OnDismiss func()
}

// QuestionDialog asks the agent's questions one at a time.
func QuestionDialog(props QuestionProps) {
	ui.Watch(props.Open.Get, func(open, prev bool) {
		if prev && !open && props.Prompt() != nil && props.OnDismiss != nil {
			props.OnDismiss()
		}
	})
	ui.Dialog(props.Open, func(panel ui.Element) {
		panel.Style(s.Width(520), s.Gap(14))
		ui.Dynamic(func() {
			prompt := props.Prompt()
			if prompt == nil {
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(props.Text.QuestionTitle()).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1))
				if prompt.Total > 1 {
					components.Badge(components.BadgeProps{
						Label: props.Text.QuestionProgress(prompt.Index+1, prompt.Total),
					})
				}
				if prompt.Multiple {
					components.Badge(components.BadgeProps{Label: props.Text.QuestionMultiple()})
				}
			})
			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(420), s.Gap(12)).Children(func() {
				if prompt.Header != "" {
					ui.Text(prompt.Header).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				}
				ui.Text(prompt.Question).Style(s.FontSize(15), s.FontWeight(560), s.LineHeight(1.45))
				if len(prompt.Options) > 0 {
					options := ui.Column().Style(s.Width(s.Fill), s.Gap(6))
					if prompt.Multiple {
						options.Role(ui.RoleGroup).Label(prompt.Question)
					} else {
						options.Role(ui.RoleRadioGroup).Label(prompt.Question)
					}
					options.Children(func() {
						for i := range prompt.Options {
							questionOption(props, prompt, i)
						}
					})
				}
				questionCustomInput(props, prompt)
			})
			ui.Row().
				Style(
					s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(12, 0, 0, 0),
					s.BorderColor(s.Palette.Border), s.BorderWidth(1, 0, 0, 0),
				).
				Children(func() {
					skip := ui.ButtonBase().
						Style(
							s.Height(32), s.Padding(0, 10), s.Radius(6),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
						).
						Label(props.Text.QuestionSkip())
					if props.OnSkip != nil {
						skip.OnClick(props.OnSkip)
					}
					skip.Children(func() {
						ui.Text(props.Text.QuestionSkip()).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
					})
					ui.Spacer()
					label := props.Text.QuestionNext()
					if prompt.Index == prompt.Total-1 {
						label = props.Text.QuestionSubmit()
					}
					components.ContrastButton(label, func() {
						submitQuestion(props)
					})
				})
		})
	})
}

// questionCustomInput draws the free-form answer field.
func questionCustomInput(props QuestionProps, prompt *QuestionPrompt) {
	in := components.QuietTextInput(props.Custom)
	in.Placeholder(props.Text.QuestionOther())
	in.Label(props.Text.QuestionOther())
	in.OnChange(func() {
		if props.OnCustom != nil {
			props.OnCustom(props.Custom.Peek())
		}
	})
	in.OnTextKey(func(k ui.TextKey) bool {
		if k.Key == ui.KeyEnter && k.Mods == 0 {
			submitQuestion(props)
			return true
		}
		return false
	})
	in.Style(s.Width(s.Fill), s.Height(34))
	if len(prompt.Options) == 0 {
		in.AutoFocus()
	}
}

// submitQuestion commits the custom answer before advancing.
func submitQuestion(props QuestionProps) {
	if props.Custom != nil && props.OnCustom != nil {
		props.OnCustom(props.Custom.Peek())
	}
	if props.OnSubmit != nil {
		props.OnSubmit()
	}
}

// questionOption draws one choice, marked while selected.
func questionOption(props QuestionProps, prompt *QuestionPrompt, option int) {
	choice := prompt.Options[option]
	selected := prompt.Selected(option)
	role := ui.RoleRadio
	if prompt.Multiple {
		role = ui.RoleCheckBox
	}
	row := ui.ButtonBase().
		Style(
			s.Width(s.Fill), s.Justify(s.Start), s.Padding(9, 10), s.Radius(8),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Checked(s.Background(s.Palette.Text.Alpha(0.07)), s.BorderColor(s.Palette.Text.Alpha(0.28))),
		).
		Label(choice.Label).
		Role(role).
		AccessSelected(selected).
		Checked(selected)
	row.OnClick(func() {
		if props.OnToggle != nil {
			props.OnToggle(option)
		}
	})
	row.Children(func() {
		ui.Box().Style(s.Width(16), s.Height(16), s.NoShrink(true)).AccessHidden(true).Draw(func(painter *ui.Painter, r ui.Rect) {
			drawChoiceGlyph(painter, r, prompt.Multiple, selected, s.Palette.Text, s.Palette.TextMuted)
		})
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(choice.Label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(s.Palette.Text))
			if choice.Description != "" {
				ui.Text(choice.Description).
					Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.4))
			}
		})
	})
}

// drawChoiceGlyph draws a radio or checkbox selection mark.
func drawChoiceGlyph(p *ui.Painter, r ui.Rect, multiple, selected bool, ink, muted s.Color) {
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
		p.Border(box, muted, 1.2, 3)
		return
	}
	color := muted
	if selected {
		color = ink
	}
	p.Border(box, color, 1.2, box.W/2)
	if selected {
		inner := ui.Rect{X: box.X + 5, Y: box.Y + 5, W: box.W - 10, H: box.H - 10}
		p.Fill(inner, ink, inner.W/2)
	}
}
