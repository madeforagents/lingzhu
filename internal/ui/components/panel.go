package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// Panel draws opened content one level below its row: the theme's surface, a small radius and compact padding.
)

func Panel(children func()) ui.Element {
	panel := ui.Column().
		Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(6), s.Radius(6), s.Background(s.Palette.
			Surface))
	panel.Children(children)
	return panel
}
