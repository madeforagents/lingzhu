package app

import (
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// View builds the window: its title bar, the conversations beside the chat.
func (a *App) View() {
	a.view.sync(a.chats)
	views.Root(views.RootProps{
		TitleBar: components.TitleBarProps{
			Title:         "Lingzhu Agent",
			Window:        a.Win,
			MinimizeLabel: a.text.WindowMinimize(),
			MaximizeLabel: a.text.WindowMaximize(),
			RestoreLabel:  a.text.WindowRestore(),
			CloseLabel:    a.text.WindowClose(),
		},
		Body: func() {
			ui.DynamicOn(
				func() string {
					a.view.rev.Get()
					return a.language
				},
				func(string) {
					a.sidebar()
					a.chat()
				},
			)
		},
		Dialogs: func() {
			ui.DynamicOn(
				func() string {
					a.view.rev.Get()
					return a.language
				},
				func(string) {
					a.searchDialog()
					a.settingsDialog()
					a.modelPickerDialog()
					a.permissionDialog()
					a.questionDialog()
					a.appearanceDialog()
					a.preferencesDialog()
				},
			)
		},
	})
}
