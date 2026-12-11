package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Dialog styles a dialog's panel as OpenCode's dialog: a 12px card with a floating shadow, on the raised layer or, for a large one, on the panel.
func Dialog(panel ui.Element, width float32, large bool) {
	background := raisedColor.Get
	if large {
		background = panelColor.Get
	}
	panel.Style(s.Of(
		s.Width(width), s.MaxWidth(width), s.Padding(16), s.Gap(12), s.Radius(12),
		s.Background(background), s.BorderWidth(0),
		Overlay(),
	))
}

// DialogHeader draws a dialog's title and the button that closes it, when it has one.
func DialogHeader(title, closeLabel string, onClose func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(title).Style(s.FontSize(15), s.FontWeight(530), s.Grow(1))
		if onClose != nil {
			IconButton(IconButtonProps{Icon: "x", Label: closeLabel, Size: 20, OnClick: onClose})
		}
	})
}
