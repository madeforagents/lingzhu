package app

import (
	"strconv"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/storage/store"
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
	a.queues.Reset()
	if len(state.Conversations) == 0 {
		return
	}
	a.chats = state.Conversations
	a.nextID = 0
	for _, conv := range a.chats {
		if conv.ID > a.nextID {
			a.nextID = conv.ID
		}
		if len(conv.Queued) > 0 {
			a.queues.Pause(conv.ID)
		}
	}
	a.selected = strconv.FormatUint(state.Selected, 10)
	if !a.selectedOpen() {
		a.selected = a.firstOpenID()
	}
}

// selectedOpen reports whether the sidebar's choice is an open conversation.
func (a *App) selectedOpen() bool {
	for _, conv := range a.chats {
		if strconv.FormatUint(conv.ID, 10) == a.selected {
			return !conv.Closed
		}
	}
	return false
}

// firstOpenID is the first conversation the sidebar shows, or empty.
func (a *App) firstOpenID() string {
	for _, conv := range a.chats {
		if !conv.Closed {
			return strconv.FormatUint(conv.ID, 10)
		}
	}
	return ""
}

// saveChats writes conversation metadata and the selection now, remembering a failure for the sidebar.
func (a *App) saveChats() {
	if a.dataDir == "" {
		return
	}
	if err := a.openStore(); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
		return
	}
	var selected uint64
	if current := a.current(); current != nil && !current.Closed {
		selected = current.ID
	}
	conversations := make([]*agent.Conversation, len(a.chats))
	for i, conv := range a.chats {
		if conv.Busy() {
			conversations[i] = conv.View()
		} else {
			conversations[i] = conv
		}
	}
	state := store.Chats{Selected: selected, Conversations: conversations}
	if err := a.store.SaveChatsMeta(state); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
		return
	}
	a.chatErr = ""
}

// saveQueues writes the queued prompts without reading recent messages or compaction state.
func (a *App) saveQueues() {
	if a.dataDir == "" {
		return
	}
	if err := a.openStore(); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
		return
	}
	for _, conv := range a.chats {
		if err := a.store.SaveQueued(conv.ID, conv.Queued); err != nil {
			a.chatErr = a.text.ErrSaveChats() + err.Error()
			return
		}
	}
	a.chatErr = ""
}

// saveMessageNow saves one message snapshot, off the UI thread when a window runs.
func (a *App) saveMessageNow(convID uint64, position int, message *agent.Message) {
	a.storeMessage(convID, position, message)
}

// saveMessageAt writes one message of conv synchronously.
func (a *App) saveMessageAt(conv *agent.Conversation, position int) {
	if conv == nil || conv.Busy() || position < 0 || position >= len(conv.Messages) {
		return
	}
	a.saveMessageNow(conv.ID, position, conv.Messages[position])
}

// lastMessagePosition returns the index of conv's last message, or -1.
func lastMessagePosition(conv *agent.Conversation) int {
	if conv == nil || len(conv.Messages) == 0 {
		return -1
	}
	return len(conv.Messages) - 1
}

// replaceMessages writes all of conv's messages and drops rows it no longer holds.
func (a *App) replaceMessages(conv *agent.Conversation) {
	if a.dataDir == "" || conv == nil {
		return
	}
	a.flushPersist()
	if err := a.openStore(); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
		return
	}
	if err := a.store.ReplaceMessages(conv.ID, conv.Messages); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
	}
}

// deleteMessagesFrom removes conv's messages from firstID upward.
func (a *App) deleteMessagesFrom(convID, firstID uint64) {
	if a.dataDir == "" {
		return
	}
	a.flushPersist()
	if err := a.openStore(); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
		return
	}
	if err := a.store.DeleteMessagesFrom(convID, firstID); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
	}
}

// saveMessage schedules one streaming stage of a message for the UI thread, so a reply that crashes keeps every part that reached a boundary.
func (a *App) saveMessage(convID uint64, position int, message *agent.Message) {
	if a.dataDir == "" || message == nil {
		return
	}
	a.postEvent(messageSavedEvent{convID: convID, position: position, message: message})
}

// writeMessage saves one message snapshot when its UI-thread event applies.
func (a *App) writeMessage(convID uint64, position int, message *agent.Message) {
	a.storeMessage(convID, position, message)
}

// storeMessage writes a message snapshot now in tests or queues it for the persistence worker when a window runs.
func (a *App) storeMessage(convID uint64, position int, message *agent.Message) {
	if a.dataDir == "" || message == nil || a.conversation(convID) == nil {
		return
	}
	if err := a.openStore(); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
		return
	}
	if a.Win == nil || a.persist == nil {
		if err := a.store.SaveMessage(convID, position, message); err != nil {
			a.chatErr = a.text.ErrSaveChats() + err.Error()
		}
		return
	}
	a.persist.post(persistTask{kind: persistMessage, convID: convID, position: position, message: message, store: a.store})
}

// saveStep schedules one model call snapshot for the UI thread, so compaction and chat calls are recorded even when they produce no assistant message.
func (a *App) saveStep(convID uint64, step *agent.Step) {
	if a.dataDir == "" || step == nil {
		return
	}
	a.postEvent(stepSavedEvent{convID: convID, step: step})
}

// writeStep saves one model call snapshot when its UI-thread event applies.
func (a *App) writeStep(convID uint64, step *agent.Step) {
	a.storeStep(convID, step)
}

// storeStep writes a model call snapshot now in tests or queues it for the persistence worker when a window runs.
func (a *App) storeStep(convID uint64, step *agent.Step) {
	if a.dataDir == "" || step == nil || a.conversation(convID) == nil {
		return
	}
	if err := a.openStore(); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
		return
	}
	if a.Win == nil || a.persist == nil {
		if err := a.store.SaveStep(convID, step); err != nil {
			a.chatErr = a.text.ErrSaveChats() + err.Error()
		}
		return
	}
	a.persist.post(persistTask{kind: persistStep, convID: convID, step: step, store: a.store})
}

// saveSelected remembers the conversation the sidebar chose, so the next launch opens it: a draft included.
func (a *App) saveSelected() {
	if a.dataDir == "" {
		return
	}
	if err := a.openStore(); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
		return
	}
	var id uint64
	if current := a.current(); current != nil {
		id = current.ID
	}
	if err := a.store.SaveSelected(id); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
	}
}
