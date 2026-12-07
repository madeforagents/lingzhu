package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MenuSurface is the face of a popup menu in the app's dropdown colors, OpenCode's layer-01: a step above the window in both appearances.
func MenuSurface(t *ui.Theme) s.Color {
	if t.Dark {
		return s.Hex("#3a3a3a")
	}
	return s.Hex("#eeeeee")
}

// MenuPanelStyle styles a drawn menu's panel as OpenCode's compact dropdown: a 6px card with a hairline ring and a soft floating shadow.
func MenuPanelStyle(t *ui.Theme) s.Attr {
	shadow := s.RGBA(0, 0, 0, 0.10)
	if t.Dark {
		shadow = s.RGBA(0, 0, 0, 0.45)
	}
	return s.Of(
		s.Background(MenuSurface(t)),
		s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.10)),
		s.Radius(6), s.Padding(2),
		s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 18, Color: shadow}),
	)
}

// MenuPanel styles a drawn menu's panel as OpenCode's compact dropdown.
func MenuPanel(panel ui.Element) {
	panel.Style(MenuPanelStyle(ui.Current().Theme()))
}

// MenuItemStyle styles a drawn menu's row as OpenCode's dropdown item: 28px high, 4px corners and a faint neutral overlay while highlighted, rather than the theme's accent.
func MenuItemStyle(t *ui.Theme) s.Attr {
	alpha := float32(0.04)
	if t.Dark {
		alpha = 0.06
	}
	return s.Of(
		s.Height(28), s.Padding(0, 10), s.Radius(4),
		s.Focused(s.Background(s.Palette.Text.Alpha(alpha)), s.TextColor(s.Palette.Text)),
	)
}

// MenuItem styles a drawn menu's row as OpenCode's dropdown item.
func MenuItem(item ui.Element) {
	item.Style(MenuItemStyle(ui.Current().Theme()))
}
