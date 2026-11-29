package app

import (
	"strconv"

	"lingzhu/internal/agent"
	"lingzhu/internal/store"
)

// loadChats reads the conversations the last run kept.
func (a *App) loadChats() {
	if a.dataDir == "" {
		return
	}
	if err := a.openStore(); err != nil {
		a.chatErr = a.text.ErrLoadChats() + err.Error()
		return
	}
	state, err := a.store.LoadChats()
	if err != nil {
		a.chatErr = a.text.ErrLoadChats() + err.Error()
		return
	}
	if len(state.Conversations) == 0 {
		return
	}
	a.chats = state.Conversations
	a.nextID = 0
	for _, conv := range a.chats {
		if conv.ID > a.nextID {
			a.nextID = conv.ID
		}
	}
	a.selected = strconv.FormatUint(state.Selected, 10)
	if !a.selectedExists() {
		a.selected = strconv.FormatUint(a.chats[0].ID, 10)
	}
}

// saveChats writes the conversations now, and remembers a failure for the
// sidebar.
func (a *App) saveChats() {
	if a.dataDir == "" {
		return
	}
	if err := a.openStore(); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
		return
	}
	state := store.Chats{Selected: a.current().ID, Conversations: a.chats}
	if err := a.store.SaveChats(state); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
		return
	}
	a.chatErr = ""
}

// selectedExists reports whether the sidebar's choice is one of the
// conversations.
func (a *App) selectedExists() bool {
	for _, conv := range a.chats {
		if strconv.FormatUint(conv.ID, 10) == a.selected {
			return true
		}
	}
	return false
}

// newChat adds a conversation and shows it. It starts with the model the
// conversation it follows used.
func (a *App) newChat() *agent.Conversation {
	a.nextID++
	conv := agent.NewConversation(a.nextID)
	if cur := a.current(); cur != nil && cur.ModelProvider != "" && cur.ModelID != "" {
		conv.ModelProvider = cur.ModelProvider
		conv.ModelID = cur.ModelID
	}
	a.chats = append(a.chats, conv)
	a.selected = strconv.FormatUint(conv.ID, 10)
	a.saveChats()
	return conv
}

// selectChat shows conv and remembers it.
func (a *App) selectChat(conv *agent.Conversation) {
	a.selected = strconv.FormatUint(conv.ID, 10)
	a.saveChats()
}

// deleteChat removes a conversation and chooses another.
func (a *App) deleteChat(id uint64) {
	if len(a.chats) <= 1 {
		return
	}
	idx := -1
	for i, conv := range a.chats {
		if conv.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	a.chats[idx].Stop()
	a.chats = append(a.chats[:idx], a.chats[idx+1:]...)
	if a.selected == strconv.FormatUint(id, 10) {
		if idx >= len(a.chats) {
			idx = len(a.chats) - 1
		}
		a.selected = strconv.FormatUint(a.chats[idx].ID, 10)
	}
	a.saveChats()
}

// send sends text in conv, and saves the conversation once the reply is
// whole. It reports whether it sent anything.
func (a *App) send(conv *agent.Conversation, text string) bool {
	model := a.modelFor(conv)
	if model == nil {
		model = agent.Demo{Reply: a.text.DemoReply()}
	}
	if !conv.Send(text, a.postFor(conv), model) {
		return false
	}
	a.saveChats()
	return true
}

// chatTitle is what the sidebar and the chat header call a conversation:
// its first message, or a new chat until it has one.
func (a *App) chatTitle(conv *agent.Conversation) string {
	if conv.Title != "" {
		return conv.Title
	}
	return a.text.NewChatTitle()
}

// stop ends the reply that is streaming in conv.
func (a *App) stop(conv *agent.Conversation) {
	conv.Stop()
	a.saveChats()
}

// current returns the conversation the sidebar chose.
func (a *App) current() *agent.Conversation {
	if len(a.chats) == 0 {
		return nil
	}
	for _, conv := range a.chats {
		if strconv.FormatUint(conv.ID, 10) == a.selected {
			return conv
		}
	}
	return a.chats[0]
}
