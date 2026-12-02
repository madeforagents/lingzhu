package components

import "github.com/egoist/mygo/ui"

// CopyProps is a quiet control that copies text, and says so with a check for a moment.
type CopyProps struct {
	// Label names the control for assistive technology; Done replaces it just after copying.
	Label  string
	Done   string
	Copied bool
	Text   string
	OnCopy func(text string)
}

// CopyButton draws the clipboard glyph, or a check while Copied, in a fixed box so copying never moves what is around it.
func CopyButton(c *ui.Context, p CopyProps) {
	t := c.Theme()
	label := p.Label
	if p.Copied {
		label = p.Done
	}
	button := ui.ButtonBase(c).
		Size(22, 22).
		Radius(6).
		Label(label)
	if button.Hovered() || button.Pressed() {
		button.Background(t.SurfaceHover)
	}
	ink := t.TextMuted
	if p.Copied {
		ink = t.Success
	} else if button.Hovered() {
		ink = t.Text
	}
	button.Children(func() {
		ui.Box(c).Size(14, 14).AccessHidden(true).Draw(func(painter *ui.Painter, r ui.Rect) {
			if p.Copied {
				drawCheckGlyph(painter, r, ink)
				return
			}
			drawCopyGlyph(painter, r, ink)
		})
	})
	if button.Clicked() && p.OnCopy != nil {
		p.OnCopy(p.Text)
	}
}

// drawCopyGlyph draws one sheet over another.
func drawCopyGlyph(p *ui.Painter, r ui.Rect, ink ui.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.Stroke(ui.Rect{X: cx - 5, Y: cy - 6, W: 6.5, H: 7.5}, ink, 1.5, 1.15)
	p.Stroke(ui.Rect{X: cx - 1.5, Y: cy - 1.5, W: 6.5, H: 7.5}, ink, 1.5, 1.15)
}

// drawCheckGlyph draws a check mark.
func drawCheckGlyph(p *ui.Painter, r ui.Rect, ink ui.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.StrokePolyline([][2]float32{{cx - 3.5, cy}, {cx - 1, cy + 2.5}, {cx + 3.5, cy - 3}}, 1.4, ink)
}
