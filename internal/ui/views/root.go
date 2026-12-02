package views

import (
	"lingzhu/internal/ui/components"

	"github.com/egoist/mygo/ui"
)

// RootProps is the window's title bar and the sections the app draws inside it.
type RootProps struct {
	TitleBar components.TitleBarProps
	Body     func(*ui.Context)
	Dialogs  func(*ui.Context)
}

// Root builds the window: its title bar, the conversations beside the chat, and the dialogs over them.
func Root(c *ui.Context, props RootProps) {
	c.SetTheme(components.Theme(c.Theme()))
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		components.TitleBar(c, props.TitleBar)
		ui.Row(c).Grow(1).Children(func() {
			props.Body(c)
		})
		props.Dialogs(c)
	})
}
