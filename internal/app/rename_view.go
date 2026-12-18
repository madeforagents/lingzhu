package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo"
)

// openRename asks for a conversation's new title.
func (a *App) openRename(id uint64) {
	conv := a.conversation(id)
	if conv == nil {
		return
	}
	a.view.renameID = id
	a.view.renameDraft.Set(a.chatTitle(conv))
	a.view.rename.Set(true)
}

// renameDialog shows the rename dialog over the window.
func (a *App) renameDialog() {
	views.RenameDialog(views.RenameProps{
		Open:  a.view.rename,
		Text:  a.text,
		Draft: a.view.renameDraft,
		OnSave: func(title string) {
			a.renameChat(a.view.renameID, title)
		},
		OnClose: func() { a.view.rename.Set(false) },
	})
}

// confirmDeleteChat asks before deleting a conversation for good, through the system's message dialog.
func (a *App) confirmDeleteChat(id uint64) {
	conv := a.conversation(id)
	if conv == nil || a.Win == nil {
		return
	}
	win := a.Win
	message := a.text.DeleteChatMessage(a.chatTitle(conv))
	deleteLabel := a.text.DeleteChatForever()
	cancelLabel := a.text.Close()
	go func() {
		result, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:             win,
			Type:               mygo.MessageWarning,
			Message:            message,
			Buttons:            []string{deleteLabel, cancelLabel},
			DefaultButton:      1,
			CancelButton:       1,
			DestructiveButtons: []int{0},
		})
		if err != nil || result.Button != 0 {
			return
		}
		a.postEvent(deleteChatConfirmedEvent{id: id})
	}()
}

// confirmUndoFrom asks before rolling a conversation back, through the system's message dialog.
func (a *App) confirmUndoFrom(conv *agent.Conversation, messageID uint64) {
	if a.Win == nil {
		return
	}
	win := a.Win
	message := a.text.UndoConfirmMessage()
	undoLabel := a.text.UndoFromHere()
	cancelLabel := a.text.Close()
	convID := conv.ID
	go func() {
		result, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:             win,
			Type:               mygo.MessageWarning,
			Message:            message,
			Buttons:            []string{undoLabel, cancelLabel},
			DefaultButton:      1,
			CancelButton:       1,
			DestructiveButtons: []int{0},
		})
		if err != nil || result.Button != 0 {
			return
		}
		a.postEvent(undoConfirmedEvent{convID: convID, messageID: messageID})
	}()
}
