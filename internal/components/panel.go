package components

import "github.com/egoist/mygo/ui"

// Panel draws opened content one level below its row: the theme's surface, a small radius and compact padding.
func Panel(c *ui.Context, children func()) ui.Element {
	t := c.Theme()
	panel := ui.Column(c).
		FillWidth().
		Padding(6, 8).
		Gap(6).
		Radius(6).
		Background(t.Surface)
	panel.Children(children)
	return panel
}
