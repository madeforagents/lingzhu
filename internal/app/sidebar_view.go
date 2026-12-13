package app

import (
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// sidebar draws the conversation list: search and a new chat above, the conversations, and settings below.
func (a *App) sidebar() {
	ui.Watch(a.view.rev.Get, func(_, _ uint64) {
		a.view.selectedSig.Set(a.selected)
	})
	views.Sidebar(views.SidebarProps{
		Rev:  a.view.rev,
		Text: a.text,
		Chats: func() []views.SidebarChat {
			a.view.rev.Get()
			out := make([]views.SidebarChat, 0, len(a.chats))
			for _, conv := range a.chats {
				if conv.Closed {
					continue
				}
				out = append(out, views.SidebarChat{
					ID:    conv.ID,
					Title: a.chatTitle(conv),
					Busy:  conv.Busy(),
				})
			}
			return out
		},
		Selected: a.view.selectedSig,
		Error: func() string {
			a.view.rev.Get()
			return a.chatErr
		},
		OnSelected:    a.selectChatID,
		OnSearch:      a.openSearch,
		OnNewChat:     func() { a.newChat() },
		OnPreferences: a.openPreferences,
		OnAppearance:  func() { a.view.appearanceOpen.Set(true) },
		OnSettings:    a.openSettings,
		OnMCPSettings: a.openMCPSettings,
		OnCloseChat:   a.closeChat,
		OnRenameChat:  a.openRename,
		OnForkChat:    func(id uint64) { a.forkChat(id, 0) },
		OnExportChat:  a.exportChat,
		OnDeleteChat:  a.confirmDeleteChat,
	})
}
