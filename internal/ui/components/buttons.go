package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// NavIcon is the glyph before a navigation row's label.
type NavIcon uint8

const (
	NavIconNone NavIcon = iota
	// NavIconNewChat draws a square with a pen, as a new chat row.
	NavIconNewChat
	// NavIconSliders draws three sliders, as a settings row.
	NavIconSliders
	// NavIconSearch draws a magnifier, as a search row.
	NavIconSearch
)

// navIconName names the icon a navigation row draws.
func navIconName(icon NavIcon) string {
	switch icon {
	case NavIconNewChat:
		return "square-pen"
	case NavIconSliders:
		return "sliders-horizontal"
	case NavIconSearch:
		return "search"
	}
	return ""
}

// ContrastActionProps is a contrast button's label, whether it can be pressed, and what a press does.
type ContrastActionProps struct {
	Label    string
	Disabled bool
	OnClick  func()
}

// ContrastAction draws the primary action as a filled button in the theme's text color, grayed on the surface while disabled.
func ContrastAction(p ContrastActionProps) {
	bg, ink := s.Palette.Text, s.Palette.Background
	if p.Disabled {
		bg, ink = s.Palette.Surface, s.Palette.TextMuted
	}
	button := ui.ButtonBase().
		Style(
			s.Height(32), s.Padding(0, 14), s.Radius(6), s.Background(bg),
			s.Hover(s.Opacity(0.9)), s.Pressed(s.Opacity(0.78)),
		).
		Label(p.Label).
		Disabled(p.Disabled).
		DimDisabled(false)
	button.OnClick(func() {
		if p.OnClick != nil {
			p.OnClick()
		}
	})
	button.Children(func() {
		ui.Text(p.Label).Style(s.FontSize(13), s.FontWeight(530), s.TextColor(ink))
	})
}

// ContrastButton draws the primary action as a filled button in the theme's text color, as a contrast button: light on dark, dark on light.
func ContrastButton(label string, onClick func()) {
	ContrastAction(ContrastActionProps{Label: label, OnClick: onClick})
}

// NeutralButton draws a secondary action as a button on the panel with a hairline edge.
func NeutralButton(label string, onClick func()) {
	button := ui.ButtonBase().
		Style(
			s.Height(32), s.Padding(0, 14), s.Radius(6),
			s.Background(panelColor.Get), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Hover(s.Background(OverlayHover())), s.Pressed(s.Background(OverlayPressed())),
		).
		Label(label)
	button.OnClick(func() {
		if onClick != nil {
			onClick()
		}
	})
	button.Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(530), s.TextColor(s.Palette.Text))
	})
}

// IconButtonProps is a quiet square button showing one icon: the icon's name, what it does, its size in DIPs, and an optional corner radius (6 when zero).
type IconButtonProps struct {
	Icon    string
	Label   string
	Size    float32
	Radius  float32
	OnClick func()
}

// IconButton draws a quiet square button showing one icon, which takes the text color under the pointer.
func IconButton(p IconButtonProps) ui.Element {
	size := p.Size
	if size == 0 {
		size = 28
	}
	radius := p.Radius
	if radius == 0 {
		radius = 6
	}
	hovered := ui.NewSignal(false)
	button := ui.ButtonBase().
		Style(
			s.Width(size), s.Height(size), s.Radius(radius), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Transparent),
			s.Hover(s.Background(OverlayHover())), s.Pressed(s.Background(OverlayPressed())),
		).
		Label(p.Label).
		Tooltip(p.Label).
		OnHover(hovered.Set)
	button.OnClick(func() {
		if p.OnClick != nil {
			p.OnClick()
		}
	})
	button.Children(func() {
		Icon(p.Icon).Style(s.TextColor(func() s.Color {
			if hovered.Get() {
				return s.Palette.Text
			}
			return s.Palette.TextMuted
		}))
	})
	return button
}

// NavRowProps is a quiet navigation row: a label, an optional icon before it, and what a click does.
type NavRowProps struct {
	Label   string
	Icon    NavIcon
	Primary bool
	OnClick func()
}

// NavRow draws a flat button row, muted until hovered, and returns it for menus.
func NavRow(p NavRowProps) ui.Element {
	hovered := ui.NewSignal(false)
	row := ui.ButtonBase().
		Style(
			s.Width(s.Fill), s.Height(28), s.Padding(0, 6), s.Gap(8), s.Radius(6), s.Justify(s.Start),
			s.Background(s.Transparent), s.Hover(s.Background(OverlayHover())),
			s.Pressed(s.Background(OverlayPressed())),
		).
		Label(p.Label).
		OnHover(hovered.Set)
	row.OnClick(func() {
		if p.OnClick != nil {
			p.OnClick()
		}
	})
	row.Children(func() {
		ink := func() s.Color {
			if hovered.Get() || p.Primary {
				return s.Palette.Text
			}
			return s.Palette.TextMuted
		}
		if name := navIconName(p.Icon); name != "" {
			Icon(name).Style(s.TextColor(ink))
		}
		ui.Text(p.Label).Style(s.FontSize(13), s.FontWeight(440), s.MaxLines(1), s.TextColor(ink))
	})
	return row
}
