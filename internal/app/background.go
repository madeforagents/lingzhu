package app

import (
	"strings"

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
		text := a.backgroundNotice(record)
		if record.Status == job.Canceled {
			if conv.Busy() {
				return
			}
			if conv.Notice(text) {
				a.saveChats()
				if a.Win != nil {
					a.Win.Invalidate()
				}
			}
			return
		}
		if conv.Busy() {
			a.pendingNotices[conv.ID] = append(a.pendingNotices[conv.ID], text)
			return
		}
		if !a.wake(conv, text) {
			a.pendingNotices[conv.ID] = append(a.pendingNotices[conv.ID], text)
		}
	})
}

// backgroundNotice says how a background command ended, with what it printed.
func (a *App) backgroundNotice(record job.Record) string {
	var b strings.Builder
	switch record.Status {
	case job.Done:
		b.WriteString(a.text.BackgroundDone(record.ExitCode))
	case job.Failed:
		b.WriteString(a.text.BackgroundFailed(record.Error))
	default:
		reason := record.Error
		if reason == "" {
			reason = string(record.Status)
		}
		b.WriteString(a.text.BackgroundStopped(reason))
	}
	b.WriteString("\n")
	b.WriteString(record.Command)
	if preview := strings.TrimSpace(record.Preview); preview != "" {
		b.WriteString("\n\n")
		b.WriteString(preview)
	}
	if record.OutputPath != "" {
		b.WriteString("\n\n")
		b.WriteString(a.text.ToolOutputSaved(record.OutputPath))
	}
	return b.String()
}
