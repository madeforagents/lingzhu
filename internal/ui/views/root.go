package views

import (
	"lingzhu/internal/ui/components"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RootProps is the window's title bar and the sections the app draws inside it.
type RootProps struct {
	TitleBar components.TitleBarProps
	Body     func()
	Dialogs  func()
}

// Root builds the window: its title bar, the conversations beside the chat, and the dialogs over them.
func Root(props RootProps) {
	c := ui.Current()
	c.SetThemes(components.Theme(ui.LightTheme()), components.Theme(ui.DarkTheme()))

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		components.TitleBar(props.TitleBar)
		ui.Row().Style(s.Grow(1)).Children(func() {
			props.Body()
		})
		props.Dialogs()
	})
}
