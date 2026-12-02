package app

import (
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// View builds the window: its title bar, the conversations beside the chat.
func (a *App) View(c *ui.Context) {
	a.view.sync(a.chats)
	views.Root(c, views.RootProps{
		TitleBar: components.TitleBarProps{
			Title:         "Lingzhu Agent",
			Window:        a.Win,
			MinimizeLabel: a.text.WindowMinimize(),
			MaximizeLabel: a.text.WindowMaximize(),
			RestoreLabel:  a.text.WindowRestore(),
			CloseLabel:    a.text.WindowClose(),
		},
		Body: func(c *ui.Context) {
			a.sidebar(c)
			a.chat(c)
		},
		Dialogs: func(c *ui.Context) {
			a.searchDialog(c)
			a.settingsDialog(c)
			a.modelPickerDialog(c)
			a.permissionDialog(c)
			a.questionDialog(c)
			a.appearanceDialog(c)
			a.preferencesDialog(c)
		},
	})
}
