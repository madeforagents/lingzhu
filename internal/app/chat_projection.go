package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"lingzhu/internal/agent"
	toolpkg "lingzhu/internal/tool"
)

// partRef is one visible part of a conversation, with the message that
// holds it.
type partRef struct {
	message *agent.Message
	index   int
	part    *agent.Part
}

// chatRow is one row of the message list: a message, or a run of activity
// messages folded into one group.
type chatRow struct {
	key        any
	message    *agent.Message
	parts      []partRef
	compaction bool
}

// chatRowSignature hashes the shape of a conversation's messages: what a row
// projection depends on. Text and part contents grow in place, so only a new
// message, a new part, or a part that gains text changes it.
func chatRowSignature(conv *agent.Conversation) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	mix := func(value uint64) {
		h ^= value
		h *= prime64
	}
	mix(uint64(len(conv.Summary)))
	mix(conv.SummaryCutoff)
	for _, m := range conv.Messages {
		mix(m.ID)
		mix(uint64(m.Role))
		mix(uint64(len(m.Parts)))
		if m.Text != "" {
			mix(1)
		}
		if m.Err != "" {
			mix(2)
		}
		for i := range m.Parts {
			mix(uint64(partKind(m.Parts[i].Type)))
			// A text part that gains text can stop a message folding into
			// an activity group, so its emptiness is part of the shape.
			if m.Parts[i].Text != "" {
				mix(3)
			}
		}
	}
	return h
}

// partKind numbers a part type, so the signature mixes a stable value.
func partKind(kind string) uint8 {
	switch kind {
	case agent.PartText:
		return 1
	case agent.PartTool:
		return 2
	case agent.PartReasoning:
		return 3
	}
	return 4
}

// rowsFor projects conv's messages into list rows, reusing the last
// projection while their shape has not changed, so a long conversation is
// not projected again on every frame.
func (v *viewState) rowsFor(conv *agent.Conversation) []chatRow {
	signature := chatRowSignature(conv)
	if cached, ok := v.rows[conv.ID]; ok && cached.signature == signature {
		return cached.rows
	}
	rows := chatRows(conv)
	v.rows[conv.ID] = &rowsCache{signature: signature, rows: rows}
	return rows
}

// one assistant message per model step, so a turn often holds several
// messages with one tool call each; they read as one activity until text,
// an error or a new turn breaks the run.
func chatRows(conv *agent.Conversation) []chatRow {
	messages := conv.Messages
	rows := make([]chatRow, 0, len(messages)+1)
	inserted := conv.Summary == ""
	insertCompaction := func() {
		if inserted {
			return
		}
		rows = append(rows, chatRow{
			key:        fmt.Sprintf("compaction:%d:%d", conv.ID, conv.SummaryCutoff),
			compaction: true,
		})
		inserted = true
	}
	for i := 0; i < len(messages); {
		if !inserted && messages[i].ID > conv.SummaryCutoff {
			insertCompaction()
		}
		message := messages[i]
		if !messageVisible(message) {
			i++
			continue
		}
		if !messageActivityOnly(message) {
			rows = append(rows, chatRow{key: message.ID, message: message})
			i++
			continue
		}
		parts := make([]partRef, 0, 4)
		tools := 0
		j := i
		for j < len(messages) && messageActivityOnly(messages[j]) {
			for k := range messages[j].Parts {
				switch messages[j].Parts[k].Type {
				case agent.PartTool:
					tools++
					parts = append(parts, partRef{
						message: messages[j],
						index:   k,
						part:    &messages[j].Parts[k],
					})
				case agent.PartReasoning:
					if reasoningVisible(messages[j].Parts[k]) {
						parts = append(parts, partRef{
							message: messages[j],
							index:   k,
							part:    &messages[j].Parts[k],
						})
					}
				}
			}
			j++
		}
		// The key stays as a second call turns a single row into a group.
		if tools > 1 {
			rows = append(rows, chatRow{key: fmt.Sprintf("parts:%d", message.ID), parts: parts})
		} else {
			for k := i; k < j; k++ {
				if !messageVisible(messages[k]) {
					continue
				}
				rows = append(rows, chatRow{key: fmt.Sprintf("parts:%d", messages[k].ID), message: messages[k]})
			}
		}
		i = j
	}
	insertCompaction()
	return rows
}

// messageActivityOnly reports whether a message holds only reasoning and
// tool calls, with no text or session error, so it can fold into an
// activity group.
func messageActivityOnly(m *agent.Message) bool {
	if m == nil || m.Role != agent.RoleAssistant || m.Err != "" || strings.TrimSpace(m.Text) != "" {
		return false
	}
	parts := 0
	for _, part := range m.Parts {
		switch part.Type {
		case agent.PartTool:
			parts++
		case agent.PartReasoning:
			if reasoningVisible(part) {
				parts++
			}
		case agent.PartText:
			if strings.TrimSpace(part.Text) != "" {
				return false
			}
		default:
			return false
		}
	}
	return parts > 0
}

// reasoningVisible reports whether a reasoning part has something to show:
// text, or a thought still coming. A finished part with no text leaves no
// empty row.
func reasoningVisible(part agent.Part) bool {
	if part.Type != agent.PartReasoning {
		return false
	}
	return strings.TrimSpace(part.Text) != "" ||
		part.Status == agent.PartRunning ||
		part.Status == agent.PartStreaming
}

// messagePartsVisible reports whether a message has a part worth drawing.
func messagePartsVisible(m *agent.Message) bool {
	for _, part := range m.Parts {
		switch part.Type {
		case agent.PartTool:
			return true
		case agent.PartText:
			if strings.TrimSpace(part.Text) != "" {
				return true
			}
		case agent.PartReasoning:
			if reasoningVisible(part) {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// messageVisible reports whether a message draws anything. A streaming
// message draws its waiting row; a finished empty one would only leave a
// gap.
func messageVisible(m *agent.Message) bool {
	if m == nil {
		return false
	}
	if m.Err != "" || strings.TrimSpace(m.Text) != "" {
		return true
	}
	if m.Role == agent.RoleAssistant && !m.Done {
		return true
	}
	if len(m.ToolCalls) > 0 {
		return true
	}
	for _, part := range m.Parts {
		switch part.Type {
		case agent.PartTool:
			return true
		case agent.PartText:
			if strings.TrimSpace(part.Text) != "" {
				return true
			}
		case agent.PartReasoning:
			if reasoningVisible(part) {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// toolGroupCounts counts a group's calls, counting a file read or changed
// more than once only once.
func toolGroupCounts(tools []partRef) (edits, reads, searches, shells, others int) {
	edited := map[string]bool{}
	read := map[string]bool{}
	for _, tool := range tools {
		part := tool.part
		if part.Type != agent.PartTool {
			continue
		}
		desc := toolpkg.Describe(part.Tool)
		switch desc.Kind {
		case toolpkg.KindRead:
			if path := toolInputValue(part.Input, "path"); path != "" && desc.Path {
				read[filepath.Clean(path)] = true
			} else {
				reads++
			}
		case toolpkg.KindEdit:
			if path := toolInputValue(part.Input, "path"); path != "" && desc.Path {
				edited[filepath.Clean(path)] = true
			} else {
				edits++
			}
		case toolpkg.KindSearch:
			searches++
		case toolpkg.KindShell:
			shells++
		default:
			others++
		}
	}
	edits += len(edited)
	reads += len(read)
	return edits, reads, searches, shells, others
}
