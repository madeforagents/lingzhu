package app

import (
	"strings"

	"lingzhu/internal/agent"
	"lingzhu/internal/job"
)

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
		text := a.backgroundNotice(record, !linked)
		card := a.backgroundCard(record, !linked)
		if record.Status == job.Canceled {
			if conv.Busy() {
				return
			}
			if conv.NoticeCard(text, card) {
				a.saveChats()
				if a.Win != nil {
					a.Win.Invalidate()
				}
			}
			return
		}
		if conv.Busy() {
			a.pendingNotices[conv.ID] = append(a.pendingNotices[conv.ID], pendingNotice{text: text, card: card})
			return
		}
		if !a.wake(conv, text, card) {
			a.pendingNotices[conv.ID] = append(a.pendingNotices[conv.ID], pendingNotice{text: text, card: card})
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
			part.OutputPath = record.OutputPath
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
		Title:   a.backgroundLabel(record),
		Command: record.Command,
		Path:    record.OutputPath,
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

// backgroundLabel says how a background command ended in one word.
func (a *App) backgroundLabel(record job.Record) string {
	switch record.Status {
	case job.Done:
		return a.text.BackgroundFinished()
	case job.Failed:
		return a.text.BackgroundFailedLine()
	default:
		return a.text.BackgroundStoppedLine()
	}
}

// backgroundStatus says how a background command ended.
func (a *App) backgroundStatus(record job.Record) string {
	switch record.Status {
	case job.Done:
		return a.text.BackgroundDone(record.ExitCode)
	case job.Failed:
		return a.text.BackgroundFailed(record.Error)
	default:
		reason := record.Error
		if reason == "" {
			reason = string(record.Status)
		}
		return a.text.BackgroundStopped(reason)
	}
}

// backgroundNotice says how a background command ended; withOutput adds what it printed.
func (a *App) backgroundNotice(record job.Record, withOutput bool) string {
	var b strings.Builder
	b.WriteString(a.backgroundStatus(record))
	b.WriteString("\n")
	b.WriteString(record.Command)
	if withOutput {
		if preview := strings.TrimSpace(record.Preview); preview != "" {
			b.WriteString("\n\n")
			b.WriteString(preview)
		}
	}
	if record.OutputPath != "" {
		b.WriteString("\n\n")
		b.WriteString(a.text.ToolOutputSaved(record.OutputPath))
	}
	return b.String()
}
