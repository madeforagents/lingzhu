package app

import (
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/convqueue"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/workspace/job"
)

// backgroundJobs wraps the manager running shell commands off the UI thread.
type backgroundJobs struct {
	manager *job.Manager
}

// running lists the commands a conversation still runs.
func (b *backgroundJobs) running(convID uint64) []job.Record {
	if b.manager == nil {
		return nil
	}
	return b.manager.Running(convID)
}

// stop asks one running command to stop and reports whether a manager exists.
func (b *backgroundJobs) stop(id, reason string) bool {
	if b.manager == nil {
		return false
	}
	b.manager.Stop(id, reason)
	return true
}

// interrupt stops target's running commands quietly and counts the stopped ones.
func (b *backgroundJobs) interrupt(convID uint64, reason string) int {
	if b.manager == nil {
		return 0
	}
	stopped := 0
	for _, record := range b.manager.Running(convID) {
		if b.manager.StopQuiet(record.ID, convID, reason) == job.CancelStopped {
			stopped++
		}
	}
	return stopped
}

// close ends the manager, as closing the app does.
func (b *backgroundJobs) close() {
	if b.manager != nil {
		b.manager.Close()
	}
}

// runningJobs lists the commands a conversation still runs.
func (a *App) runningJobs(convID uint64) []job.Record {
	return a.background.running(convID)
}

// stopBackground asks a running command to stop and redraws its row.
func (a *App) stopBackground(id string) {
	if !a.background.stop(id, a.text.BackgroundUserStopped()) {
		return
	}
	a.touchScopes(scopeChat)
}

// backgroundDone schedules a finished background command's result for the UI thread.
func (a *App) backgroundDone(record job.Record) {
	a.postEvent(backgroundDoneEvent{record: record})
}

// applyBackgroundDone adds a finished background command's result to its conversation and wakes it.
func (a *App) applyBackgroundDone(record job.Record) {
	if a.closed {
		return
	}
	conv := a.conversation(record.ConversationID)
	if conv == nil || conv.Closed {
		return
	}
	record.Preview = a.redactAllEnvSecrets(record.Preview)
	record.Error = a.redactAllEnvSecrets(record.Error)
	linked := a.finishBackgroundCall(conv, record)
	text := viewmodel.BackgroundNotice(record, !linked, a.text)
	card := a.backgroundCard(record, !linked)
	if record.Status == job.Canceled {
		if conv.Busy() {
			return
		}
		if conv.NoticeCard(text, card) {
			a.saveChats()
			if pos := lastMessagePosition(conv); pos >= 0 {
				a.saveMessageAt(conv, pos)
			}
			a.touchScopes(scopeConversation)
		}
		return
	}
	if conv.Busy() {
		a.queues.AddNotice(conv.ID, convqueue.Notice{Text: text, Card: card})
		return
	}
	if !a.wake(conv, text, card) {
		a.queues.AddNotice(conv.ID, convqueue.Notice{Text: text, Card: card})
	}
}

// finishBackgroundCall puts how a background command ended under the call that started it.
func (a *App) finishBackgroundCall(conv *agent.Conversation, record job.Record) bool {
	if record.CallID == "" || conv.Busy() {
		return false
	}
	for pos, m := range conv.Messages {
		for i := range m.Parts {
			part := &m.Parts[i]
			if part.Type != agent.PartTool || part.ToolCallID != record.CallID {
				continue
			}
			part.Output = record.CallOutput()
			part.OutputID = record.OutputID
			part.Truncated = strings.HasPrefix(record.Preview, "(output truncated)")
			part.CompletedAt = record.CompletedAt
			a.saveMessageNow(conv.ID, pos, m)
			return true
		}
	}
	return false
}

// backgroundCard is the timeline row that shows how a background command ended.
func (a *App) backgroundCard(record job.Record, withOutput bool) *agent.NoticeCard {
	card := &agent.NoticeCard{
		Kind:    agent.NoticeBackground,
		Title:   viewmodel.BackgroundLabel(record, a.text),
		Command: record.Command,
		ID:      record.OutputID,
		CallID:  record.CallID,
		Outcome: agent.NoticeDone,
	}
	switch record.Status {
	case job.Failed:
		card.Outcome = agent.NoticeFailed
	case job.Canceled, job.TimedOut, job.Interrupted:
		card.Outcome = agent.NoticeStopped
	}
	if withOutput {
		card.Output = strings.TrimSpace(record.Preview)
	}
	return card
}
