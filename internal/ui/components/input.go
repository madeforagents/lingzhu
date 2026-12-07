package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// QuietTextInput draws a single-line text input with the theme's field look, without the accent border or focus ring it shows while focused. Its caret still marks the focus.
func QuietTextInput(value *ui.Signal[string]) *ui.TextInputElement {
	t := ui.Current().Theme()
	in := ui.TextInputBase(value)
	in.Style(
		s.Padding(t.Space(1.5), t.Space(2.5)), s.Radius(t.Radius),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.BorderColor(s.Palette.BorderStrong)),
	)
	in.FocusRing(false)
	return in
}
