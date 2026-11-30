package app

import (
	"strconv"
	"time"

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

// saveChats writes the conversations now, drafts included, and remembers a
// failure for the sidebar.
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
	state := store.Chats{Selected: selected, Conversations: a.chats}
	if err := a.store.SaveChats(state); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
		return
	}
	a.chatErr = ""
}

// newChat adds a temporary conversation and shows it. It becomes a saved
// conversation when its first message is sent.
func (a *App) newChat() *agent.Conversation {
	a.nextID++
	conv := agent.NewConversation(a.nextID)
	conv.Temporary = true
	if cur := a.current(); cur != nil && cur.ModelProvider != "" && cur.ModelID != "" {
		conv.ModelProvider = cur.ModelProvider
		conv.ModelID = cur.ModelID
	} else if a.availableModel(a.lastModel) {
		conv.ModelProvider = a.lastModel.Provider
		conv.ModelID = a.lastModel.Model
	}
	if cur := a.current(); cur != nil && cur.Workspace != "" {
		conv.Workspace = cur.Workspace
	}
	if conv.Workspace == "" {
		conv.Workspace = a.defaultWorkspace
	}
	a.chats = append(a.chats, conv)
	a.selected = strconv.FormatUint(conv.ID, 10)
	a.saveChats()
	return conv
}

// selectChat shows conv and remembers it. Opening a closed conversation
// from search brings it back to the sidebar.
func (a *App) selectChat(conv *agent.Conversation) {
	a.selected = strconv.FormatUint(conv.ID, 10)
	if conv.Closed {
		conv.Closed = false
	}
	a.saveChats()
}

// saveSelected remembers the conversation the sidebar chose, so the next
// launch opens it: a draft included.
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

// saveDraftText keeps the text typed in a conversation for the next launch,
// as opencode keeps a prompt it has not sent. Typing pauses before the
// write, so a fast typist writes the database once instead of on every key.
func (a *App) saveDraftText(conv *agent.Conversation) {
	if a.dataDir == "" {
		return
	}
	pending := a.view.draftSaves[conv.ID]
	if pending == nil {
		pending = &draftSave{}
		a.view.draftSaves[conv.ID] = pending
	}
	pending.generation++
	generation := pending.generation
	time.AfterFunc(draftDelay, func() {
		a.update(func() {
			if a.closed || a.view.draftSaves[conv.ID] != pending || pending.generation != generation {
				return
			}
			delete(a.view.draftSaves, conv.ID)
			a.writeDraft(conv)
		})
	})
}

// dropDraftSave forgets a draft waiting to be written, as closing its
// conversation does.
func (a *App) dropDraftSave(id uint64) {
	if pending := a.view.draftSaves[id]; pending != nil {
		pending.generation++
		delete(a.view.draftSaves, id)
	}
}

// flushDrafts writes every draft still waiting to be written, as closing the
// window does before the database goes.
func (a *App) flushDrafts() {
	for id, pending := range a.view.draftSaves {
		pending.generation++
		delete(a.view.draftSaves, id)
		if conv := a.conversation(id); conv != nil {
			a.writeDraft(conv)
		}
	}
}

// writeDraft stores a conversation's composer text now.
func (a *App) writeDraft(conv *agent.Conversation) {
	if err := a.openStore(); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
		return
	}
	position := 0
	for i, c := range a.chats {
		if c == conv {
			position = i
			break
		}
	}
	if err := a.store.SaveDraftText(conv, position); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
	}
}

// closeChat hides a conversation. Saved conversations keep their history in
// the database and can be found and reopened through search; temporary ones
// are dropped from memory.
func (a *App) closeChat(id uint64) {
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
	target := a.chats[idx]
	target.Stop()
	a.dropDraftSave(id)
	if target.Temporary {
		a.chats = append(a.chats[:idx], a.chats[idx+1:]...)
		a.view.forget(id)
	} else {
		target.Closed = true
	}
	if a.selected == strconv.FormatUint(id, 10) {
		a.selected = ""
		for i := idx + 1; i < len(a.chats); i++ {
			if !a.chats[i].Closed {
				a.selected = strconv.FormatUint(a.chats[i].ID, 10)
				break
			}
		}
		if a.selected == "" {
			for i := idx - 1; i >= 0; i-- {
				if !a.chats[i].Closed {
					a.selected = strconv.FormatUint(a.chats[i].ID, 10)
					break
				}
			}
		}
	}
	a.saveChats()
}

// send sends text in conv, saves a draft that starts now, and saves the
// conversation once the reply is whole. It reports whether it sent anything.
func (a *App) send(conv *agent.Conversation, text string) bool {
	if conv.ModelProvider == "" || conv.ModelID == "" {
		ref := a.modelRef(conv)
		conv.ModelProvider = ref.Provider
		conv.ModelID = ref.Model
	}
	model := a.modelFor(conv)
	if model == nil {
		model = agent.Demo{Reply: a.text.DemoReply()}
	}
	var tools agent.ToolExecutor
	if a.modelSupportsTools(conv) {
		tools = a.toolRuntime(conv)
	}
	if !conv.Send(text, agent.SendOptions{
		Post:        a.postFor(conv),
		Model:       model,
		Tools:       tools,
		FormatError: a.modelError,
		OnFinish:    func() { a.update(a.saveChats) },
	}) {
		return false
	}
	draft := conv.Temporary
	conv.Temporary = false
	a.saveChats()
	if draft {
		a.rememberWorkspace(conv.Workspace)
	}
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

// current returns the open conversation the sidebar chose, or nil when the
// sidebar has none.
func (a *App) current() *agent.Conversation {
	for _, conv := range a.chats {
		if strconv.FormatUint(conv.ID, 10) == a.selected && !conv.Closed {
			return conv
		}
	}
	return nil
}
