package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SearchFieldProps is a search field: the query it edits, what it says while empty, and what closing it does.
type SearchFieldProps struct {
	Text        *ui.Signal[string]
	Placeholder string
	// Label names the search field, and CloseLabel its close button, for assistive technology.
	Label      string
	CloseLabel string
	// Height is the row's, 28 when zero.
	Height float32
	// OnKey sees every key before the field does, and takes those it reports true for, as the arrows and Enter of a search dialog.
	OnKey   func(k ui.TextKey) bool
	OnClose func()
}

// SearchField draws a quiet search row: a magnifier, the query, and a close button. Escape closes it too.
func SearchField(p SearchFieldProps) {
	height := p.Height
	if height == 0 {
		height = 28
	}
	ui.Row().
		Style(s.Width(s.Fill), s.Height(height), s.Padding(0, 6), s.Gap(6), s.Radius(6)).
		Children(func() {
			icon := ui.Box().Style(s.Width(16), s.Height(16)).AccessHidden(true)
			icon.Draw(func(painter *ui.Painter, r ui.Rect) {
				drawSearchGlyph(painter, r, s.Palette.TextMuted)
			})
			in := ui.TextInputBase(p.Text).
				Placeholder(p.Placeholder)
			in.Label(p.Label)
			in.AutoFocus()
			in.OnTextKey(func(k ui.TextKey) bool {
				if p.OnKey != nil && p.OnKey(k) {
					return true
				}
				if k.Key != ui.KeyEscape {
					return false
				}
				if p.OnClose != nil {
					p.OnClose()
				}
				return true
			})
			in.Style(
				s.Grow(1), s.MinHeight(0), s.FontSize(13),
				s.PlaceholderColor(s.Palette.Text.Alpha(0.5)),
			)
			close := ui.ButtonBase().
				Style(
					s.Width(18), s.Height(18), s.Radius(4), s.Background(s.Transparent),
					s.Hover(s.Background(s.Palette.Text.Alpha(0.06))),
				).
				Label(p.CloseLabel)
			close.Draw(func(painter *ui.Painter, r ui.Rect) {
				drawCloseGlyph(painter, r, s.Palette.TextMuted)
			})
			close.OnClick(func() {
				if p.OnClose != nil {
					p.OnClose()
				}
			})
		})
}
