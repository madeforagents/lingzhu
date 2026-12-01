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
	a.pausedQueues = map[uint64]bool{}
	a.steerQueues = map[uint64]string{}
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
			a.pausedQueues[conv.ID] = true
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

// saveChats writes the conversations now, drafts included, and remembers a failure for the sidebar.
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

// saveMessage writes one streaming stage of a message on the UI thread, so a reply that crashes keeps every part that reached a boundary.
func (a *App) saveMessage(convID uint64, position int, message *agent.Message) {
	if a.dataDir == "" {
		return
	}
	a.update(func() {
		if a.closed {
			return
		}
		if err := a.openStore(); err != nil {
			a.chatErr = a.text.ErrSaveChats() + err.Error()
			return
		}
		if err := a.store.SaveMessage(convID, position, message); err != nil {
			a.chatErr = a.text.ErrSaveChats() + err.Error()
		}
	})
}

// saveStep writes one model call on the UI thread, so compaction and chat calls are recorded even when they produce no assistant message.
func (a *App) saveStep(convID uint64, step *agent.Step) {
	if a.dataDir == "" {
		return
	}
	a.update(func() {
		if a.closed {
			return
		}
		if err := a.openStore(); err != nil {
			a.chatErr = a.text.ErrSaveChats() + err.Error()
			return
		}
		if err := a.store.SaveStep(convID, step); err != nil {
			a.chatErr = a.text.ErrSaveChats() + err.Error()
		}
	})
}

// newChat adds a temporary conversation and shows it. It becomes a saved conversation when its first message is sent.
func (a *App) newChat() *agent.Conversation {
	a.nextID++
	conv := agent.NewConversation(a.nextID)
	conv.Temporary = true
	if cur := a.current(); cur != nil && cur.ModelProvider != "" && cur.ModelID != "" {
		conv.ModelProvider = cur.ModelProvider
		conv.ModelID = cur.ModelID
		conv.ReasoningEffort = cur.ReasoningEffort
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

// selectChat shows conv and remembers it. Opening a closed conversation from search brings it back to the sidebar.
func (a *App) selectChat(conv *agent.Conversation) {
	a.selected = strconv.FormatUint(conv.ID, 10)
	if conv.Closed {
		conv.Closed = false
	}
	a.saveChats()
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

// saveDraftText saves a conversation's composer text after typing pauses, so a fast typist writes once.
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

// dropDraftSave forgets a draft waiting to be written, as closing its conversation does.
func (a *App) dropDraftSave(id uint64) {
	if pending := a.view.draftSaves[id]; pending != nil {
		pending.generation++
		delete(a.view.draftSaves, id)
	}
}

// flushDrafts writes every draft still waiting to be written, as closing the window does before the database goes.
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

// closeChat hides a conversation. Saved conversations keep their history in the database and can be found and reopened through search; temporary ones are dropped from memory.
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
	target.Queued = nil
	delete(a.pausedQueues, id)
	delete(a.steerQueues, id)
	delete(a.pendingNotices, id)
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

// send sends text in conv, saves the draft and the finished reply, and continues a test send's queue.
func (a *App) send(conv *agent.Conversation, text string) bool {
	if a.modelFor(conv) == nil {
		a.openModelPicker(conv)
		return false
	}
	if conv.ModelProvider == "" || conv.ModelID == "" {
		ref := a.modelRef(conv)
		conv.ModelProvider = ref.Provider
		conv.ModelID = ref.Model
	}
	post := a.postFor(conv)
	if !conv.Send(text, a.sendOptions(conv, post)) {
		return false
	}
	delete(a.pausedQueues, conv.ID)
	if post == nil {
		a.afterTurn(conv)
	}
	return true
}

// wake adds a background notice and streams the model's reply to it without a user message.
func (a *App) wake(conv *agent.Conversation, text string, card *agent.NoticeCard) bool {
	if conv.ModelProvider == "" || conv.ModelID == "" {
		ref := a.modelRef(conv)
		conv.ModelProvider = ref.Provider
		conv.ModelID = ref.Model
	}
	post := a.postFor(conv)
	options := a.sendOptions(conv, post)
	options.Notice = card
	if !conv.Wake(text, options) {
		return false
	}
	delete(a.pausedQueues, conv.ID)
	if post == nil {
		a.afterTurn(conv)
	}
	return true
}

// sendOptions says what answers conv and how its progress reaches the view.
func (a *App) sendOptions(conv *agent.Conversation, post func(func())) agent.SendOptions {
	var tools agent.ToolExecutor
	if a.modelSupportsTools(conv) {
		tools = a.toolRuntime(conv)
	}
	contextWindow, maxOutput := a.modelLimits(conv)
	return agent.SendOptions{
		Post:               post,
		Model:              a.modelFor(conv),
		Tools:              tools,
		Request:            agent.MessageRequest{Provider: conv.ModelProvider, Model: conv.ModelID, ReasoningEffort: a.reasoningEffort(conv)},
		ContextWindow:      contextWindow,
		MaxOutput:          maxOutput,
		FormatError:        a.modelError,
		Instructions:       func() agent.InstructionSnapshot { return a.instructionSnapshot(conv) },
		InstructionsNotice: func(change agent.InstructionChange) string { return a.instructionNotice(conv.Workspace, change) },
		OnStart: func() {
			draft := conv.Temporary
			conv.Temporary = false
			a.saveChats()
			if draft {
				a.rememberWorkspace(conv.Workspace)
			}
		},
		OnMessage: func(position int, message *agent.Message) { a.saveMessage(conv.ID, position, message) },
		OnStep:    func(step *agent.Step) { a.saveStep(conv.ID, step) },
		OnFinish:  func() { a.finishTurn(conv, post != nil) },
	}
}

// chatTitle is what the sidebar and the chat header call a conversation: its first message, or a new chat until it has one.
func (a *App) chatTitle(conv *agent.Conversation) string {
	if conv.Title != "" {
		return conv.Title
	}
	return a.text.NewChatTitle()
}

// stop ends the reply that is streaming in conv and holds its queue until the user sends again.
func (a *App) stop(conv *agent.Conversation) {
	a.pauseQueue(conv)
	conv.Stop()
	a.saveChats()
}

// current returns the open conversation the sidebar chose, or nil when the sidebar has none.
func (a *App) current() *agent.Conversation {
	for _, conv := range a.chats {
		if strconv.FormatUint(conv.ID, 10) == a.selected && !conv.Closed {
			return conv
		}
	}
	return nil
}
