package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MenuSurface is the face of a popup menu in the app's dropdown colors, OpenCode's layer-01: a step above the window in both appearances.
func MenuSurface() s.Color {
	return s.LightDark(s.Hex("#eeeeee"), s.Hex("#3a3a3a"))
}

// MenuPanelStyle styles a drawn menu's panel as OpenCode's compact dropdown: a 6px card with a hairline ring and a soft floating shadow.
func MenuPanelStyle() s.Attr {
	return s.Of(
		s.Background(MenuSurface()),
		s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.10)),
		s.Radius(6), s.Padding(2),
		s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 18, Color: s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(0, 0, 0, 0.45))}),
	)
}

// MenuPanel styles a drawn menu's panel as OpenCode's compact dropdown.
func MenuPanel(panel ui.Element) {
	panel.Style(MenuPanelStyle())
}

// MenuItemStyle styles a drawn menu's row as OpenCode's dropdown item: 28px high, 4px corners and a faint neutral overlay while highlighted, rather than the theme's accent.
func MenuItemStyle() s.Attr {
	return s.Of(
		s.Height(28), s.Padding(0, 10), s.Radius(4),
		s.Focused(s.Background(s.LightDark(s.Palette.Text.Alpha(0.04), s.Palette.Text.Alpha(0.06))), s.TextColor(s.Palette.Text)),
	)
}

// MenuItem styles a drawn menu's row as OpenCode's dropdown item.
func MenuItem(item ui.Element) {
	item.Style(MenuItemStyle())
}
