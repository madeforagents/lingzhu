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

// ContrastActionProps is a contrast button's label, whether it can be pressed, and what a press does.
type ContrastActionProps struct {
	Label    string
	Disabled bool
	OnClick  func()
}

// ContrastAction draws the primary action as a filled pill in the theme's text color, grayed on the surface while disabled.
func ContrastAction(p ContrastActionProps) {
	bg, ink := s.Palette.Text, s.Palette.Background
	if p.Disabled {
		bg, ink = s.Palette.Surface, s.Palette.TextMuted
	}
	button := ui.ButtonBase().
		Style(
			s.Height(32), s.Padding(0, 12), s.Radius(6), s.Background(bg),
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
		ui.Text(p.Label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(ink))
	})
}

// ContrastButton draws the primary action as a filled pill in the theme's text color, as a contrast button: light on dark, dark on light.
func ContrastButton(label string, onClick func()) {
	ContrastAction(ContrastActionProps{Label: label, OnClick: onClick})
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
			s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Gap(8), s.Radius(6), s.Justify(s.Start),
			s.Background(s.Transparent), s.Hover(s.Background(s.Palette.Text.Alpha(0.05))),
			s.Pressed(s.Background(s.Palette.Text.Alpha(0.08))),
		).
		Label(p.Label).
		OnHover(hovered.Set)
	row.OnClick(func() {
		if p.OnClick != nil {
			p.OnClick()
		}
	})
	row.Children(func() {
		if p.Icon != NavIconNone {
			icon := ui.Box().Style(s.Width(16), s.Height(16)).AccessHidden(true)
			icon.Draw(func(painter *ui.Painter, r ui.Rect) {
				ink := s.Palette.TextMuted
				if painter.Hovered() || p.Primary {
					ink = s.Palette.Text
				}
				switch p.Icon {
				case NavIconNewChat:
					drawNewChatGlyph(painter, r, ink)
				case NavIconSliders:
					drawSlidersGlyph(painter, r, ink)
				case NavIconSearch:
					drawSearchGlyph(painter, r, ink)
				}
			})
		}
		ui.Text(p.Label).Style(
			s.FontSize(13), s.FontWeight(500), s.MaxLines(1),
			s.TextColor(func() s.Color {
				if hovered.Get() || p.Primary {
					return s.Palette.Text
				}
				return s.Palette.TextMuted
			}),
		)
	})
	return row
}

// newChatGlyph is Lucide's square-pen outline on a 24-unit grid.
var newChatGlyph = ui.MustParsePath("M12 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7 " +
	"M18.375 2.625a1 1 0 0 1 3 3l-9.013 9.014a2 2 0 0 1-.853.505l-2.873.84a.5.5 0 0 1-.62-.62l.84-2.873a2 2 0 0 1 .506-.852z")

// drawNewChatGlyph draws an outlined square with a pen at its top-right corner.
func drawNewChatGlyph(p *ui.Painter, r ui.Rect, ink s.Color) {
	p.Transform(ui.Scaling(r.W/24, r.H/24).Then(ui.Translation(r.X, r.Y)).Around(0, 0), func() {
		p.StrokePath(newChatGlyph, 2, ink)
	})
}

// drawSlidersGlyph draws three sliders with their handles.
func drawSlidersGlyph(p *ui.Painter, r ui.Rect, ink s.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	for i, handle := range []float32{-3, 2, -1} {
		y := cy - 4 + float32(i)*4
		p.Line(cx-6, y, cx+6, y, 1.1, ink)
		hx := cx + handle
		p.Line(hx, y-1.6, hx, y+1.6, 1.6, ink)
	}
}

// drawSearchGlyph draws a magnifier: a ring and its handle.
func drawSearchGlyph(p *ui.Painter, r ui.Rect, ink s.Color) {
	cx, cy := r.X+r.W/2-1, r.Y+r.H/2-1
	p.Border(ui.Rect{X: cx - 4, Y: cy - 4, W: 8, H: 8}, ink, 1.2, 4)
	p.StrokePolyline([][2]float32{{cx + 2.5, cy + 2.5}, {cx + 5.5, cy + 5.5}}, 1.3, ink)
}
