// Package session formats session search, readouts and model lists for tools.
package session

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
)

// Candidate is one searchable saved chat or subagent session.
type Candidate struct {
	ID        string
	Title     string
	Workspace string
	Updated   time.Time
	Conv      *agent.Conversation
}

// Models lists configured models for the models tool, keeping the caller's provider first.
func Models(providers []provider.Config, own, query, providerFilter string, limit, offset int) string {
	ordered := make([]provider.Config, 0, len(providers))
	for _, cfg := range providers {
		if cfg.ID == own {
			ordered = append([]provider.Config{cfg}, ordered...)
		} else {
			ordered = append(ordered, cfg)
		}
	}
	terms := strings.Fields(strings.ToLower(query))
	type entry struct {
		cfg   provider.Config
		model provider.Model
	}
	var matches []entry
	for _, cfg := range ordered {
		if providerFilter != "" && !strings.EqualFold(cfg.ID, providerFilter) && !strings.EqualFold(cfg.Name, providerFilter) {
			continue
		}
		for _, model := range cfg.Models {
			if model.Disabled {
				continue
			}
			haystack := strings.ToLower(cfg.ID + "/" + model.ID + " " + model.Name)
			matched := true
			for _, term := range terms {
				if !strings.Contains(haystack, term) {
					matched = false
					break
				}
			}
			if matched {
				matches = append(matches, entry{cfg, model})
			}
		}
	}
	if limit <= 0 {
		limit = 20
	}
	limit = min(limit, 100)
	offset = max(offset, 0)
	if offset >= len(matches) {
		if len(matches) == 0 {
			return "No models matched."
		}
		return fmt.Sprintf("No more models match (offset %d of %d).", offset, len(matches))
	}
	page := matches[offset:min(offset+limit, len(matches))]
	var b strings.Builder
	last := ""
	for _, item := range page {
		if item.cfg.ID != last {
			last = item.cfg.ID
			name := item.cfg.Name
			if name == "" {
				name = item.cfg.ID
			}
			fmt.Fprintf(&b, "- %s (%s):\n", item.cfg.ID, name)
		}
		title := item.model.Name
		if title == "" {
			title = item.model.ID
		}
		fmt.Fprintf(&b, "  - %s/%s — %s\n", item.cfg.ID, item.model.ID, title)
	}
	if remaining := len(matches) - offset - len(page); remaining > 0 {
		fmt.Fprintf(&b, "\n(+%d more, offset %d)", remaining, offset+len(page))
	}
	return strings.TrimSpace(b.String())
}

// Search filters, orders and pages session candidates.
func Search(candidates []Candidate, terms []string, limit, offset int) string {
	if len(terms) > 0 {
		filtered := candidates[:0]
		for _, candidate := range candidates {
			if Matches(candidate.Conv, candidate.Title, candidate.Workspace, terms) {
				filtered = append(filtered, candidate)
			}
		}
		candidates = filtered
	}
	slices.SortFunc(candidates, func(left, right Candidate) int {
		if !left.Updated.Equal(right.Updated) {
			if left.Updated.After(right.Updated) {
				return -1
			}
			return 1
		}
		return strings.Compare(right.ID, left.ID)
	})
	if offset >= len(candidates) {
		if len(candidates) == 0 {
			return "No sessions matched."
		}
		return fmt.Sprintf("No more sessions match (offset %d of %d).", offset, len(candidates))
	}
	page := candidates[offset:min(offset+limit, len(candidates))]
	var b strings.Builder
	for _, candidate := range page {
		fmt.Fprintf(&b, "- %s | %s | %s | %s | %d messages\n",
			candidate.ID, candidate.Title, candidate.Workspace,
			candidate.Updated.Format(time.RFC3339), len(candidate.Conv.Messages))
	}
	if remaining := len(candidates) - offset - len(page); remaining > 0 {
		fmt.Fprintf(&b, "\n(+%d more, offset %d)", remaining, offset+len(page))
	}
	return strings.TrimSpace(b.String())
}

// SearchInside lists messages of one session matching every term.
func SearchInside(conv *agent.Conversation, displayID string, terms []string, limit, offset int) string {
	var hits []*agent.Message
	for _, message := range conv.Messages {
		matched := true
		text := strings.ToLower(message.Text)
		for _, term := range terms {
			if !strings.Contains(text, term) {
				matched = false
				break
			}
		}
		if matched {
			hits = append(hits, message)
		}
	}
	if offset >= len(hits) {
		if len(hits) == 0 {
			return fmt.Sprintf("No messages in session %s matched.", displayID)
		}
		return fmt.Sprintf("No more messages match (offset %d of %d).", offset, len(hits))
	}
	page := hits[offset:min(offset+limit, len(hits))]
	var b strings.Builder
	for _, message := range page {
		fmt.Fprintf(&b, "- msg %d | %s | %s\n", message.ID, RoleName(message.Role), Truncate(message.Text, 160))
	}
	if remaining := len(hits) - offset - len(page); remaining > 0 {
		fmt.Fprintf(&b, "\n(+%d more, offset %d)", remaining, offset+len(page))
	}
	return strings.TrimSpace(b.String())
}

// Read renders a message window around an anchor, or the newest messages.
func Read(conv *agent.Conversation, displayID string, messageID uint64, direction string, limit int, full bool) (string, error) {
	if limit <= 0 {
		limit = 7
	}
	limit = min(limit, 50)
	messages := conv.Messages
	anchor := -1
	if messageID != 0 {
		for i, message := range messages {
			if message.ID == messageID {
				anchor = i
				break
			}
		}
		if anchor < 0 {
			return "", fmt.Errorf("message %d not found in session %s", messageID, displayID)
		}
	}
	if direction == "" {
		direction = "around"
	}
	start, end := 0, 0
	switch {
	case anchor >= 0 && direction == "before":
		end = anchor
		start = max(0, end-limit)
	case anchor >= 0 && direction == "after":
		start = anchor + 1
		end = min(len(messages), start+limit)
	case anchor >= 0:
		start = max(0, anchor-limit/2)
		if start+limit < len(messages) && anchor < start+limit {
			end = start + limit
		} else {
			end = len(messages)
			start = max(0, end-limit)
		}
	case direction == "after":
		start, end = 0, min(len(messages), limit)
	default:
		end = len(messages)
		start = max(0, end-limit)
	}
	if start >= end {
		return fmt.Sprintf("No messages in that range of session %s.", displayID), nil
	}
	var b strings.Builder
	for _, message := range messages[start:end] {
		textLimit := 300
		if full {
			textLimit = 1000000
		}
		fmt.Fprintf(&b, "%d | %s | %s", message.ID, RoleName(message.Role), Truncate(message.Text, textLimit))
		if message.Err != "" {
			fmt.Fprintf(&b, " | error: %s", Truncate(message.Err, 300))
		}
		b.WriteByte('\n')
		for _, part := range message.Parts {
			if part.Type != "tool" || part.Tool == "" {
				continue
			}
			if full {
				fmt.Fprintf(&b, "  tool %s input=%s output=%s error=%s\n",
					part.Tool, Truncate(part.Input, 1000), Truncate(part.Output, 1000), Truncate(part.Error, 300))
			} else {
				fmt.Fprintf(&b, "  tool %s\n", part.Tool)
			}
		}
	}
	if start > 0 {
		fmt.Fprintf(&b, "\nolder: messageID %d with direction before", messages[start].ID)
	}
	if end < len(messages) {
		fmt.Fprintf(&b, "\nnewer: messageID %d with direction after", messages[end-1].ID)
	}
	return strings.TrimSpace(b.String()), nil
}

// Matches reports whether every term appears in the title, workspace or any message.
func Matches(conv *agent.Conversation, title, workspace string, terms []string) bool {
	var b strings.Builder
	b.WriteString(strings.ToLower(title + " " + workspace))
	for _, message := range conv.Messages {
		b.WriteString("\n")
		b.WriteString(strings.ToLower(message.Text))
	}
	haystack := b.String()
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

// WithinDir reports whether path is dir or below it.
func WithinDir(path, dir string) bool {
	if path == dir {
		return true
	}
	return strings.HasPrefix(path, strings.TrimSuffix(dir, "/")+"/")
}

// RoleName names a message role for session readouts.
func RoleName(role agent.Role) string {
	switch role {
	case agent.RoleUser:
		return "user"
	case agent.RoleAssistant:
		return "assistant"
	case agent.RoleSystem:
		return "system"
	case agent.RoleTool:
		return "tool"
	case agent.RoleNotice:
		return "notice"
	default:
		return "unknown"
	}
}

// Truncate collapses whitespace and clips text to n runes.
func Truncate(text string, n int) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) > n {
		return string(runes[:n]) + "…"
	}
	return text
}
