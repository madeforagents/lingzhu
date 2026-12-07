package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// CopyProps is a quiet control that copies text, and says so with a check for a moment.
type CopyProps struct {
	// Label names the control for assistive technology; Done replaces it just after copying.
	Label  string
	Done   string
	Copied func() bool
	Text   func() string
	OnCopy func(text string)
}

// CopyButton draws the clipboard glyph, or a check while Copied, in a fixed box so copying never moves what is around it.
func CopyButton(p CopyProps) {
	ui.Dynamic(func() {
		copied := p.Copied != nil && p.Copied()
		label := p.Label
		if copied {
			label = p.Done
		}
		ink := s.Palette.TextMuted
		if copied {
			ink = s.Palette.Success
		}
		button := ui.ButtonBase().
			Style(
				s.Width(22), s.Height(22), s.Radius(6),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
				s.Pressed(s.Background(s.Palette.SurfacePressed)),
			).
			Label(label)
		button.OnClick(func() {
			if p.OnCopy != nil {
				text := ""
				if p.Text != nil {
					text = p.Text()
				}
				p.OnCopy(text)
			}
		})
		button.Children(func() {
			ui.Box().Style(s.Width(14), s.Height(14)).AccessHidden(true).Draw(func(painter *ui.Painter, r ui.Rect) {
				ink := ink
				if painter.Hovered() && !copied {
					ink = s.Palette.Text
				}
				if copied {
					drawCheckGlyph(painter, r, ink)
					return
				}
				drawCopyGlyph(painter, r, ink)
			})
		})
	})
}

// drawCopyGlyph draws one sheet over another.
func drawCopyGlyph(p *ui.Painter, r ui.Rect, ink s.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.Border(ui.Rect{X: cx - 5, Y: cy - 6, W: 6.5, H: 7.5}, ink, 1.15, 1.5)
	p.Border(ui.Rect{X: cx - 1.5, Y: cy - 1.5, W: 6.5, H: 7.5}, ink, 1.15, 1.5)
}

// drawCheckGlyph draws a check mark.
func drawCheckGlyph(p *ui.Painter, r ui.Rect, ink s.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.StrokePolyline([][2]float32{{cx - 3.5, cy}, {cx - 1, cy + 2.5}, {cx + 3.5, cy - 3}}, 1.4, ink)
}
