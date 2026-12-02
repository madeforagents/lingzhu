package app

import (
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// sidebar draws the conversation list: search and a new chat above, the conversations, and settings below.
func (a *App) sidebar(c *ui.Context) {
	selected := a.selected
	views.Sidebar(c, views.SidebarProps{
		Text:          a.text,
		Chats:         a.chats,
		Selected:      &selected,
		Error:         a.chatErr,
		Title:         a.chatTitle,
		OnSelected:    a.selectChatID,
		OnSearch:      a.openSearch,
		OnNewChat:     func() { a.newChat() },
		OnPreferences: a.openPreferences,
		OnAppearance:  func() { a.view.appearanceOpen = true },
		OnSettings:    a.openSettings,
		OnCloseChat:   a.closeChat,
	})
}
