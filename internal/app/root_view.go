package app

import (
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// View builds the window: its title bar, the conversations beside the chat.
func (a *App) View() {
	a.view.sync(a.chats)
	if a.view.md.Theme == nil {
		a.view.md.Theme = components.MarkdownTheme()
	}
	if a.view.mdReasoning.Theme == nil {
		a.view.mdReasoning.Theme = components.MutedMarkdownTheme()
	}
	ui.Shortcut(ui.Ctrl, ui.KeyK, a.openSearch)
	ui.Shortcut(ui.Cmd, ui.KeyK, a.openSearch)
	ui.Shortcut(ui.Ctrl, ui.KeyF, a.openFind)
	ui.Shortcut(ui.Cmd, ui.KeyF, a.openFind)
	ui.Shortcut(ui.Alt, ui.KeyUp, func() { a.jumpMessage(-1) })
	ui.Shortcut(ui.Alt, ui.KeyDown, func() { a.jumpMessage(1) })
	ui.Shortcut(ui.Ctrl, ui.KeyN, func() { a.newChat() })
	ui.Shortcut(ui.Cmd, ui.KeyN, func() { a.newChat() })
	ui.Shortcut(ui.Cmd, ui.KeyComma, a.openPreferences)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyM, func() {
		if conv := a.current(); conv != nil {
			a.openModelPicker(conv)
		}
	})
	views.Root(views.RootProps{
		Theme: a.view.theme,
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
				func() string { return a.view.language.Get() },
				func(string) {
					a.sidebar()
					a.chat()
				},
			)
		},
		Dialogs: func() {
			ui.DynamicOn(
				func() string { return a.view.language.Get() },
				func(string) {
					a.searchDialog()
					a.settingsDialog()
					a.modelPickerDialog()
					a.permissionDialog()
					a.questionDialog()
					a.secretDialog()
					a.appearanceDialog()
					a.preferencesDialog()
					a.mcpSettingsDialog()
					a.renameDialog()
				},
			)
		},
	})
}
