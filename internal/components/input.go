package components

import "github.com/egoist/mygo/ui"

// QuietTextInput draws a single-line text input with the theme's field look,
// without the accent border or focus ring it shows while focused. Its caret
// still marks the focus.
func QuietTextInput(c *ui.Context, value *string) ui.Element {
	t := c.Theme()
	in := ui.TextInputBase(c, value).
		Padding(t.Space(1.5), t.Space(2.5)).
		Radius(t.Radius).
		Background(t.Surface).
		Border(1, t.Border).
		FocusRing(false)
	if in.Hovered() {
		in.BorderColor(t.Border.Mix(t.Text, 0.25))
	}
	return in
}
