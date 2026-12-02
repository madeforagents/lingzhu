package app

import (
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/convqueue"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/workspace/job"
)

// runningJobs lists the commands a conversation still runs.
func (a *App) runningJobs(convID uint64) []job.Record {
	if a.jobs == nil {
		return nil
	}
	return a.jobs.Running(convID)
}

// stopBackground asks a running command to stop and redraws its row.
func (a *App) stopBackground(id string) {
	if a.jobs == nil {
		return
	}
	a.jobs.Stop(id, a.text.BackgroundUserStopped())
	a.invalidate()
}

// backgroundDone adds a finished background command's result to its conversation and wakes it.
func (a *App) backgroundDone(record job.Record) {
	a.update(func() {
		if a.closed {
			return
		}
		conv := a.conversation(record.ConversationID)
		if conv == nil || conv.Closed {
			return
		}
		linked := a.finishBackgroundCall(conv, record)
		text := viewmodel.BackgroundNotice(record, !linked, a.text)
		card := a.backgroundCard(record, !linked)
		if record.Status == job.Canceled {
			if conv.Busy() {
				return
			}
			if conv.NoticeCard(text, card) {
				a.saveChats()
				a.invalidate()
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
	})
}

// finishBackgroundCall puts how a background command ended under the call that started it.
func (a *App) finishBackgroundCall(conv *agent.Conversation, record job.Record) bool {
	if record.CallID == "" {
		return false
	}
	for _, m := range conv.Messages {
		for i := range m.Parts {
			part := &m.Parts[i]
			if part.Type != agent.PartTool || part.ToolCallID != record.CallID {
				continue
			}
			part.Output = backgroundCallOutput(record)
			part.OutputID = record.OutputID
			part.Truncated = strings.HasPrefix(record.Preview, "(output truncated)")
			part.CompletedAt = record.CompletedAt
			return true
		}
	}
	return false
}

// backgroundCallOutput is what a background command's call shows once it ends.
func backgroundCallOutput(record job.Record) string {
	text := strings.TrimSpace(strings.TrimPrefix(record.Preview, "(output truncated)\n"))
	if text == "" {
		return "(no output)"
	}
	return text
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
