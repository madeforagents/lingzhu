package app

import (
	"strconv"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/workspace/tool"
)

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
	a.touchScopes(scopeChat | scopeSidebar)
	return conv
}

// selectChatID selects an open conversation by its sidebar ID and remembers the choice.
func (a *App) selectChatID(id string) {
	convID, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return
	}
	if conv := a.conversation(convID); conv == nil || conv.Closed {
		return
	}
	a.selected = id
	a.saveSelected()
	a.touchScopes(scopeChat | scopeSidebar)
}

// selectChat shows conv and remembers it. Opening a closed conversation from search brings it back to the sidebar.
func (a *App) selectChat(conv *agent.Conversation) {
	a.selected = strconv.FormatUint(conv.ID, 10)
	if conv.Closed {
		conv.Closed = false
	}
	a.saveChats()
	a.touchScopes(scopeChat | scopeSidebar)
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
	a.flushPersist()
	target := a.chats[idx]
	target.Stop()
	target.Queued = nil
	a.queues.Clear(id)
	a.dropDraftSave(id)
	a.forgetAttention(id)
	if target.Temporary {
		a.chats = append(a.chats[:idx], a.chats[idx+1:]...)
		delete(a.attachments, id)
		a.saveAttachments()
		a.forgetChatView(id)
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
	if !target.Temporary && !target.Busy() {
		if pos := lastMessagePosition(target); pos >= 0 && target.Messages[pos].Role == agent.RoleAssistant {
			a.saveMessageAt(target, pos)
		}
	}
	a.touchScopes(scopeChat | scopeSidebar)
}

// send expands a slash command when the text is one, then sends it; a template with shell blocks expands off the UI thread.
func (a *App) send(conv *agent.Conversation, text string) bool {
	if a.runBuiltinCommand(conv, text) {
		return true
	}
	if conv.Busy() {
		return false
	}
	if a.modelFor(conv) == nil {
		a.openModelPicker(conv)
		return false
	}
	if conv.ModelProvider == "" || conv.ModelID == "" {
		ref := a.modelRef(conv)
		conv.ModelProvider = ref.Provider
		conv.ModelID = ref.Model
	}
	if cmd, rest, ok := a.slashCommandFor(conv, text); ok {
		if strings.Contains(cmd.Template, "!`") {
			go func() {
				expanded := expandCommand(cmd, rest, func(command string) string {
					return a.runCommandBlock(conv, command)
				})
				a.postEvent(shellExpandedEvent{conv: conv, expanded: expanded, original: text})
			}()
			a.touchScopes(scopeChat)
			return true
		}
		return a.sendExpanded(conv, expandCommand(cmd, rest, nil), text)
	}
	return a.sendExpanded(conv, text, text)
}

// sendExpanded sends final text in conv, remembering the words the user typed as the history entry.
func (a *App) sendExpanded(conv *agent.Conversation, text, original string) bool {
	post := a.postFor()
	attachments := a.takeAttachments(conv.ID)
	options := a.sendOptions(conv, post)
	options.Attachments = attachments
	if !conv.Send(text, options) {
		a.restoreAttachments(conv.ID, attachments)
		return false
	}
	a.recordHistory(conv.ID, strings.TrimSpace(original))
	a.queues.Resume(conv.ID)
	a.restoreQueueEditDraft(conv)
	if post == nil {
		a.afterTurn(conv)
	}
	a.touchScopes(scopeConversation | scopeSidebar)
	return true
}

// wake adds a background notice and streams the model's reply to it without a user message.
func (a *App) wake(conv *agent.Conversation, text string, card *agent.NoticeCard) bool {
	if conv.ModelProvider == "" || conv.ModelID == "" {
		ref := a.modelRef(conv)
		conv.ModelProvider = ref.Provider
		conv.ModelID = ref.Model
	}
	post := a.postFor()
	options := a.sendOptions(conv, post)
	options.Notice = card
	if !conv.Wake(text, options) {
		return false
	}
	a.queues.Resume(conv.ID)
	if post == nil {
		a.afterTurn(conv)
	}
	return true
}

// sendOptions says what answers conv and how its progress reaches the view.
func (a *App) sendOptions(conv *agent.Conversation, post func(func())) agent.SendOptions {
	catalog := a.skillsCatalog(conv.Workspace)
	var runtime *tool.Runtime
	var tools agent.ToolExecutor
	if a.modelSupportsTools(conv) {
		runtime = a.toolRuntimeWith(conv, catalog)
		if runtime != nil {
			tools = runtime
		}
	}
	skillsList := ""
	if tools != nil {
		skillsList = catalog.PromptList()
	}
	contextWindow, maxOutput := a.modelLimits(conv)
	ref := a.modelRef(conv)
	options := agent.SendOptions{
		Post:            post,
		Model:           a.modelFor(conv),
		Tools:           tools,
		Request:         agent.MessageRequest{Provider: conv.ModelProvider, Model: conv.ModelID, ReasoningEffort: a.reasoningEffort(conv)},
		ContextWindow:   contextWindow,
		MaxOutput:       maxOutput,
		Skills:          skillsList,
		Secrets:         a.envSecretPrompt(conv.Workspace),
		Plan:            conv.Mode == agent.ModePlan,
		MCPInstructions: a.mcpInstructions(),
		Price: func(tokens *agent.TokenUsage) float64 {
			return a.costOf(ref, tokens)
		},
		FormatError:        a.modelError,
		Instructions:       func() agent.InstructionSnapshot { return a.instructionSnapshot(conv) },
		InstructionsNotice: func(change agent.InstructionChange) string { return a.instructionNotice(conv.Workspace, change) },
		OnStart: func() {
			draft := conv.Temporary
			conv.Temporary = false
			a.saveChats()
			if pos := lastMessagePosition(conv); pos >= 0 {
				a.saveMessageAt(conv, pos)
			}
			if draft {
				a.rememberWorkspace(conv.Workspace)
			}
		},
		OnMessage: func(position int, message *agent.Message) { a.saveMessage(conv.ID, position, message) },
		OnStep:    func(step *agent.Step) { a.saveStep(conv.ID, step) },
		OnFinish: func() {
			if runtime != nil {
				conv.ActiveTools = runtime.ActiveTools()
			}
			a.finishTurn(conv, post != nil)
		},
		// NativeCompactor: provider-side compaction for capable models, local summary otherwise.
		NativeCompactor: a.nativeCompactorFor(conv),
	}
	if runtime != nil {
		options.ToolCatalog = func() agent.ToolCatalogSnapshot { return runtime.Catalog() }
		options.ToolCatalogNotice = func(change agent.ToolCatalogChange) string { return a.toolCatalogNotice(change) }
	}
	return options
}

// renameChat sets a conversation's title to the user's words and keeps it against later derivation.
func (a *App) renameChat(id uint64, title string) {
	conv := a.conversation(id)
	if conv == nil {
		return
	}
	title = strings.Join(strings.Fields(title), " ")
	if title == "" {
		return
	}
	conv.Title = title
	conv.TitleCustom = true
	conv.UpdatedAt = time.Now()
	a.saveChats()
	a.touchScopes(scopeChat | scopeSidebar)
}

// deleteChatForever removes a saved conversation and its history for good; the store drops rows a save no longer holds.
func (a *App) deleteChatForever(id uint64) {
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
	a.flushPersist()
	target := a.chats[idx]
	target.Stop()
	a.clearGoal(id)
	a.subagents.DropChildren(id)
	a.queues.Clear(id)
	a.dropDraftSave(id)
	a.forgetAttention(id)
	delete(a.attachments, id)
	a.saveAttachments()
	a.forgetChatView(id)
	a.chats = append(a.chats[:idx], a.chats[idx+1:]...)
	if a.selected == strconv.FormatUint(id, 10) {
		a.selected = ""
		for i := idx; i < len(a.chats); i++ {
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
	a.touchScopes(scopeChat | scopeSidebar)
}

// forkChat copies a conversation up to the chosen message, shows the copy, and remembers it.
func (a *App) forkChat(id, messageID uint64) bool {
	src := a.conversation(id)
	if src == nil || src.Busy() {
		return false
	}
	idx := -1
	for i, conv := range a.chats {
		if conv.ID == id {
			idx = i
			break
		}
	}
	target := messageID
	if target == 0 {
		if len(src.Messages) == 0 {
			return false
		}
		target = src.Messages[len(src.Messages)-1].ID
	}
	a.nextID++
	forked := src.ForkAt(target, a.nextID)
	if forked == nil {
		return false
	}
	at := idx + 1
	a.chats = append(a.chats, nil)
	copy(a.chats[at+1:], a.chats[at:])
	a.chats[at] = forked
	a.selected = strconv.FormatUint(forked.ID, 10)
	a.saveChats()
	a.replaceMessages(forked)
	a.touchScopes(scopeChat | scopeSidebar)
	return true
}

// setMode puts a conversation in build or plan mode and saves it.
func (a *App) setMode(conv *agent.Conversation, mode string) {
	conv.Mode = mode
	a.saveChats()
	a.touchScopes(scopeChat | scopeSidebar)
}

// chatTitle is what the sidebar and the chat header call a conversation: its first message, or a new chat until it has one.
func (a *App) chatTitle(conv *agent.Conversation) string {
	return viewmodel.ChatTitle(conv, a.text)
}

// stop ends the reply that is streaming in conv and holds its queue until the user sends again.
func (a *App) stop(conv *agent.Conversation) {
	a.pauseQueue(conv)
	conv.Stop()
	if conv.Busy() {
		a.saveQueues()
		a.touchScopes(scopeConversation | scopeSidebar)
		return
	}
	a.saveChats()
	if pos := lastMessagePosition(conv); pos >= 0 && conv.Messages[pos].Role == agent.RoleAssistant {
		a.saveMessageAt(conv, pos)
	}
	a.touchScopes(scopeConversation | scopeSidebar)
}

// finishTurn schedules a finished reply's bookkeeping; a test send reaches this from send.
func (a *App) finishTurn(conv *agent.Conversation, async bool) {
	a.postEvent(turnFinishedEvent{conv: conv, async: async})
}

// applyFinishTurn saves a finished reply and continues its queue on the UI thread.
func (a *App) applyFinishTurn(conv *agent.Conversation, async bool) {
	if a.conversation(conv.ID) != conv {
		return
	}
	a.saveChats()
	if pos := lastMessagePosition(conv); pos >= 0 && conv.Messages[pos].Role == agent.RoleAssistant {
		a.saveMessageAt(conv, pos)
	}
	a.maybeGenerateTitle(conv)
	if async {
		a.afterTurn(conv)
	}
	if !conv.Busy() {
		a.turnFinished(conv)
		a.goalIdle(conv)
	}
}

// conversation returns the conversation with id.
func (a *App) conversation(id uint64) *agent.Conversation {
	for _, conv := range a.chats {
		if conv.ID == id {
			return conv
		}
	}
	return nil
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
