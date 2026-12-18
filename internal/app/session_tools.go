package app

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/workspace/job"
	"lingzhu/internal/workspace/tool"
)

// sessionToolsHandler runs codemode session operations for caller.
func (a *App) sessionToolsHandler(caller *agent.Conversation) tool.SessionHandler {
	return func(ctx context.Context, req tool.SessionRequest) (string, error) {
		switch req.Op {
		case "rename":
			return a.sessionRename(caller, req)
		case "move":
			return a.sessionMove(caller, req)
		case "search":
			return a.sessionSearch(caller, req)
		case "read":
			return a.sessionRead(caller, req)
		case "interrupt":
			return a.sessionInterrupt(caller, req)
		default:
			return "", fmt.Errorf("unknown session operation %q", req.Op)
		}
	}
}

// modelsHandler lists configured models for the codemode models tool.
func (a *App) modelsHandler(caller *agent.Conversation) tool.ModelsHandler {
	return func(ctx context.Context, req tool.ModelsRequest) (string, error) {
		own := a.modelRef(caller).Provider
		ordered := make([]provider.Config, 0, len(a.providers))
		for _, cfg := range a.providers {
			if cfg.ID == own {
				ordered = append([]provider.Config{cfg}, ordered...)
			} else {
				ordered = append(ordered, cfg)
			}
		}
		terms := strings.Fields(strings.ToLower(req.Query))
		type entry struct {
			cfg   provider.Config
			model provider.Model
		}
		var matches []entry
		for _, cfg := range ordered {
			if req.Provider != "" && !strings.EqualFold(cfg.ID, req.Provider) && !strings.EqualFold(cfg.Name, req.Provider) {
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
		limit := req.Limit
		if limit <= 0 {
			limit = 20
		}
		limit = min(limit, 100)
		offset := max(req.Offset, 0)
		if offset >= len(matches) {
			if len(matches) == 0 {
				return "No models matched.", nil
			}
			return fmt.Sprintf("No more models match (offset %d of %d).", offset, len(matches)), nil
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
		return strings.TrimSpace(b.String()), nil
	}
}

// sessionUpdate runs f on the UI thread and waits for its result.
func (a *App) sessionUpdate(f func() error) error {
	if a.closed {
		return fmt.Errorf("the app is closed")
	}
	done := make(chan error, 1)
	a.update(func() { done <- f() })
	return <-done
}

// sessionByID finds a saved conversation by its session ID or numeric chat ID.
func (a *App) sessionByID(id string) *agent.Conversation {
	if id == "" {
		return nil
	}
	for _, conv := range a.chats {
		if conv.SessionID == id {
			return conv
		}
	}
	if numeric, err := strconv.ParseUint(id, 10, 64); err == nil {
		return a.conversation(numeric)
	}
	return nil
}

// subChildByID finds one of caller's subagent conversations by its session ID.
func (a *App) subChildByID(caller *agent.Conversation, id string) *agent.Conversation {
	a.subagentMu.Lock()
	defer a.subagentMu.Unlock()
	if entry, ok := a.children[id]; ok && entry.parentID == caller.ID {
		return entry.conv
	}
	return nil
}

// resolveSessionConv returns the target conversation for id, defaulting to caller.
func (a *App) resolveSessionConv(caller *agent.Conversation, id string) (*agent.Conversation, string, error) {
	if id == "" {
		return caller, caller.SessionID, nil
	}
	if conv := a.sessionByID(id); conv != nil {
		return conv, conv.SessionID, nil
	}
	if child := a.subChildByID(caller, id); child != nil {
		return child, id, nil
	}
	return nil, "", fmt.Errorf("unknown session %q", id)
}

func (a *App) sessionRename(caller *agent.Conversation, req tool.SessionRequest) (string, error) {
	title := strings.Join(strings.Fields(req.Title), " ")
	if title == "" {
		return "", fmt.Errorf("title must not be empty")
	}
	conv, displayID, err := a.resolveSessionConv(caller, req.SessionID)
	if err != nil {
		return "", err
	}
	if err := a.sessionUpdate(func() error {
		conv.Title = title
		conv.TitleCustom = true
		conv.UpdatedAt = time.Now()
		if a.sessionByID(conv.SessionID) == conv {
			a.saveChats()
		}
		return nil
	}); err != nil {
		return "", err
	}
	return fmt.Sprintf("Renamed session %s to %q.", displayID, title), nil
}

func (a *App) sessionMove(caller *agent.Conversation, req tool.SessionRequest) (string, error) {
	dir := strings.TrimSpace(req.Directory)
	if dir == "" {
		return "", fmt.Errorf("directory must not be empty")
	}
	conv, displayID, err := a.resolveSessionConv(caller, req.SessionID)
	if err != nil {
		return "", err
	}
	if conv == caller || a.sessionByID(conv.SessionID) != conv {
		if a.subChildByID(caller, req.SessionID) != nil {
			return "", fmt.Errorf("a subagent session cannot move")
		}
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("destination %s: %w", dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("destination %s is not a directory", dir)
	}
	if err := a.sessionUpdate(func() error {
		conv.Workspace = dir
		conv.UpdatedAt = time.Now()
		a.saveChats()
		return nil
	}); err != nil {
		return "", err
	}
	text := fmt.Sprintf("Moved session %s to %s.", displayID, dir)
	if conv == caller {
		text += " Takes effect next turn."
	}
	return text, nil
}

// sessionCandidate is one searchable session: a saved chat or a caller subagent child.
type sessionCandidate struct {
	id        string
	title     string
	workspace string
	updated   time.Time
	conv      *agent.Conversation
	child     bool
}

func (a *App) sessionSearch(caller *agent.Conversation, req tool.SessionRequest) (string, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = 20
	}
	limit = min(limit, 100)
	offset := max(req.Offset, 0)
	terms := strings.Fields(strings.ToLower(req.Query))

	if req.SessionID != "" {
		conv, displayID, err := a.resolveSessionConv(caller, req.SessionID)
		if err != nil {
			return "", err
		}
		return sessionSearchInside(conv, displayID, terms, limit, offset), nil
	}

	var candidates []sessionCandidate
	for _, conv := range a.chats {
		if conv.Closed {
			continue
		}
		if req.Scope != "all" && conv.Workspace != caller.Workspace {
			continue
		}
		if req.Directory != "" && !withinDir(conv.Workspace, req.Directory) {
			continue
		}
		candidates = append(candidates, sessionCandidate{
			id: conv.SessionID, title: a.chatTitle(conv), workspace: conv.Workspace,
			updated: conv.UpdatedAt, conv: conv,
		})
	}
	if req.Subagents || req.Query != "" {
		a.subagentMu.Lock()
		for id, entry := range a.children {
			if entry.parentID != caller.ID {
				continue
			}
			title := entry.conv.Title
			if title == "" {
				title = "(subagent)"
			}
			candidates = append(candidates, sessionCandidate{
				id: id, title: title, workspace: entry.conv.Workspace,
				updated: entry.conv.UpdatedAt, conv: entry.conv, child: true,
			})
		}
		a.subagentMu.Unlock()
	}
	if len(terms) > 0 {
		filtered := candidates[:0]
		for _, candidate := range candidates {
			if sessionMatches(candidate.conv, candidate.title, candidate.workspace, terms) {
				filtered = append(filtered, candidate)
			}
		}
		candidates = filtered
	}
	slices.SortFunc(candidates, func(left, right sessionCandidate) int {
		if !left.updated.Equal(right.updated) {
			if left.updated.After(right.updated) {
				return -1
			}
			return 1
		}
		return strings.Compare(right.id, left.id)
	})
	if offset >= len(candidates) {
		if len(candidates) == 0 {
			return "No sessions matched.", nil
		}
		return fmt.Sprintf("No more sessions match (offset %d of %d).", offset, len(candidates)), nil
	}
	page := candidates[offset:min(offset+limit, len(candidates))]
	var b strings.Builder
	for _, candidate := range page {
		fmt.Fprintf(&b, "- %s | %s | %s | %s | %d messages\n",
			candidate.id, candidate.title, candidate.workspace,
			candidate.updated.Format(time.RFC3339), len(candidate.conv.Messages))
	}
	if remaining := len(candidates) - offset - len(page); remaining > 0 {
		fmt.Fprintf(&b, "\n(+%d more, offset %d)", remaining, offset+len(page))
	}
	return strings.TrimSpace(b.String()), nil
}

// sessionSearchInside lists messages of one session matching every term.
func sessionSearchInside(conv *agent.Conversation, displayID string, terms []string, limit, offset int) string {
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
		fmt.Fprintf(&b, "- msg %d | %s | %s\n", message.ID, roleName(message.Role), truncText(message.Text, 160))
	}
	if remaining := len(hits) - offset - len(page); remaining > 0 {
		fmt.Fprintf(&b, "\n(+%d more, offset %d)", remaining, offset+len(page))
	}
	return strings.TrimSpace(b.String())
}

func (a *App) sessionRead(caller *agent.Conversation, req tool.SessionRequest) (string, error) {
	conv, displayID, err := a.resolveSessionConv(caller, req.SessionID)
	if err != nil {
		return "", err
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 7
	}
	limit = min(limit, 50)
	messages := conv.Messages
	anchor := -1
	if req.MessageID != 0 {
		for i, message := range messages {
			if message.ID == req.MessageID {
				anchor = i
				break
			}
		}
		if anchor < 0 {
			return "", fmt.Errorf("message %d not found in session %s", req.MessageID, displayID)
		}
	}
	direction := req.Direction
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
		if req.Full {
			textLimit = 1000000
		}
		fmt.Fprintf(&b, "%d | %s | %s", message.ID, roleName(message.Role), truncText(message.Text, textLimit))
		if message.Err != "" {
			fmt.Fprintf(&b, " | error: %s", truncText(message.Err, 300))
		}
		b.WriteByte('\n')
		for _, part := range message.Parts {
			if part.Type != "tool" || part.Tool == "" {
				continue
			}
			if req.Full {
				fmt.Fprintf(&b, "  tool %s input=%s output=%s error=%s\n",
					part.Tool, truncText(part.Input, 1000), truncText(part.Output, 1000), truncText(part.Error, 300))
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

func (a *App) sessionInterrupt(caller *agent.Conversation, req tool.SessionRequest) (string, error) {
	id := strings.TrimSpace(req.SessionID)
	if id == "" {
		return "", fmt.Errorf("sessionID must not be empty")
	}
	if id == caller.SessionID || id == strconv.FormatUint(caller.ID, 10) {
		return "", fmt.Errorf("A session can't interrupt itself")
	}
	if outcome := a.cancelSubagent(caller, id); outcome != tool.OutcomeMissing {
		switch outcome {
		case tool.OutcomeCancelled:
			return fmt.Sprintf("Interrupted subagent %s.", id), nil
		default:
			return fmt.Sprintf("%s had already finished.", id), nil
		}
	}
	target := a.sessionByID(id)
	if target == nil {
		return "", fmt.Errorf("unknown session %q", id)
	}
	displayID := target.SessionID
	if displayID == "" {
		displayID = id
	}
	stoppedJobs := 0
	if a.jobs != nil {
		for _, record := range a.jobs.Running(target.ID) {
			if a.jobs.StopQuiet(record.ID, target.ID, "interrupted") == job.CancelStopped {
				stoppedJobs++
			}
		}
	}
	a.subagentMu.Lock()
	var recs []*backgroundSubagent
	for _, rec := range a.subagents {
		if rec.parentID == target.ID {
			rec.quiet = true
			recs = append(recs, rec)
		}
	}
	a.subagentMu.Unlock()
	for _, rec := range recs {
		rec.cancel()
	}
	wasRunning := target.Busy()
	if wasRunning {
		target.Stop()
	}
	if wasRunning || stoppedJobs > 0 {
		_ = a.sessionUpdate(func() error {
			a.saveChats()
			return nil
		})
	}
	if !wasRunning && stoppedJobs == 0 && len(recs) == 0 {
		return fmt.Sprintf("Session %s was not running.", displayID), nil
	}
	return fmt.Sprintf("Interrupted session %s.", displayID), nil
}

// sessionMatches reports whether every term appears in the title, workspace or any message.
func sessionMatches(conv *agent.Conversation, title, workspace string, terms []string) bool {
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

// withinDir reports whether path is dir or below it.
func withinDir(path, dir string) bool {
	if path == dir {
		return true
	}
	return strings.HasPrefix(path, strings.TrimSuffix(dir, "/")+"/")
}

// roleName names a message role for session readouts.
func roleName(role agent.Role) string {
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

// truncText collapses whitespace and clips text to n runes.
func truncText(text string, n int) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) > n {
		return string(runes[:n]) + "…"
	}
	return text
}
