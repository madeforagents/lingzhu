package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// QuietTextInput draws a single-line text input with the theme's field look, without the accent border or focus ring it shows while focused. Its caret still marks the focus.
func QuietTextInput(value *ui.Signal[string]) *ui.TextInputElement {
	in := ui.TextInputBase(value)
	in.Style(
		s.Padding(4.5, 7.5), s.Radius(8),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.BorderColor(s.Palette.BorderStrong)),
	)
	in.FocusRing(false)
	return in
}
