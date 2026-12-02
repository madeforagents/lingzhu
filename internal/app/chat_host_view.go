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

// Text returns the interface's wording.
func (h *chatHost) Text() locales.Messages { return h.a.text }

// Title names a conversation in the header and the list.
func (h *chatHost) Title(conv *agent.Conversation) string { return h.a.chatTitle(conv) }

// Rows projects a conversation into timeline rows.
func (h *chatHost) Rows(conv *agent.Conversation) []viewmodel.Row { return h.a.rowsFor(conv) }

// TurnView returns the timeline phase for a conversation.
func (h *chatHost) TurnView(conv *agent.Conversation) viewmodel.TurnView { return h.a.turnView(conv) }

// List returns a conversation's message list.
func (h *chatHost) List(id uint64) *ui.ListState { return h.a.view.listFor(id) }

// HoldPlace keeps the list anchored for the next layout.
func (h *chatHost) HoldPlace(id uint64) { h.a.view.listFor(id).HoldPlace() }

// Scroll returns the timeline's scroll measurement.
func (h *chatHost) Scroll() *views.ChatScroll { return &h.a.view.chatScroll }

// DockHeight is the space the dock took last frame.
func (h *chatHost) DockHeight() float32 { return h.a.view.dockHeight }

// SetDockHeight records the space the dock took this frame.
func (h *chatHost) SetDockHeight(height float32) { h.a.view.dockHeight = height }

// Markdown returns the timeline's Markdown options.
func (h *chatHost) Markdown() *markdown.Options { return &h.a.view.md }

// OpenPart returns a timeline row's open state.
func (h *chatHost) OpenPart(key string) *bool { return h.a.view.openPart(key) }

// ScrollState returns a tool output's scroll state.
func (h *chatHost) ScrollState(key string) *ui.ScrollState { return h.a.view.scrollFor(key) }

// Copier builds a copy control for one piece of text.
func (h *chatHost) Copier(key, text string) components.CopyProps { return h.a.copier(key, text) }

// CopierOutput builds a copy control that reads full output when pressed.
func (h *chatHost) CopierOutput(key, id string) components.CopyProps {
	return h.a.copierOutput(key, id)
}

// OutputText returns the full output kept under id.
func (h *chatHost) OutputText(id string) string { return h.a.outputText(id) }

// RevealCall opens the call that started background work and scrolls to it.
func (h *chatHost) RevealCall(conv *agent.Conversation, callID string) bool {
	rows := h.a.rowsFor(conv)
	rowIndex, groupKey, partKey, ok := viewmodel.CallKeys(conv, rows, callID)
	if !ok {
		return false
	}
	*h.a.view.openPart(groupKey) = true
	*h.a.view.openPart(partKey) = true
	if list := h.a.view.lists[conv.ID]; list != nil {
		list.ScrollTo(rowIndex, ui.Start)
	}
	h.a.invalidate()
	return true
}

// Invalidate asks for a frame.
func (h *chatHost) Invalidate() { h.a.invalidate() }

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

// BackgroundState returns the running commands' chip state.
func (h *chatHost) BackgroundState() *views.BackgroundState { return &h.a.view.background }

// BackgroundJobs lists the conversation's running commands.
func (h *chatHost) BackgroundJobs(conv *agent.Conversation) []job.Record {
	return h.a.runningJobs(conv.ID)
}

// StopBackground stops one background command.
func (h *chatHost) StopBackground(id string) { h.a.stopBackground(id) }
