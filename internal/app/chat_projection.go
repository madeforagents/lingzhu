package app

import (
	"fmt"
	"path/filepath"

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
	key     any
	message *agent.Message
	parts   []partRef
}

// chatRows projects messages into the rows the list draws. Opencode creates
// one assistant message per model step, so a turn often holds several
// messages with one tool call each; they read as one activity until text,
// an error or a new turn breaks the run.
func chatRows(conv *agent.Conversation) []chatRow {
	messages := conv.Messages
	rows := make([]chatRow, 0, len(messages))
	for i := 0; i < len(messages); {
		message := messages[i]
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
					parts = append(parts, partRef{
						message: messages[j],
						index:   k,
						part:    &messages[j].Parts[k],
					})
				}
			}
			j++
		}
		// The key stays as a second call turns a single row into a group.
		if tools > 1 {
			rows = append(rows, chatRow{key: fmt.Sprintf("parts:%d", message.ID), parts: parts})
		} else {
			for k := i; k < j; k++ {
				rows = append(rows, chatRow{key: fmt.Sprintf("parts:%d", messages[k].ID), message: messages[k]})
			}
		}
		i = j
	}
	return rows
}

// messageActivityOnly reports whether a message holds only reasoning and
// tool calls, with no text or session error, so it can fold into an
// activity group.
func messageActivityOnly(m *agent.Message) bool {
	if m == nil || m.Role != agent.RoleAssistant || m.Err != "" || m.Text != "" {
		return false
	}
	parts := 0
	for _, part := range m.Parts {
		switch part.Type {
		case agent.PartTool, agent.PartReasoning:
			parts++
		case agent.PartText:
			if part.Text != "" {
				return false
			}
		default:
			return false
		}
	}
	return parts > 0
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
