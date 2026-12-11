package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ChipProps is a small control naming a choice, as the model that answers.
type ChipProps struct {
	Label string
	// Icon names a Lucide icon shown before the label; empty shows none.
	Icon string
	// LabelMaxWidth cuts a long label to this width with an ellipsis; zero leaves it as wide as it needs.
	LabelMaxWidth float32
	// Dot colors a status dot before the label; Transparent hides it.
	Dot s.Color
	// Chevron shows a disclosure triangle after the label.
	Chevron bool
	// AccessLabel names the chip for assistive technology; empty uses Label.
	AccessLabel string
	OnClick     func()
}

// Chip draws a compact filled control, so it reads as something that can be pressed at rest, and takes the text color under the pointer. It returns the control, so a caller can anchor a menu to it.
func Chip(p ChipProps) ui.Element {
	label := p.AccessLabel
	if label == "" {
		label = p.Label
	}
	hovered := ui.NewSignal(false)
	ink := func() s.Color {
		if hovered.Get() {
			return s.Palette.Text
		}
		return s.Palette.TextMuted
	}
	chip := ui.ButtonBase().
		Style(
			s.Height(28), s.Padding(0, 10), s.Gap(6), s.Radius(6),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
		).
		Label(label).
		OnHover(hovered.Set)
	chip.OnClick(func() {
		if p.OnClick != nil {
			p.OnClick()
		}
	})
	chip.Children(func() {
		if p.Icon != "" {
			Icon(p.Icon).Style(s.TextColor(ink))
		}
		if p.Dot.A > 0 {
			ui.Box().Style(s.Width(6), s.Height(6), s.Background(p.Dot), s.Radius(3)).AccessHidden(true)
		}
		text := ui.Text(p.Label).Style(s.FontSize(13), s.FontWeight(440), s.TextColor(ink), s.MaxLines(1))
		if p.LabelMaxWidth > 0 {
			text.Style(s.MaxWidth(p.LabelMaxWidth))
		}
		if p.Chevron {
			SmallIcon("chevron-down").Style(s.TextColor(ink))
		}
	})
	return chip
}
