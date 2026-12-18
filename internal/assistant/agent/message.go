package agent

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// Snapshot returns a copy safe to keep while the message keeps streaming.
func (m *Message) Snapshot() *Message {
	copied := *m
	copied.Parts = append([]Part(nil), m.Parts...)
	copied.ToolCalls = append([]ToolCall(nil), m.ToolCalls...)
	if m.Meta != nil {
		meta := *m.Meta
		if m.Meta.Tokens != nil {
			tokens := *m.Meta.Tokens
			meta.Tokens = &tokens
		}
		if m.Meta.Error != nil {
			failure := *m.Meta.Error
			meta.Error = &failure
		}
		meta.Native = append(json.RawMessage(nil), m.Meta.Native...)
		copied.Meta = &meta
	}
	return &copied
}

// Finish marks a message whole and records when its model call ended.
func (m *Message) Finish() {
	m.Done = true
	if m.Meta != nil && m.Meta.CompletedAt == 0 {
		m.Meta.CompletedAt = time.Now().UnixMilli()
	}
}

// StopTools marks the tool parts a stop cut short as canceled.
func (m *Message) StopTools() {
	now := time.Now().UnixMilli()
	for i := range m.Parts {
		if m.Parts[i].Type != PartTool {
			continue
		}
		if m.Parts[i].Status != PartRunning && m.Parts[i].Status != PartStreaming {
			continue
		}
		m.Parts[i].Status = PartError
		m.Parts[i].Error = context.Canceled.Error()
		m.Parts[i].ErrorKind = ErrorCanceled
		if m.Parts[i].CompletedAt == 0 {
			m.Parts[i].CompletedAt = now
		}
	}
}

// FailTools marks streamed tool inputs that never ran because the model failed.
func (m *Message) FailTools(message string) {
	if message == "" {
		return
	}
	now := time.Now().UnixMilli()
	for i := range m.Parts {
		if m.Parts[i].Type != PartTool || m.Parts[i].Status != PartStreaming {
			continue
		}
		m.Parts[i].Status = PartError
		m.Parts[i].Error = message
		if m.Parts[i].CompletedAt == 0 {
			m.Parts[i].CompletedAt = now
		}
	}
}

// PartsDone stops the streaming mark of every text and reasoning part.
func (m *Message) PartsDone() {
	for i := range m.Parts {
		if (m.Parts[i].Type == PartText || m.Parts[i].Type == PartReasoning) && m.Parts[i].Status == PartStreaming {
			m.Parts[i].Status = PartDone
		}
	}
}

// toolOutput is what a tool call returned, as the model reads it.
func (m *Message) toolOutput(callID string) string {
	for _, part := range m.Parts {
		if part.Type != PartTool || part.ToolCallID != callID {
			continue
		}
		if part.Error != "" {
			return "Error: " + part.Error
		}
		if part.Output != "" {
			return part.Output
		}
		return "Tool returned no output"
	}
	return "Tool returned no output"
}

// toolImages are the pictures a tool call returned, in order.
func (m *Message) toolImages(callID string) []string {
	for _, part := range m.Parts {
		if part.Type != PartTool || part.ToolCallID != callID {
			continue
		}
		var images []string
		if part.Image != "" {
			images = append(images, part.Image)
		}
		for _, image := range part.Images {
			if image != "" {
				images = append(images, image)
			}
		}
		return images
	}
	return nil
}

// ToolCallsFromParts restores the calls an assistant message made from its persisted tool parts.
func ToolCallsFromParts(parts []Part) []ToolCall {
	var calls []ToolCall
	for _, part := range parts {
		if part.Type != PartTool || part.ToolCallID == "" {
			continue
		}
		if part.Status == PartStreaming || (!part.Dispatched && part.Status == PartError && part.StartedAt == 0) {
			continue
		}
		calls = append(calls, ToolCall{
			ID:        part.ToolCallID,
			Name:      part.Tool,
			Arguments: part.Input,
		})
	}
	return calls
}

// SyncParts makes Text and ToolCalls agree with Parts, which is the one record of what a message holds. A message that only has text gets a text part.
func (m *Message) SyncParts() {
	if len(m.Parts) == 0 {
		if m.Text != "" {
			m.Parts = []Part{{Type: PartText, Text: m.Text, Status: PartDone}}
		}
		m.ToolCalls = nil
		return
	}
	var text strings.Builder
	for i := range m.Parts {
		if m.Parts[i].Type == PartText {
			text.WriteString(m.Parts[i].Text)
		}
	}
	m.Text = text.String()
	m.ToolCalls = ToolCallsFromParts(m.Parts)
}

// Normalize makes a loaded conversation whole: a reply that was streaming when the app quit comes back finished, and one that never got anything goes.
func (conv *Conversation) Normalize() {
	conv.Compacting = false
	conv.stopping.Store(false)
	conv.running.Store(false)
	for _, m := range conv.Messages {
		if m.Role == RoleAssistant && !m.Done && m.Err == "" {
			if m.Meta == nil {
				m.Meta = &MessageMeta{}
			}
			m.Meta.Retry = nil
			if m.Meta.Error == nil {
				m.Meta.Error = &MessageError{Kind: ErrorCanceled, Message: context.Canceled.Error()}
			}
		}
		m.Done = true
		for i := range m.Parts {
			switch m.Parts[i].Status {
			case PartRunning:
				if m.Parts[i].Type == PartTool {
					m.Parts[i].Dispatched = true
					m.Parts[i].Status = PartError
					m.Parts[i].Error = context.Canceled.Error()
					m.Parts[i].ErrorKind = ErrorCanceled
					if m.Parts[i].CompletedAt == 0 {
						m.Parts[i].CompletedAt = time.Now().UnixMilli()
					}
				} else {
					m.Parts[i].Status = PartDone
				}
			case PartStreaming:
				if m.Parts[i].Type == PartTool {
					m.Parts[i].Status = PartError
					m.Parts[i].Error = context.Canceled.Error()
					m.Parts[i].ErrorKind = ErrorCanceled
				} else {
					m.Parts[i].Status = PartDone
				}
			}
		}
		m.SyncParts()
	}
	if n := len(conv.Messages); n > 0 {
		last := conv.Messages[n-1]
		if last.Role == RoleAssistant && last.Text == "" && last.Err == "" && len(last.Parts) == 0 {
			conv.Messages = conv.Messages[:n-1]
		}
	}
}
