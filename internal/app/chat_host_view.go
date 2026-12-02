package app

import (
	"fmt"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/ui/views"
	"lingzhu/internal/workspace/job"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// ChatHost keeps the chat views drawing from the app's state and actions.
var _ views.ChatHost = (*App)(nil)

// Text returns the interface's wording.
func (a *App) Text() locales.Messages { return a.text }

// Title names a conversation in the header and the list.
func (a *App) Title(conv *agent.Conversation) string { return a.chatTitle(conv) }

// Rows projects a conversation into timeline rows.
func (a *App) Rows(conv *agent.Conversation) []viewmodel.Row { return a.rowsFor(conv) }

// List returns a conversation's message list.
func (a *App) List(id uint64) *ui.ListState { return a.view.listFor(id) }

// Scroll returns the timeline's scroll measurement.
func (a *App) Scroll() *views.ChatScroll { return &a.view.chatScroll }

// DockHeight is the space the dock took last frame.
func (a *App) DockHeight() float32 { return a.view.dockHeight }

// SetDockHeight records the space the dock took this frame.
func (a *App) SetDockHeight(height float32) { a.view.dockHeight = height }

// Markdown returns the timeline's Markdown options.
func (a *App) Markdown() *markdown.Options { return &a.view.md }

// OpenPart returns a timeline row's open state.
func (a *App) OpenPart(key string) *bool { return a.view.openPart(key) }

// ScrollState returns a tool output's scroll state.
func (a *App) ScrollState(key string) *ui.ScrollState { return a.view.scrollFor(key) }

// Copier builds a copy control for one piece of text.
func (a *App) Copier(key, text string) components.CopyProps { return a.copier(key, text) }

// CopierOutput builds a copy control that reads full output when pressed.
func (a *App) CopierOutput(key, id string) components.CopyProps { return a.copierOutput(key, id) }

// OutputText returns the full output kept under id.
func (a *App) OutputText(id string) string { return a.outputText(id) }

// RevealCall opens the call that started background work and scrolls to it.
func (a *App) RevealCall(conv *agent.Conversation, callID string) bool {
	if callID == "" {
		return false
	}
	for i, row := range a.rowsFor(conv) {
		if row.Kind != viewmodel.RowActivity {
			continue
		}
		for _, ref := range row.Parts {
			if ref.Part.Type != agent.PartTool || ref.Part.ToolCallID != callID {
				continue
			}
			*a.view.openPart(fmt.Sprintf("%d:g%d:%d", conv.ID, row.Parts[0].Message.ID, row.Parts[0].Index)) = true
			*a.view.openPart(fmt.Sprintf("%d:%d:%d", conv.ID, ref.Message.ID, ref.Index)) = true
			if list := a.view.lists[conv.ID]; list != nil {
				list.ScrollTo(i, ui.Start)
			}
			a.invalidate()
			return true
		}
	}
	return false
}

// Invalidate asks for a frame.
func (a *App) Invalidate() { a.invalidate() }

// NewChat starts a conversation.
func (a *App) NewChat() { a.newChat() }

// WorkspaceLabel names a conversation's folder.
func (a *App) WorkspaceLabel(conv *agent.Conversation) string {
	if conv.Workspace != "" {
		return workspaceName(conv.Workspace)
	}
	return a.text.NoWorkspace()
}

// WorkspaceMenu lists the folders the user worked in.
func (a *App) WorkspaceMenu(conv *agent.Conversation) func(*ui.Menu) {
	return a.workspaceMenu(conv)
}

// ModelLabel names the conversation's model or its missing choice.
func (a *App) ModelLabel(conv *agent.Conversation) string { return a.modelLabel(conv) }

// HasModel reports whether the conversation has a usable model.
func (a *App) HasModel(conv *agent.Conversation) bool { return a.hasModel(conv) }

// Send sends text to the conversation.
func (a *App) Send(conv *agent.Conversation, text string) bool { return a.send(conv, text) }

// Queue queues text until the reply ends.
func (a *App) Queue(conv *agent.Conversation, text string) bool { return a.queue(conv, text) }

// Stop ends the reply that is streaming.
func (a *App) Stop(conv *agent.Conversation) { a.stop(conv) }

// OpenModelPicker shows the conversation's model choices.
func (a *App) OpenModelPicker(conv *agent.Conversation) { a.openModelPicker(conv) }

// SaveDraft saves the conversation's composer draft.
func (a *App) SaveDraft(conv *agent.Conversation) { a.saveDraftText(conv) }

// HasReasoning reports whether the model offers reasoning levels.
func (a *App) HasReasoning(conv *agent.Conversation) bool { return a.hasReasoning(conv) }

// ReasoningLabel names the conversation's reasoning level.
func (a *App) ReasoningLabel(conv *agent.Conversation) string { return a.reasoningLabel(conv) }

// ReasoningMenu lists the reasoning levels the composer offers.
func (a *App) ReasoningMenu(conv *agent.Conversation) func(*ui.Menu) {
	return a.reasoningMenu(conv)
}

// QueuePaused reports whether the conversation's queue waits for the user.
func (a *App) QueuePaused(conv *agent.Conversation) bool { return a.queuePaused(conv) }

// SendQueued sends the first waiting prompt.
func (a *App) SendQueued(conv *agent.Conversation) bool { return a.sendQueued(conv) }

// SteerQueued sends one waiting prompt now.
func (a *App) SteerQueued(conv *agent.Conversation, index int) bool {
	return a.steerQueued(conv, index)
}

// RemoveQueued drops one waiting prompt.
func (a *App) RemoveQueued(conv *agent.Conversation, index int) { a.removeQueued(conv, index) }

// BackgroundState returns the running commands' chip state.
func (a *App) BackgroundState() *views.BackgroundState { return &a.view.background }

// BackgroundJobs lists the conversation's running commands.
func (a *App) BackgroundJobs(conv *agent.Conversation) []job.Record {
	return a.runningJobs(conv.ID)
}

// StopBackground stops one background command.
func (a *App) StopBackground(id string) { a.stopBackground(id) }
