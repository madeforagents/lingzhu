package components

import "github.com/egoist/mygo/ui"

// MenuSurface is the face of a popup menu in the app's dropdown colors,
// OpenCode's layer-01: a step above the window in both appearances.
func MenuSurface(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.Hex("#3a3a3a")
	}
	return ui.Hex("#eeeeee")
}

// MenuPanel styles a drawn menu's panel as OpenCode's compact dropdown: a
// 6px card with a hairline ring and a soft floating shadow.
func MenuPanel(c *ui.Context, panel ui.Element) {
	t := c.Theme()
	panel.Background(MenuSurface(t)).
		Border(1, t.Text.Alpha(0.10)).
		Radius(6).
		Padding(2).
		NoShadow()
	if t.Dark {
		panel.Shadow(0, 6, 18, 0, ui.RGBA(0, 0, 0, 0.45))
	} else {
		panel.Shadow(0, 6, 18, 0, ui.RGBA(0, 0, 0, 0.10))
	}
}

// MenuItem styles a drawn menu's row as OpenCode's dropdown item: 28px
// high, 4px corners and a faint neutral overlay while highlighted, rather
// than the theme's accent.
func MenuItem(c *ui.Context, item ui.Element) {
	t := c.Theme()
	item.Height(28).Padding(0, 10).Radius(4)
	if !item.Highlighted() {
		return
	}
	alpha := float32(0.04)
	if t.Dark {
		alpha = 0.06
	}
	item.Background(t.Text.Alpha(alpha)).TextColor(t.Text)
}
