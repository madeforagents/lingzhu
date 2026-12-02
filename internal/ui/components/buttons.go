package components

import "github.com/egoist/mygo/ui"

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
func ContrastAction(c *ui.Context, p ContrastActionProps) {
	t := c.Theme()
	button := ui.ButtonBase(c).
		Height(32).
		PaddingX(12).
		Radius(6).
		Label(p.Label)
	if p.Disabled {
		button = button.Disabled(true).DimDisabled(false)
		button.Background(t.Surface).Children(func() {
			ui.Text(c, p.Label).
				FontSize(13).
				FontWeight(500).
				TextColor(t.TextMuted)
		})
	} else {
		if button.Pressed() {
			button = button.Opacity(0.78)
		} else if button.Hovered() {
			button = button.Opacity(0.9)
		}
		button.Background(t.Text).Children(func() {
			ui.Text(c, p.Label).
				FontSize(13).
				FontWeight(500).
				TextColor(t.Background)
		})
	}
	if button.Clicked() && p.OnClick != nil {
		p.OnClick()
	}
}

// ContrastButton draws the primary action as a filled pill in the theme's text color, as a contrast button: light on dark, dark on light.
func ContrastButton(c *ui.Context, label string, onClick func()) {
	ContrastAction(c, ContrastActionProps{Label: label, OnClick: onClick})
}

// NavRowProps is a quiet navigation row: a label, an optional icon before it, and what a click does.
type NavRowProps struct {
	Label   string
	Icon    NavIcon
	Primary bool
	OnClick func()
}

// NavRow draws a flat button row, muted until hovered, and returns it for menus.
func NavRow(c *ui.Context, p NavRowProps) ui.Element {
	t := c.Theme()
	row := ui.ButtonBase(c).
		FillWidth().
		Height(28).
		PaddingX(8).
		Gap(8).
		Radius(6).
		Justify(ui.Start).
		Label(p.Label)
	hovered := row.Hovered() || row.Pressed()
	if hovered {
		row.Background(t.Text.Alpha(0.05))
	}
	ink := t.TextMuted
	if hovered || p.Primary {
		ink = t.Text
	}
	row.Children(func() {
		if p.Icon != NavIconNone {
			icon := ui.Box(c).Size(16, 16).AccessHidden(true)
			icon.Draw(func(painter *ui.Painter, r ui.Rect) {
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
		ui.Text(c, p.Label).
			FontSize(13).
			FontWeight(500).
			TextColor(ink).
			MaxLines(1)
	})
	if row.Clicked() && p.OnClick != nil {
		p.OnClick()
	}
	return row
}

// newChatGlyph is Lucide's square-pen outline on a 24-unit grid.
var newChatGlyph = ui.MustParsePath("M12 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7 " +
	"M18.375 2.625a1 1 0 0 1 3 3l-9.013 9.014a2 2 0 0 1-.853.505l-2.873.84a.5.5 0 0 1-.62-.62l.84-2.873a2 2 0 0 1 .506-.852z")

// drawNewChatGlyph draws an outlined square with a pen at its top-right corner.
func drawNewChatGlyph(p *ui.Painter, r ui.Rect, ink ui.Color) {
	p.Transform(ui.Scaling(r.W/24, r.H/24).Then(ui.Translation(r.X, r.Y)), 0, 0, func() {
		p.StrokePath(newChatGlyph, 2, ink)
	})
}

// drawSlidersGlyph draws three sliders with their handles.
func drawSlidersGlyph(p *ui.Painter, r ui.Rect, ink ui.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	for i, handle := range []float32{-3, 2, -1} {
		y := cy - 4 + float32(i)*4
		p.Line(cx-6, y, cx+6, y, 1.1, ink)
		hx := cx + handle
		p.Line(hx, y-1.6, hx, y+1.6, 1.6, ink)
	}
}

// drawSearchGlyph draws a magnifier: a ring and its handle.
func drawSearchGlyph(p *ui.Painter, r ui.Rect, ink ui.Color) {
	cx, cy := r.X+r.W/2-1, r.Y+r.H/2-1
	p.Stroke(ui.Rect{X: cx - 4, Y: cy - 4, W: 8, H: 8}, ink, 4, 1.2)
	p.StrokePolyline([][2]float32{{cx + 2.5, cy + 2.5}, {cx + 5.5, cy + 5.5}}, 1.3, ink)
}
