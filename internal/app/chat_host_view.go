package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/ui/views"
	"lingzhu/internal/workspace/job"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// chatHost adapts the app to the chat views without exposing UI methods on App.
type chatHost struct {
	a *App
}

// ChatHost keeps the chat views drawing from the app's state and actions.
var _ views.ChatHost = (*chatHost)(nil)

// Revision returns the signal that wakes the views when the app changes.
func (h *chatHost) Revision() *ui.Signal[uint64] { return h.a.view.rev }

// Text returns the interface's wording.
func (h *chatHost) Text() locales.Messages { return h.a.text }

// Title names a conversation in the header and the list.
func (h *chatHost) Title(conv *agent.Conversation) string { return h.a.chatTitle(conv.View()) }

// Rows projects a conversation into timeline rows.
func (h *chatHost) Rows(conv *agent.Conversation) []viewmodel.Row { return h.a.rowsFor(conv) }

// TurnView returns the timeline phase for a conversation.
func (h *chatHost) TurnView(conv *agent.Conversation) viewmodel.TurnView { return h.a.turnView(conv) }

// CostLabel prices a conversation from its current view.
func (h *chatHost) CostLabel(conv *agent.Conversation) string { return h.a.costLabel(conv) }

// ContextTokens reads the last request size from its current view.
func (h *chatHost) ContextTokens(conv *agent.Conversation) int { return h.a.contextTokens(conv) }

// Summary reads the compaction summary from its current view.
func (h *chatHost) Summary(conv *agent.Conversation) string { return h.a.compactionSummary(conv) }

// Empty reports whether the conversation still has its welcome draft.
func (h *chatHost) Empty(conv *agent.Conversation) bool { return h.a.emptyConversation(conv) }

// Draft returns a conversation's composer text.
func (h *chatHost) Draft(id uint64) *ui.Signal[string] {
	conv := h.a.conversation(id)
	if conv == nil {
		return ui.NewSignal("")
	}
	return h.a.view.draftFor(conv)
}

// SetDraft records the composer text before it is saved.
func (h *chatHost) SetDraft(conv *agent.Conversation, text string) { conv.Draft = text }

// Markdown returns the timeline's Markdown options.
func (h *chatHost) Markdown() *markdown.Options { return &h.a.view.md }

// SetList records the message list the chat view made.
func (h *chatHost) SetList(list *ui.ListElement[viewmodel.Row, any]) { h.a.view.chatList = list }

// OpenPart returns a timeline row's open state.
func (h *chatHost) OpenPart(key string) *ui.Signal[bool] { return h.a.view.openPart(key) }

// ScrollState returns a tool output's scroll state.
func (h *chatHost) ScrollState(key string) *ui.ScrollState { return h.a.view.scrollFor(key) }

// Copier builds a copy control for one piece of text.
func (h *chatHost) Copier(key, text string) components.CopyProps { return h.a.copier(key, text) }

// CopierFunc builds a copy control for text read when it is copied.
func (h *chatHost) CopierFunc(key string, text func() string) components.CopyProps {
	return h.a.copierFunc(key, text)
}

// CopierOutput builds a copy control that reads full output when pressed.
func (h *chatHost) CopierOutput(key, id string) components.CopyProps {
	return h.a.copierOutput(key, id)
}

// OutputText returns the full output kept under id.
func (h *chatHost) OutputText(id string) string { return h.a.outputText(id) }

// RevealCall opens the call that started background work and returns its row.
func (h *chatHost) RevealCall(conv *agent.Conversation, callID string) (int, bool) {
	rows := h.a.rowsFor(conv)
	rowIndex, groupKey, partKey, ok := viewmodel.CallKeys(conv, rows, callID)
	if !ok {
		return 0, false
	}
	h.a.view.openPart(groupKey).Set(true)
	h.a.view.openPart(partKey).Set(true)
	return rowIndex, true
}

// NewChat starts a conversation.
func (h *chatHost) NewChat() { h.a.newChat() }

// WorkspaceLabel names a conversation's folder.
func (h *chatHost) WorkspaceLabel(conv *agent.Conversation) string {
	if conv.Workspace != "" {
		return viewmodel.WorkspaceName(conv.Workspace)
	}
	return h.a.text.NoWorkspace()
}

// WorkspaceMenu lists the folders the user worked in.
func (h *chatHost) WorkspaceMenu(conv *agent.Conversation) func(*ui.Menu) {
	return h.a.workspaceMenu(conv)
}

// ModelLabel names the conversation's model or its missing choice.
func (h *chatHost) ModelLabel(conv *agent.Conversation) string { return h.a.modelLabel(conv) }

// HasModel reports whether the conversation has a usable model.
func (h *chatHost) HasModel(conv *agent.Conversation) bool { return h.a.hasModel(conv) }

// Send sends text to the conversation.
func (h *chatHost) Send(conv *agent.Conversation, text string) bool { return h.a.send(conv, text) }

// Queue queues text until the reply ends.
func (h *chatHost) Queue(conv *agent.Conversation, text string) bool { return h.a.queue(conv, text) }

// Stop ends the reply that is streaming.
func (h *chatHost) Stop(conv *agent.Conversation) { h.a.stop(conv) }

// OpenModelPicker shows the conversation's model choices.
func (h *chatHost) OpenModelPicker(conv *agent.Conversation) { h.a.openModelPicker(conv) }

// OpenApp builds the header's open-in-app control.
func (h *chatHost) OpenApp(conv *agent.Conversation) components.OpenAppProps {
	return h.a.openAppProps(conv)
}

// SaveDraft saves the conversation's composer draft.
func (h *chatHost) SaveDraft(conv *agent.Conversation) { h.a.saveDraftText(conv) }

// HasReasoning reports whether the model offers reasoning levels.
func (h *chatHost) HasReasoning(conv *agent.Conversation) bool { return h.a.hasReasoning(conv) }

// ReasoningLabel names the conversation's reasoning level.
func (h *chatHost) ReasoningLabel(conv *agent.Conversation) string { return h.a.reasoningLabel(conv) }

// ReasoningMenu lists the reasoning levels the composer offers.
func (h *chatHost) ReasoningMenu(conv *agent.Conversation) func(*ui.Menu) {
	return h.a.reasoningMenu(conv)
}

// QueuePaused reports whether the conversation's queue waits for the user.
func (h *chatHost) QueuePaused(conv *agent.Conversation) bool { return h.a.queuePaused(conv) }

// SendQueued sends the first waiting prompt.
func (h *chatHost) SendQueued(conv *agent.Conversation) bool { return h.a.sendQueued(conv) }

// SteerQueued sends one waiting prompt now.
func (h *chatHost) SteerQueued(conv *agent.Conversation, index int) bool {
	return h.a.steerQueued(conv, index)
}

// RemoveQueued drops one waiting prompt.
func (h *chatHost) RemoveQueued(conv *agent.Conversation, index int) { h.a.removeQueued(conv, index) }

// BackgroundOpen returns a conversation's background panel state.
func (h *chatHost) BackgroundOpen(id uint64) *ui.Signal[bool] { return h.a.view.backgroundFor(id) }

// BackgroundJobs lists the conversation's running commands.
func (h *chatHost) BackgroundJobs(conv *agent.Conversation) []job.Record {
	return h.a.runningJobs(conv.ID)
}

// StopBackground stops one background command.
func (h *chatHost) StopBackground(id string) { h.a.stopBackground(id) }

// ForkMessage forks the conversation from one message and shows the copy.
func (h *chatHost) ForkMessage(conv *agent.Conversation, messageID uint64) {
	h.a.forkChat(conv.ID, messageID)
}

// MentionItems lists @mention suggestions for the draft.
func (h *chatHost) MentionItems(conv *agent.Conversation) []string { return h.a.mentionItems(conv) }

// MentionIndex returns the chosen suggestion.
func (h *chatHost) MentionIndex(conv *agent.Conversation) int { return h.a.mentionIndexFor(conv) }

// MentionKey handles mention navigation keys.
func (h *chatHost) MentionKey(conv *agent.Conversation, key ui.Key) bool {
	return h.a.mentionKey(conv, key)
}

// MentionPick accepts a suggestion by index.
func (h *chatHost) MentionPick(conv *agent.Conversation, index int) { h.a.mentionPick(conv, index) }

// CommandItems lists slash command suggestions for the draft.
func (h *chatHost) CommandItems(conv *agent.Conversation) []components.CommandSuggestion {
	items := h.a.commandItems(conv)
	out := make([]components.CommandSuggestion, len(items))
	for i, item := range items {
		out[i] = components.CommandSuggestion{Name: item.Name, Description: item.Description}
	}
	return out
}

// CommandIndex returns the chosen slash command.
func (h *chatHost) CommandIndex(conv *agent.Conversation) int { return h.a.commandIndexFor(conv) }

// CommandKey handles slash command navigation keys.
func (h *chatHost) CommandKey(conv *agent.Conversation, key ui.Key) bool {
	return h.a.commandKey(conv, key)
}

// CommandPick accepts a slash command by index.
func (h *chatHost) CommandPick(conv *agent.Conversation, index int) { h.a.commandPick(conv, index) }

// HistoryMove walks sent prompts on up and down.
func (h *chatHost) HistoryMove(conv *agent.Conversation, up bool) (string, bool) {
	return h.a.historyMove(conv, up)
}

// UndoFrom rolls the conversation back from a message, restoring the files it changed since.
func (h *chatHost) UndoFrom(conv *agent.Conversation, messageID uint64) {
	h.a.confirmUndoFrom(conv, messageID)
}

// AttachmentNames names the pictures waiting to ride on the next send.
func (h *chatHost) AttachmentNames(conv *agent.Conversation) []string {
	return h.a.attachmentNames(conv)
}

// Attach picks pictures to queue for the next send.
func (h *chatHost) Attach(conv *agent.Conversation) { h.a.pickAttachments(conv) }

// AttachPaths queues dropped picture files.
func (h *chatHost) AttachPaths(conv *agent.Conversation, paths []string) {
	h.a.addAttachmentPaths(conv, paths)
}

// RemoveAttachment drops one pending picture.
func (h *chatHost) RemoveAttachment(conv *agent.Conversation, index int) {
	h.a.removeAttachment(conv, index)
}

// PasteAttachment queues a clipboard picture.
func (h *chatHost) PasteAttachment(conv *agent.Conversation) bool { return h.a.pasteAttachment(conv) }
