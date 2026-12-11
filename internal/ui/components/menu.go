package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MenuPanelStyle styles a drawn menu's panel as OpenCode's compact dropdown: a 6px card with a hairline ring and a soft floating shadow. A menu's style must be constant, so it takes the raised color as it is now.
func MenuPanelStyle() s.Attr {
	return s.Of(
		s.Background(raisedColor.Peek()),
		s.Radius(6), s.Padding(2),
		Floating(),
	)
}

// MenuPanel styles a drawn menu's panel as OpenCode's compact dropdown.
func MenuPanel(panel ui.Element) {
	panel.Style(MenuPanelStyle())
}

// MenuItemStyle styles a drawn menu's row as OpenCode's dropdown item: 28px high, 4px corners and a faint neutral overlay while highlighted, rather than the theme's accent.
func MenuItemStyle() s.Attr {
	return s.Of(
		s.Height(28), s.Padding(0, 10), s.Radius(4), s.FontSize(13),
		s.Focused(s.Background(OverlayHover()), s.TextColor(s.Palette.Text)),
	)
}

// MenuItem styles a drawn menu's row as OpenCode's dropdown item.
func MenuItem(item ui.Element) {
	item.Style(MenuItemStyle())
}
