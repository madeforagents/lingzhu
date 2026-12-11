package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// QuietTextInput draws a single-line text input as a field on the panel with a hairline edge, without the accent border or focus ring it shows while focused. Its caret still marks the focus.
func QuietTextInput(value *ui.Signal[string]) *ui.TextInputElement {
	in := ui.TextInputBase(value)
	in.Style(
		s.Height(30), s.Padding(4.5, 9), s.Radius(6),
		s.Background(panelColor.Get),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.BorderColor(s.Palette.BorderStrong)),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 1.5, Color: softShadow}),
	)
	in.FocusRing(false)
	return in
}
