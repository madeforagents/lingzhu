package components

import "github.com/egoist/mygo/ui"

// ChipProps is a small pill naming a choice, as the model that answers.
type ChipProps struct {
	Label string
	// LabelMaxWidth cuts a long label to this width with an ellipsis; zero
	// leaves it as wide as it needs.
	LabelMaxWidth float32
	// Dot colors a status dot before the label; Transparent hides it.
	Dot ui.Color
	// Chevron shows a disclosure triangle after the label.
	Chevron bool
	// AccessLabel names the chip for assistive technology; empty uses Label.
	AccessLabel string
	OnClick     func()
}

// Chip draws a compact pill on the theme's surface, which takes its hover
// color under the pointer. It returns the pill, so a caller can anchor a
// menu to it.
func Chip(c *ui.Context, p ChipProps) ui.Element {
	t := c.Theme()
	label := p.AccessLabel
	if label == "" {
		label = p.Label
	}
	chip := ui.ButtonBase(c).
		Height(26).
		PaddingX(8).
		Gap(6).
		Radius(7).
		Label(label)
	chip.Background(t.Surface)
	if chip.Hovered() || chip.Pressed() {
		chip.Background(t.SurfaceHover)
	}
	chip.Children(func() {
		if p.Dot.A > 0 {
			ui.Box(c).Size(6, 6).Background(p.Dot).Radius(3).AccessHidden(true)
		}
		text := ui.Text(c, p.Label).
			FontSize(12).
			TextColor(t.TextMuted).
			MaxLines(1)
		if p.LabelMaxWidth > 0 {
			text.MaxWidth(p.LabelMaxWidth)
		}
		if p.Chevron {
			ui.Text(c, "▾").FontSize(10).TextColor(t.TextMuted)
		}
	})
	if chip.Clicked() && p.OnClick != nil {
		p.OnClick()
	}
	return chip
}
