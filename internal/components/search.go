package components

import "github.com/egoist/mygo/ui"

// SearchFieldProps is a search field: the query it edits, what it says
// while empty, and what closing it does.
type SearchFieldProps struct {
	Text        *string
	Placeholder string
	// Label names the search field, and CloseLabel its close button, for
	// assistive technology.
	Label      string
	CloseLabel string
	// Height is the row's, 28 when zero.
	Height float32
	// OnKey sees every key before the field does, and takes those it
	// reports true for, as the arrows and Enter of a search dialog.
	OnKey   func(k ui.TextKey) bool
	OnClose func()
}

// SearchField draws a quiet search row: a magnifier, the query, and a
// close button. Escape closes it too.
func SearchField(c *ui.Context, p SearchFieldProps) {
	t := c.Theme()
	height := p.Height
	if height == 0 {
		height = 28
	}
	ui.Row(c).
		FillWidth().
		Height(height).
		PaddingX(6).
		Gap(6).
		Radius(6).
		Children(func() {
			icon := ui.Box(c).Size(16, 16).AccessHidden(true)
			icon.Draw(func(painter *ui.Painter, r ui.Rect) {
				drawSearchGlyph(painter, r, t.TextMuted)
			})
			in := ui.TextInputBase(c, p.Text).
				Grow(1).
				MinHeight(0).
				FontSize(13).
				Placeholder(p.Placeholder).
				PlaceholderColor(t.Text.Alpha(0.5)).
				Label(p.Label).
				AutoFocus()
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
			close := ui.ButtonBase(c).
				Size(18, 18).
				Radius(4).
				Label(p.CloseLabel)
			close.Background(ui.Transparent)
			if close.Hovered() {
				close.Background(t.Text.Alpha(0.06))
			}
			close.Draw(func(painter *ui.Painter, r ui.Rect) {
				drawCloseGlyph(painter, r, t.TextMuted)
			})
			if close.Clicked() && p.OnClose != nil {
				p.OnClose()
			}
		})
}
