package components

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// titleBarHeight is the height of the title bar the view draws, in DIPs.
const titleBarHeight float32 = 40

// TitleBarProps is the window's own title bar: the title it shows, the
// window whose buttons it draws, and the labels assistive technology reads
// for them.
type TitleBarProps struct {
	Title         string
	Window        *mygo.Window
	MinimizeLabel string
	MaximizeLabel string
	RestoreLabel  string
	CloseLabel    string
}

// TitleBar draws the window's title bar and controls, which replace the
// system ones (mygo.WindowOptions.HideWindowButtons). The bar moves the
// window, and a double click on it maximizes or restores the window.
func TitleBar(c *ui.Context, p TitleBarProps) {
	t := c.Theme()
	ink := t.Text
	if !c.WindowActive() {
		ink = t.TextMuted
	}
	maximized := p.Window != nil && p.Window.IsMaximized()
	ui.Row(c).
		FillWidth().
		Height(titleBarHeight).
		AlignItems(ui.Center).
		PaddingStart(14).
		Background(t.Background).
		BorderWidth(0, 0, 1, 0).
		BorderColor(t.Border).
		DragWindow().
		Children(func() {
			ui.Text(c, p.Title).
				FontSize(12).
				FontWeight(500).
				TextColor(ink).
				MaxLines(1).
				Grow(1)
			windowButton(c, p.MinimizeLabel, controlMinimize, func() {
				if p.Window != nil {
					p.Window.Minimize()
				}
			})
			if maximized {
				windowButton(c, p.RestoreLabel, controlRestore, func() {
					if p.Window != nil {
						p.Window.Unmaximize()
					}
				})
			} else {
				windowButton(c, p.MaximizeLabel, controlMaximize, func() {
					if p.Window != nil {
						p.Window.Maximize()
					}
				})
			}
			windowButton(c, p.CloseLabel, controlClose, func() {
				if p.Window != nil {
					p.Window.Close()
				}
			})
		})
}

// windowControl is the kind of window button, which picks its glyph and the
// color it takes under the pointer.
type windowControl uint8

const (
	controlMinimize windowControl = iota
	controlMaximize
	controlRestore
	controlClose
)

// windowButton draws one window control: a square with a glyph that takes the
// theme's hover and pressed colors, and turns red when it closes the window.
// It is a ButtonBase, so Enter and Space press it as a click does.
func windowButton(c *ui.Context, label string, control windowControl, onClick func()) {
	t := c.Theme()
	const width float32 = 46
	button := ui.ButtonBase(c).
		Width(width).
		Height(titleBarHeight).
		Label(label).
		Background(t.Background)
	if control == controlMaximize || control == controlRestore {
		// Windows 11 shows its snap layouts over the maximize button.
		button = button.MaximizeButton()
	}
	hovered, pressed := button.Hovered(), button.Pressed()
	bg, ink := t.Background, t.Text
	if !c.WindowActive() {
		ink = t.TextMuted
	}
	switch {
	case control == controlClose && (hovered || pressed):
		bg, ink = t.Danger, t.AccentText
	case pressed:
		bg = t.SurfacePressed
	case hovered:
		bg = t.SurfaceHover
	}
	button.Background(bg).Draw(func(p *ui.Painter, r ui.Rect) {
		switch control {
		case controlMinimize:
			drawMinimizeGlyph(p, r, ink)
		case controlMaximize:
			drawMaximizeGlyph(p, r, ink)
		case controlRestore:
			drawRestoreGlyph(p, r, ink, bg)
		case controlClose:
			drawCloseGlyph(p, r, ink)
		}
	})
	if button.Clicked() {
		onClick()
	}
}

// drawMinimizeGlyph draws a line in the middle of the button.
func drawMinimizeGlyph(p *ui.Painter, r ui.Rect, ink ui.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.Line(cx-5, cy, cx+5, cy, 1, ink)
}

// drawMaximizeGlyph draws an outlined square.
func drawMaximizeGlyph(p *ui.Painter, r ui.Rect, ink ui.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.Stroke(ui.Rect{X: cx - 5, Y: cy - 5, W: 10, H: 10}, ink, 0, 1)
}

// drawRestoreGlyph draws two overlapping squares, the front one filled with
// the button's background so only its outline shows over the back one.
func drawRestoreGlyph(p *ui.Painter, r ui.Rect, ink, bg ui.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	back := ui.Rect{X: cx - 3, Y: cy - 5, W: 8, H: 8}
	front := ui.Rect{X: cx - 5, Y: cy - 3, W: 8, H: 8}
	p.Stroke(back, ink, 0, 1)
	p.Fill(front, bg, 0)
	p.Stroke(front, ink, 0, 1)
}

// drawCloseGlyph draws a cross.
func drawCloseGlyph(p *ui.Painter, r ui.Rect, ink ui.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.StrokePolyline([][2]float32{{cx - 5, cy - 5}, {cx + 5, cy + 5}}, 1, ink)
	p.StrokePolyline([][2]float32{{cx - 5, cy + 5}, {cx + 5, cy - 5}}, 1, ink)
}
