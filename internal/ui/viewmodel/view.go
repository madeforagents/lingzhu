package viewmodel

import (
	"time"

	"lingzhu/internal/assistant/agent"
)

// Roles the timeline draws.
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleNotice    = "notice"
)

// Part types, statuses, outcomes and errors the views draw.
const (
	PartText      = agent.PartText
	PartTool      = agent.PartTool
	PartReasoning = agent.PartReasoning
	PartImage     = agent.PartImage
	PartNotice    = agent.PartNotice

	PartStreaming = agent.PartStreaming
	PartRunning   = agent.PartRunning
	PartDone      = agent.PartDone
	PartError     = agent.PartError

	ErrorCanceled  = agent.ErrorCanceled
	ErrorDenied    = agent.ErrorDenied
	ErrorDismissed = agent.ErrorDismissed

	NoticeFailed  = agent.NoticeFailed
	NoticeStopped = agent.NoticeStopped

	ErrToolLimit = agent.ErrToolLimit
)

// Part is the read-only part a view draws.
type Part struct {
	Type        string
	Text        string
	Status      string
	ToolCallID  string
	Tool        string
	Input       string
	Output      string
	Error       string
	ErrorKind   string
	Diff        string
	OutputID    string
	Truncated   bool
	Outcome     string
	Image       string
	Images      []string
	Loaded      []string
	StartedAt   int64
	CompletedAt int64
}

// Message is the read-only message a view draws.
type Message struct {
	ID          uint64
	Role        string
	Text        string
	Done        bool
	Err         string
	Interrupted bool
	Parts       []Part
	Notice      *Part
	CostLabel   string
}

// SearchItem is one conversation row the search dialog draws.
type SearchItem struct {
	ID        uint64
	Title     string
	Closed    bool
	UpdatedAt time.Time
}

// BackgroundJob is one running command the background chip draws.
type BackgroundJob struct {
	ID       string
	Command  string
	Stopping bool
}

// PermissionDecision is the answer the permission dialog reports.
type PermissionDecision uint8

const (
	DenyOnce PermissionDecision = iota
	AllowOnce
	AllowAlways
)

// ModelRef names a provider and model in the picker.
type ModelRef struct {
	Provider string
	Model    string
}

// PresetID names a built-in provider preset in the settings dialog.
type PresetID string

const (
	PresetCustom     PresetID = "custom"
	PresetOpenCodeGo PresetID = "opencode-go"
)

// ProviderModel is one model row the settings dialog draws.
type ProviderModel struct {
	ID       string
	Name     string
	Disabled bool
}

// viewRole maps a domain role to the name a view compares.
func viewRole(role agent.Role) string {
	switch role {
	case agent.RoleUser:
		return RoleUser
	case agent.RoleAssistant:
		return RoleAssistant
	case agent.RoleNotice:
		return RoleNotice
	default:
		return "other"
	}
}

// viewPart copies one domain part into the view's read-only part.
func viewPart(part agent.Part) Part {
	return Part{
		Type:        part.Type,
		Text:        part.Text,
		Status:      part.Status,
		ToolCallID:  part.ToolCallID,
		Tool:        part.Tool,
		Input:       part.Input,
		Output:      part.Output,
		Error:       part.Error,
		ErrorKind:   part.ErrorKind,
		Diff:        part.Diff,
		OutputID:    part.OutputID,
		Truncated:   part.Truncated,
		Outcome:     part.Outcome,
		Image:       part.Image,
		Images:      append([]string(nil), part.Images...),
		Loaded:      append([]string(nil), part.Loaded...),
		StartedAt:   part.StartedAt,
		CompletedAt: part.CompletedAt,
	}
}

// viewMessage copies one domain message into the view's read-only message.
func viewMessage(m *agent.Message) *Message {
	if m == nil {
		return nil
	}
	view := &Message{
		ID:          m.ID,
		Role:        viewRole(m.Role),
		Text:        m.Text,
		Done:        m.Done,
		Err:         m.Err,
		Interrupted: messageInterrupted(m),
		CostLabel:   MessageCostLabel(m),
	}
	if len(m.Parts) > 0 {
		view.Parts = make([]Part, len(m.Parts))
		for i := range m.Parts {
			view.Parts[i] = viewPart(m.Parts[i])
			if m.Parts[i].Type == agent.PartNotice && view.Notice == nil {
				view.Notice = &view.Parts[i]
			}
		}
	}
	return view
}

// messageInterrupted reports whether m ended because the user stopped it.
func messageInterrupted(m *agent.Message) bool {
	return m != nil && m.Err == "" && m.Meta != nil && m.Meta.Error != nil && m.Meta.Error.Kind == agent.ErrorCanceled
}
