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
	// Theme is the appearance theme's name; changing it repaints the window at once.
	Theme *ui.Signal[string]
}

// Root builds the window: its title bar on the page, the conversations beside the chat panel, and the dialogs over them.
func Root(props RootProps) {
	c := ui.Current()
	variant := ""
	if props.Theme != nil {
		variant = props.Theme.Peek()
	}
	components.SetVariant(variant)
	c.SetThemes(components.ThemeVariant(ui.LightTheme(), variant), components.ThemeVariant(ui.DarkTheme(), variant))
	if props.Theme != nil {
		ui.Watch(props.Theme.Get, func(value, _ string) {
			components.SetVariant(value)
			c.SetThemes(components.ThemeVariant(ui.LightTheme(), value), components.ThemeVariant(ui.DarkTheme(), value))
		})
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		components.TitleBar(props.TitleBar)
		ui.Row().Style(s.Grow(1), s.Padding(8), s.Gap(8)).Children(func() {
			props.Body()
		})
		props.Dialogs()
	})
}
