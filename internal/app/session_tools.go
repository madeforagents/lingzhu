package app

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/session"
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
	return func(_ context.Context, req tool.ModelsRequest) (string, error) {
		return session.Models(a.providers, a.modelRef(caller).Provider, req.Query, req.Provider, req.Limit, req.Offset), nil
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
		return session.SearchInside(conv, displayID, terms, limit, offset), nil
	}

	var candidates []session.Candidate
	for _, conv := range a.chats {
		if conv.Closed {
			continue
		}
		if req.Scope != "all" && conv.Workspace != caller.Workspace {
			continue
		}
		if req.Directory != "" && !session.WithinDir(conv.Workspace, req.Directory) {
			continue
		}
		candidates = append(candidates, session.Candidate{
			ID: conv.SessionID, Title: a.chatTitle(conv), Workspace: conv.Workspace,
			Updated: conv.UpdatedAt, Conv: conv,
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
			candidates = append(candidates, session.Candidate{
				ID: id, Title: title, Workspace: entry.conv.Workspace,
				Updated: entry.conv.UpdatedAt, Conv: entry.conv,
			})
		}
		a.subagentMu.Unlock()
	}
	return session.Search(candidates, terms, limit, offset), nil
}

func (a *App) sessionRead(caller *agent.Conversation, req tool.SessionRequest) (string, error) {
	conv, displayID, err := a.resolveSessionConv(caller, req.SessionID)
	if err != nil {
		return "", err
	}
	return session.Read(conv, displayID, req.MessageID, req.Direction, req.Limit, req.Full)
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
