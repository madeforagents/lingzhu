package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// chatHost adapts the app to the chat views without exposing UI methods on App.
type chatHost struct {
	a *App
}

// ChatHost keeps the chat views drawing from the app's state and actions.
var _ views.ChatHost = (*chatHost)(nil)

// conversation resolves the conversation a view names.
func (h *chatHost) conversation(id uint64) *agent.Conversation {
	if id == 0 {
		return nil
	}
	return h.a.conversation(id)
}

// MetaRevision returns the signal that wakes conversation metadata bindings.
func (h *chatHost) MetaRevision() *ui.Signal[uint64] { return h.a.view.chatRev }

// TimelineRevision returns the signal that wakes the row list when its structure changes.
func (h *chatHost) TimelineRevision() *ui.Signal[uint64] { return h.a.view.timelineRev }

// ContentRevision wakes bindings that follow prose changes, such as in-chat find counts.
func (h *chatHost) ContentRevision() *ui.Signal[uint64] { return h.a.view.contentRev }

// MessageRevision returns the signal that wakes one message's content bindings.
func (h *chatHost) MessageRevision(convID, messageID uint64) *ui.Signal[uint64] {
	return h.a.view.messageRev(convID, messageID)
}

// Text returns the interface's wording.
func (h *chatHost) Text() locales.Messages { return h.a.text }

// Title names a conversation in the header and the list.
func (h *chatHost) Title(id uint64) string {
	if conv := h.conversation(id); conv != nil {
		return h.a.chatTitle(conv.View())
	}
	return ""
}

// Rows projects a conversation into timeline rows.
func (h *chatHost) Rows(id uint64) []viewmodel.Row {
	if conv := h.conversation(id); conv != nil {
		return h.a.rowsFor(conv)
	}
	return nil
}

// TurnView returns the timeline phase for a conversation.
func (h *chatHost) TurnView(id uint64) viewmodel.TurnView {
	if conv := h.conversation(id); conv != nil {
		return h.a.turnView(conv)
	}
	return viewmodel.TurnView{Kind: viewmodel.TurnIdle, Outcome: viewmodel.TurnOutcomeUnknown}
}

// CostLabel prices a conversation from its current view.
func (h *chatHost) CostLabel(id uint64) string {
	if conv := h.conversation(id); conv != nil {
		return h.a.costLabel(conv)
	}
	return ""
}

// ContextTokens reads the last request size from its current view.
func (h *chatHost) ContextTokens(id uint64) int {
	if conv := h.conversation(id); conv != nil {
		return h.a.contextTokens(conv)
	}
	return 0
}

// Summary reads the compaction summary from its current view.
func (h *chatHost) Summary(id uint64) string {
	if conv := h.conversation(id); conv != nil {
		return h.a.compactionSummary(conv)
	}
	return ""
}

// Empty reports whether the conversation still has its welcome draft.
func (h *chatHost) Empty(id uint64) bool {
	if conv := h.conversation(id); conv != nil {
		return h.a.emptyConversation(conv)
	}
	return false
}

// Busy reports whether the conversation is still streaming a reply.
func (h *chatHost) Busy(id uint64) bool {
	if conv := h.conversation(id); conv != nil {
		return conv.Busy()
	}
	return false
}

// Queued returns the prompts waiting for the reply to end.
func (h *chatHost) Queued(id uint64) []string {
	if conv := h.conversation(id); conv != nil {
		return append([]string(nil), conv.Queued...)
	}
	return nil
}

// Draft returns a conversation's composer text.
func (h *chatHost) Draft(id uint64) *ui.Signal[string] {
	conv := h.conversation(id)
	if conv == nil {
		return ui.NewSignal("")
	}
	return h.a.view.draftFor(conv)
}

// SetDraft records the composer text before it is saved.
func (h *chatHost) SetDraft(id uint64, text string) {
	if conv := h.conversation(id); conv != nil {
		h.a.setDraft(conv, text)
	}
}

// Markdown returns the timeline's Markdown options.
func (h *chatHost) Markdown() *markdown.Options { return &h.a.view.md }

// ReasoningMarkdown returns the Markdown options of a thought body.
func (h *chatHost) ReasoningMarkdown() *markdown.Options { return &h.a.view.mdReasoning }

// SetList records the message list the chat view made.
func (h *chatHost) SetList(list *ui.ListElement[*views.ChatRow, any]) { h.a.view.chatList = list }

// ChatScroll returns a conversation's timeline scroll state, keeping its reading place across switches.
func (h *chatHost) ChatScroll(id uint64) *ui.ScrollState { return h.a.view.chatScroll(id) }

// HoldTimeline keeps a detached timeline's place while a disclosure toggles.
func (h *chatHost) HoldTimeline(id uint64) {
	list := h.a.view.chatList
	if list == nil || !list.Valid() {
		return
	}
	if ui.Untrack(func() bool { return list.AtEnd() }) {
		return
	}
	list.HoldPlace()
}

// FindOpen returns the in-chat find bar's open state.
func (h *chatHost) FindOpen() *ui.Signal[bool] { return h.a.view.findOpen }

// FindQuery returns the in-chat find query.
func (h *chatHost) FindQuery() *ui.Signal[string] { return h.a.view.findQuery }

// FindIndex returns the active in-chat find match.
func (h *chatHost) FindIndex() *ui.Signal[int] { return h.a.view.findIndex }

// TimelinePlace returns the saved first visible row key of a conversation.
func (h *chatHost) TimelinePlace(id uint64) string { return h.a.timelinePlace(id) }

// RememberTimelinePlace records a conversation's first visible row key.
func (h *chatHost) RememberTimelinePlace(id uint64, key string) {
	h.a.rememberTimelinePlace(id, key)
}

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
func (h *chatHost) RevealCall(id uint64, callID string) (int, bool) {
	conv := h.conversation(id)
	if conv == nil {
		return 0, false
	}
	rows := h.a.rowsFor(conv)
	rowIndex, groupKey, partKey, ok := viewmodel.CallKeys(id, rows, callID)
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
func (h *chatHost) WorkspaceLabel(id uint64) string {
	if conv := h.conversation(id); conv != nil && conv.Workspace != "" {
		return viewmodel.WorkspaceName(conv.Workspace)
	}
	return h.a.text.NoWorkspace()
}

// WorkspacePath returns a conversation's folder path.
func (h *chatHost) WorkspacePath(id uint64) string {
	if conv := h.conversation(id); conv != nil {
		return conv.Workspace
	}
	return ""
}

// WorkspaceMenu lists the folders the user worked in.
func (h *chatHost) WorkspaceMenu(id uint64) func(*ui.Menu) {
	if conv := h.conversation(id); conv != nil {
		return h.a.workspaceMenu(conv)
	}
	return func(*ui.Menu) {}
}

// ModelLabel names the conversation's model or its missing choice.
func (h *chatHost) ModelLabel(id uint64) string {
	if conv := h.conversation(id); conv != nil {
		return h.a.modelLabel(conv)
	}
	return ""
}

// ModelProvider names the conversation's model provider, or is empty when none is chosen.
func (h *chatHost) ModelProvider(id uint64) string {
	if conv := h.conversation(id); conv != nil {
		return h.a.modelProvider(conv)
	}
	return ""
}

// HasModel reports whether the conversation has a usable model.
func (h *chatHost) HasModel(id uint64) bool {
	if conv := h.conversation(id); conv != nil {
		return h.a.hasModel(conv)
	}
	return false
}

// Send sends text to the conversation.
func (h *chatHost) Send(id uint64, text string) bool {
	conv := h.conversation(id)
	if conv == nil {
		return false
	}
	before := len(conv.Messages)
	if !h.a.send(conv, text) {
		return false
	}
	if len(conv.Messages) > before {
		if m := conv.Messages[len(conv.Messages)-1]; m.Role == agent.RoleUser {
			h.a.view.noteSend(id, m.ID)
			bumpSignal(h.a.view.chatRev)
		}
	}
	return true
}

// Queue queues text until the reply ends.
func (h *chatHost) Queue(id uint64, text string) bool {
	if conv := h.conversation(id); conv != nil {
		return h.a.queue(conv, text)
	}
	return false
}

// Stop ends the reply that is streaming.
func (h *chatHost) Stop(id uint64) {
	if conv := h.conversation(id); conv != nil {
		h.a.stop(conv)
	}
}

// FlightEpoch returns the identity the conversation's composer tags its draft with.
func (h *chatHost) FlightEpoch(id uint64) uint64 { return h.a.view.flightEpochFor(id) }

// TakeFlight returns the identity a sent message flies from, once.
func (h *chatHost) TakeFlight(convID, messageID uint64) (uint64, bool) {
	return h.a.view.takeFlight(convID, messageID)
}

// FreshArrival reports whether a user message arrived while the timeline showed.
func (h *chatHost) FreshArrival(convID, messageID uint64) bool {
	return h.a.view.freshArrival(convID, messageID)
}

// ArrivalDone drops an arrival whose glow has finished.
func (h *chatHost) ArrivalDone(convID, messageID uint64) {
	h.a.view.arrivalDone(convID, messageID)
}

// LaunchPending reports whether a sent prompt is still landing before the status shows.
func (h *chatHost) LaunchPending(id uint64) bool { return h.a.view.launchPending(id) }

// LaunchDone releases the status lane once a sent prompt has landed.
func (h *chatHost) LaunchDone(id uint64) { h.a.view.launchDone(id) }

// OpenModelPicker shows the conversation's model choices.
func (h *chatHost) OpenModelPicker(id uint64) {
	if conv := h.conversation(id); conv != nil {
		h.a.openModelPicker(conv)
	}
}

// OpenApp builds the header's open-in-app control.
func (h *chatHost) OpenApp(id uint64) components.OpenAppProps {
	if conv := h.conversation(id); conv != nil {
		return h.a.openAppProps(conv)
	}
	return components.OpenAppProps{}
}

// SaveDraft saves the conversation's composer draft.
func (h *chatHost) SaveDraft(id uint64) {
	if conv := h.conversation(id); conv != nil {
		h.a.saveDraftText(conv)
	}
}

// HasReasoning reports whether the model offers reasoning levels.
func (h *chatHost) HasReasoning(id uint64) bool {
	if conv := h.conversation(id); conv != nil {
		return h.a.hasReasoning(conv)
	}
	return false
}

// ReasoningLabel names the conversation's reasoning level.
func (h *chatHost) ReasoningLabel(id uint64) string {
	if conv := h.conversation(id); conv != nil {
		return h.a.reasoningLabel(conv)
	}
	return ""
}

// ReasoningMenu lists the reasoning levels the composer offers.
func (h *chatHost) ReasoningMenu(id uint64) func(*ui.Menu) {
	if conv := h.conversation(id); conv != nil {
		return h.a.reasoningMenu(conv)
	}
	return func(*ui.Menu) {}
}

// QueuePaused reports whether the conversation's queue waits for the user.
func (h *chatHost) QueuePaused(id uint64) bool {
	if conv := h.conversation(id); conv != nil {
		return h.a.queuePaused(conv)
	}
	return false
}

// SendQueued sends the first waiting prompt.
func (h *chatHost) SendQueued(id uint64) bool {
	if conv := h.conversation(id); conv != nil {
		return h.a.sendQueued(conv)
	}
	return false
}

// SteerQueued sends one waiting prompt now.
func (h *chatHost) SteerQueued(id uint64, index int) bool {
	if conv := h.conversation(id); conv != nil {
		return h.a.steerQueued(conv, index)
	}
	return false
}

// RemoveQueued drops one waiting prompt.
func (h *chatHost) RemoveQueued(id uint64, index int) {
	if conv := h.conversation(id); conv != nil {
		h.a.removeQueued(conv, index)
	}
}

// EditQueued takes a waiting prompt back into the composer.
func (h *chatHost) EditQueued(id uint64, index int) bool {
	if conv := h.conversation(id); conv != nil {
		return h.a.editQueued(conv, index)
	}
	return false
}

// MoveQueued swaps one waiting prompt with a neighbor.
func (h *chatHost) MoveQueued(id uint64, index, delta int) {
	if conv := h.conversation(id); conv != nil {
		h.a.moveQueued(conv, index, delta)
	}
}

// CanUndoQueued reports whether a removed prompt can return.
func (h *chatHost) CanUndoQueued(id uint64) bool {
	if conv := h.conversation(id); conv != nil {
		return h.a.canUndoQueued(conv)
	}
	return false
}

// UndoQueued restores the last removed prompt.
func (h *chatHost) UndoQueued(id uint64) bool {
	if conv := h.conversation(id); conv != nil {
		return h.a.undoQueued(conv)
	}
	return false
}

// QueueFirst adds text to the front of the queue, or sends it at once when idle.
func (h *chatHost) QueueFirst(id uint64, text string) bool {
	if conv := h.conversation(id); conv != nil {
		return h.a.queueFirst(conv, text)
	}
	return false
}

// BackgroundOpen returns a conversation's background panel state.
func (h *chatHost) BackgroundOpen(id uint64) *ui.Signal[bool] { return h.a.view.backgroundFor(id) }

// BackgroundJobs lists the conversation's running commands.
func (h *chatHost) BackgroundJobs(id uint64) []viewmodel.BackgroundJob {
	records := h.a.runningJobs(id)
	jobs := make([]viewmodel.BackgroundJob, len(records))
	for i, record := range records {
		jobs[i] = viewmodel.BackgroundJob{ID: record.ID, Command: record.Command, Stopping: record.Stopping}
	}
	return jobs
}

// StopBackground stops one background command.
func (h *chatHost) StopBackground(id string) { h.a.stopBackground(id) }

// ForkMessage forks the conversation from one message and shows the copy.
func (h *chatHost) ForkMessage(id, messageID uint64) { h.a.forkChat(id, messageID) }

// MentionItems lists @mention suggestions for the draft.
func (h *chatHost) MentionItems(id uint64) []string {
	if conv := h.conversation(id); conv != nil {
		return h.a.mentionItems(conv)
	}
	return nil
}

// MentionIndex returns the chosen suggestion.
func (h *chatHost) MentionIndex(id uint64) int {
	if conv := h.conversation(id); conv != nil {
		return h.a.mentionIndexFor(conv)
	}
	return 0
}

// MentionKey handles mention navigation keys.
func (h *chatHost) MentionKey(id uint64, key ui.Key) bool {
	if conv := h.conversation(id); conv != nil {
		return h.a.mentionKey(conv, key)
	}
	return false
}

// MentionPick accepts a suggestion by index.
func (h *chatHost) MentionPick(id uint64, index int) {
	if conv := h.conversation(id); conv != nil {
		h.a.mentionPick(conv, index)
	}
}

// CommandItems lists slash command suggestions for the draft.
func (h *chatHost) CommandItems(id uint64) []components.CommandSuggestion {
	conv := h.conversation(id)
	if conv == nil {
		return nil
	}
	items := h.a.commandItems(conv)
	out := make([]components.CommandSuggestion, len(items))
	for i, item := range items {
		out[i] = components.CommandSuggestion{Name: item.Name, Description: item.Description}
	}
	return out
}

// CommandIndex returns the chosen slash command.
func (h *chatHost) CommandIndex(id uint64) int {
	if conv := h.conversation(id); conv != nil {
		return h.a.commandIndexFor(conv)
	}
	return 0
}

// CommandKey handles slash command navigation keys.
func (h *chatHost) CommandKey(id uint64, key ui.Key) bool {
	if conv := h.conversation(id); conv != nil {
		return h.a.commandKey(conv, key)
	}
	return false
}

// CommandPick accepts a slash command by index.
func (h *chatHost) CommandPick(id uint64, index int) {
	if conv := h.conversation(id); conv != nil {
		h.a.commandPick(conv, index)
	}
}

// HistoryMove walks sent prompts on up and down.
func (h *chatHost) HistoryMove(id uint64, up bool) (string, bool) {
	if conv := h.conversation(id); conv != nil {
		return h.a.historyMove(conv, up)
	}
	return "", false
}

// UndoFrom rolls the conversation back from a message, restoring the files it changed since.
func (h *chatHost) UndoFrom(id, messageID uint64) {
	if conv := h.conversation(id); conv != nil {
		h.a.confirmUndoFrom(conv, messageID)
	}
}

// AttachmentNames names the pictures waiting to ride on the next send.
func (h *chatHost) AttachmentNames(id uint64) []string {
	if conv := h.conversation(id); conv != nil {
		return h.a.attachmentNames(conv)
	}
	return nil
}

// Attach picks pictures to queue for the next send.
func (h *chatHost) Attach(id uint64) {
	if conv := h.conversation(id); conv != nil {
		h.a.pickAttachments(conv)
	}
}

// AttachPaths queues dropped picture files.
func (h *chatHost) AttachPaths(id uint64, paths []string) {
	if conv := h.conversation(id); conv != nil {
		h.a.addAttachmentPaths(conv, paths)
	}
}

// RemoveAttachment drops one pending picture.
func (h *chatHost) RemoveAttachment(id uint64, index int) {
	if conv := h.conversation(id); conv != nil {
		h.a.removeAttachment(conv, index)
	}
}

// PasteAttachment queues a clipboard picture.
func (h *chatHost) PasteAttachment(id uint64) bool {
	if conv := h.conversation(id); conv != nil {
		return h.a.pasteAttachment(conv)
	}
	return false
}
