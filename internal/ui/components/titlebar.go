package components

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// titleBarHeight is the height of the title bar the view draws, in DIPs.
const titleBarHeight float32 = 40

// TitleBarProps is the window's own title bar: the title it shows, the window whose buttons it draws, and the labels assistive technology reads for them.
type TitleBarProps struct {
	Title         string
	Window        *mygo.Window
	MinimizeLabel string
	MaximizeLabel string
	RestoreLabel  string
	CloseLabel    string
}

// TitleBar draws the window's own title bar, which moves the window and replaces the system buttons.
func TitleBar(p TitleBarProps) {
	c := ui.Current()
	active := c.WindowActive()
	ui.Row().
		Style(
			s.Width(s.Fill), s.Height(titleBarHeight), s.Align(s.Center),
			s.PaddingStart(14), s.Background(s.Palette.Background),
			s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0),
		).
		DragWindow().
		Children(func() {
			ui.Text(p.Title).
				Style(
					s.FontSize(12), s.FontWeight(500), s.MaxLines(1), s.Grow(1),
					s.TextColor(func() s.Color {
						if active.Get() {
							return s.Palette.Text
						}
						return s.Palette.TextMuted
					}),
				)
			windowButton(p, active, p.MinimizeLabel, controlMinimize)
			ui.Dynamic(func() {
				size := c.Size()
				size.Get()
				if p.Window != nil && p.Window.IsMaximized() {
					windowButton(p, active, p.RestoreLabel, controlRestore)
					return
				}
				windowButton(p, active, p.MaximizeLabel, controlMaximize)
			})
			windowButton(p, active, p.CloseLabel, controlClose)
		})
}

// windowControl is the kind of window button, which picks its glyph and the color it takes under the pointer.
type windowControl uint8

const (
	controlMinimize windowControl = iota
	controlMaximize
	controlRestore
	controlClose
)

// windowButton draws one window control; maximize takes the platform button for snap layouts.
func windowButton(p TitleBarProps, active ui.Reader[bool], label string, control windowControl) {
	const width float32 = 46
	button := ui.ButtonBase().
		Style(
			s.Width(width), s.Height(titleBarHeight), s.Background(s.Palette.Background),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
		).
		Label(label)
	if control == controlClose {
		button.Style(
			s.Hover(s.Background(s.Palette.Danger)),
			s.Pressed(s.Background(s.Palette.Danger)),
		)
	}
	if control == controlMaximize || control == controlRestore {
		button = button.MaximizeButton()
	}
	ui.Effect(func() {
		active.Get()
		button.Repaint()
	})
	button.Draw(func(painter *ui.Painter, r ui.Rect) {
		ink := s.Palette.Text
		if !active.Peek() {
			ink = s.Palette.TextMuted
		}
		if control == controlClose && (painter.Hovered() || painter.Pressed()) {
			ink = s.Palette.AccentText
		}
		switch control {
		case controlMinimize:
			drawMinimizeGlyph(painter, r, ink)
		case controlMaximize:
			drawMaximizeGlyph(painter, r, ink)
		case controlRestore:
			bg := s.Palette.Background
			if painter.Pressed() {
				bg = s.Palette.SurfacePressed
			} else if painter.Hovered() {
				bg = s.Palette.SurfaceHover
			}
			drawRestoreGlyph(painter, r, ink, bg)
		case controlClose:
			drawCloseGlyph(painter, r, ink)
		}
	})
	button.OnClick(func() {
		if p.Window == nil {
			return
		}
		switch control {
		case controlMinimize:
			p.Window.Minimize()
		case controlMaximize:
			p.Window.Maximize()
		case controlRestore:
			p.Window.Unmaximize()
		case controlClose:
			p.Window.Close()
		}
	})
}

// drawMinimizeGlyph draws a line in the middle of the button.
func drawMinimizeGlyph(p *ui.Painter, r ui.Rect, ink s.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.Line(cx-5, cy, cx+5, cy, 1, ink)
}

// drawMaximizeGlyph draws an outlined square.
func drawMaximizeGlyph(p *ui.Painter, r ui.Rect, ink s.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.Border(ui.Rect{X: cx - 5, Y: cy - 5, W: 10, H: 10}, ink, 1, 0)
}

// drawRestoreGlyph draws two overlapping squares, the front one filled with the button's background so only its outline shows over the back one.
func drawRestoreGlyph(p *ui.Painter, r ui.Rect, ink, bg s.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	back := ui.Rect{X: cx - 3, Y: cy - 5, W: 8, H: 8}
	front := ui.Rect{X: cx - 5, Y: cy - 3, W: 8, H: 8}
	p.Border(back, ink, 1, 0)
	p.Fill(front, bg, 0)
	p.Border(front, ink, 1, 0)
}

// drawCloseGlyph draws a cross.
func drawCloseGlyph(p *ui.Painter, r ui.Rect, ink s.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.StrokePolyline([][2]float32{{cx - 5, cy - 5}, {cx + 5, cy + 5}}, 1, ink)
	p.StrokePolyline([][2]float32{{cx - 5, cy + 5}, {cx + 5, cy - 5}}, 1, ink)
}
