package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

// SessionRequest is one operation for the session handler, which owns the app's conversations.
type SessionRequest struct {
	Op        string
	SessionID string
	Title     string
	Directory string
	Query     string
	Scope     string
	MessageID uint64
	Direction string
	Limit     int
	Offset    int
	Full      bool
	Subagents bool
	Provider  string
}

// SessionHandler runs one session operation for the calling conversation.
type SessionHandler func(ctx context.Context, req SessionRequest) (string, error)

// ModelsRequest asks the models handler for matching models.
type ModelsRequest struct {
	Query    string
	Provider string
	Limit    int
	Offset   int
}

// ModelsHandler lists models for the models tool.
type ModelsHandler func(ctx context.Context, req ModelsRequest) (string, error)

// SetSessionHandler lets the codemode session tools reach the app's conversations.
func (r *Runtime) SetSessionHandler(fn SessionHandler) { r.sessions = fn }

// SetModelsHandler lets the codemode models tool list the app's models.
func (r *Runtime) SetModelsHandler(fn ModelsHandler) { r.listModels = fn }

// codemodeTools are tools callable only inside execute, never as direct tools.
func (r *Runtime) codemodeTools() []Tool {
	var out []Tool
	if r.sessions != nil {
		out = append(out, SessionRename{}, SessionMove{}, SessionSearch{}, SessionRead{}, SessionInterrupt{})
	}
	if r.listModels != nil {
		out = append(out, SessionModels{})
	}
	return out
}

// isCodemodeTool reports whether name names a codemode-only tool.
func (r *Runtime) isCodemodeTool(name string) bool {
	for _, item := range r.codemodeTools() {
		if item.Name() == name {
			return true
		}
	}
	return false
}

// runSessionOp runs one session operation through the handler env carries.
func runSessionOp(ctx context.Context, env Env, req SessionRequest) (agent.ToolResult, error) {
	if env.Sessions == nil {
		return agent.ToolResult{}, fmt.Errorf("session tools are not available")
	}
	text, err := env.Sessions(ctx, req)
	if err != nil {
		return agent.ToolResult{}, err
	}
	return agent.ToolResult{Output: text}, nil
}

// SessionRename renames a session, or the calling session when sessionID is omitted.
type SessionRename struct{}

type sessionRenameInput struct {
	SessionID string `json:"sessionID"`
	Title     string `json:"title"`
}

func (SessionRename) Name() string { return "opencode_session_rename" }

func (SessionRename) Definition() agent.ToolDef {
	return definition("opencode_session_rename",
		"Rename a session, or omit sessionID to rename the current session. Use a short, specific title that summarizes the work being done. Callable only inside execute.",
		`{"type":"object","properties":{"sessionID":{"type":"string","description":"Omit to rename the current session."},"title":{"type":"string","description":"New session title."}},"required":["title"]}`)
}

func (SessionRename) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in sessionRenameInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Title) == "" {
		return nil, fmt.Errorf("title must not be empty")
	}
	return nil, nil
}

func (SessionRename) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in sessionRenameInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	return runSessionOp(ctx, env, SessionRequest{Op: "rename", SessionID: strings.TrimSpace(in.SessionID), Title: in.Title})
}

// SessionMove moves a session to another directory, or the calling session when sessionID is omitted.
type SessionMove struct{}

type sessionMoveInput struct {
	SessionID string `json:"sessionID"`
	Directory string `json:"directory"`
}

func (SessionMove) Name() string { return "opencode_session_move" }

func (SessionMove) Definition() agent.ToolDef {
	return definition("opencode_session_move",
		"Move a session to another directory, or omit sessionID to move the current session. The current session moves at the next safe boundary; do not run destination-dependent tools in the same execute call. Callable only inside execute.",
		`{"type":"object","properties":{"sessionID":{"type":"string","description":"Omit to move the current session."},"directory":{"type":"string","description":"Destination directory, relative to the current workspace or absolute."}},"required":["directory"]}`)
}

func (SessionMove) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in sessionMoveInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Directory) == "" {
		return nil, fmt.Errorf("directory must not be empty")
	}
	info, err := env.resolve(in.Directory)
	if err != nil {
		return nil, err
	}
	return externalRequest(info), nil
}

func (SessionMove) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in sessionMoveInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	info, err := env.resolve(in.Directory)
	if err != nil {
		return agent.ToolResult{}, err
	}
	return runSessionOp(ctx, env, SessionRequest{Op: "move", SessionID: strings.TrimSpace(in.SessionID), Directory: info.abs})
}

// SessionSearch finds past sessions, or searches inside one session when sessionID is given.
type SessionSearch struct{}

type sessionSearchInput struct {
	Query     string `json:"query"`
	Scope     string `json:"scope"`
	SessionID string `json:"sessionID"`
	Directory string `json:"directory"`
	Subagents bool   `json:"subagents"`
	Limit     int    `json:"limit"`
	Offset    int    `json:"offset"`
}

func (SessionSearch) Name() string { return "opencode_session_search" }

func (SessionSearch) Definition() agent.ToolDef {
	return definition("opencode_session_search",
		"Find past sessions: with a query, full-text search over titles and messages; without one, list sessions latest first. Scope project (default) covers this workspace, all covers every workspace. With sessionID, search only inside that session and get matching messages. Callable only inside execute.",
		`{"type":"object","properties":{"query":{"type":"string","description":"Distinctive keywords. Omit to list sessions."},"scope":{"type":"string","enum":["project","all"],"description":"Which sessions to cover. Defaults to project."},"sessionID":{"type":"string","description":"Search only inside this session, in any project."},"directory":{"type":"string","description":"Only sessions in this directory or below it."},"subagents":{"type":"boolean","description":"When listing, include subagent sessions (default false). Searches include them by default."},"limit":{"type":"integer","description":"Maximum results, defaults to 20, capped at 100"},"offset":{"type":"integer","description":"Results to skip, for paging"}},"required":[]}`)
}

func (SessionSearch) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in sessionSearchInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	return nil, nil
}

func (SessionSearch) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in sessionSearchInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	req := SessionRequest{
		Op:        "search",
		SessionID: strings.TrimSpace(in.SessionID),
		Query:     in.Query,
		Scope:     in.Scope,
		Subagents: in.Subagents,
		Limit:     in.Limit,
		Offset:    in.Offset,
	}
	if strings.TrimSpace(in.Directory) != "" {
		info, err := env.resolve(in.Directory)
		if err != nil {
			return agent.ToolResult{}, err
		}
		req.Directory = info.abs
	}
	return runSessionOp(ctx, env, req)
}

// SessionRead reads messages from one session, around an anchor message when one is given.
type SessionRead struct{}

type sessionReadInput struct {
	SessionID string `json:"sessionID"`
	MessageID uint64 `json:"messageID"`
	Direction string `json:"direction"`
	Limit     int    `json:"limit"`
	Full      bool   `json:"full"`
}

func (SessionRead) Name() string { return "opencode_session_read" }

func (SessionRead) Definition() agent.ToolDef {
	return definition("opencode_session_read",
		"Read messages from one session, including history from before compaction. With messageID, direction around (default), before or after reads one window; without one, around and before read the newest messages and after reads the oldest. Tool calls are one-line summaries unless full is true. Callable only inside execute.",
		`{"type":"object","properties":{"sessionID":{"type":"string","description":"Session to read."},"messageID":{"type":"integer","description":"Anchor message id, from opencode_session_search."},"direction":{"type":"string","enum":["around","before","after"],"description":"Which messages to read relative to the anchor. Defaults to around."},"limit":{"type":"integer","description":"Number of messages. Defaults to 7, capped at 50."},"full":{"type":"boolean","description":"Show each tool call's full input, output and error. Defaults to false."}},"required":["sessionID"]}`)
}

func (SessionRead) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in sessionReadInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.SessionID) == "" {
		return nil, fmt.Errorf("sessionID must not be empty")
	}
	return nil, nil
}

func (SessionRead) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in sessionReadInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	return runSessionOp(ctx, env, SessionRequest{
		Op:        "read",
		SessionID: strings.TrimSpace(in.SessionID),
		MessageID: in.MessageID,
		Direction: in.Direction,
		Limit:     in.Limit,
		Full:      in.Full,
	})
}

// SessionInterrupt interrupts a subagent or another session, stopping its background work too.
type SessionInterrupt struct{}

type sessionInterruptInput struct {
	SessionID string `json:"sessionID"`
}

func (SessionInterrupt) Name() string { return "opencode_session_interrupt" }

func (SessionInterrupt) Definition() agent.ToolDef {
	return definition("opencode_session_interrupt",
		"Interrupt a session, and stop its background commands and subagents too. A session can't interrupt itself or a session above it. Callable only inside execute.",
		`{"type":"object","properties":{"sessionID":{"type":"string","description":"The session to interrupt."}},"required":["sessionID"]}`)
}

func (SessionInterrupt) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in sessionInterruptInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.SessionID) == "" {
		return nil, fmt.Errorf("sessionID must not be empty")
	}
	return nil, nil
}

func (SessionInterrupt) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in sessionInterruptInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	return runSessionOp(ctx, env, SessionRequest{Op: "interrupt", SessionID: strings.TrimSpace(in.SessionID)})
}

// SessionModels lists the models available to use.
type SessionModels struct{}

type sessionModelsInput struct {
	Query    string `json:"query"`
	Provider string `json:"provider"`
	Limit    int    `json:"limit"`
	Offset   int    `json:"offset"`
}

func (SessionModels) Name() string { return "opencode_models" }

func (SessionModels) Definition() agent.ToolDef {
	return definition("opencode_models",
		"Search the models available to use. Use this to turn a model name the user mentions into an exact provider/model reference for a tool that takes a model. Check your own provider first. Callable only inside execute.",
		`{"type":"object","properties":{"query":{"type":"string","description":"Text to search for in model names and IDs."},"provider":{"type":"string","description":"Provider ID or name to filter by. Try your own provider first."},"limit":{"type":"integer","description":"Maximum number of models to return. Defaults to 20."},"offset":{"type":"integer","description":"Number of models to skip, for paging through results."}},"required":[]}`)
}

func (SessionModels) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in sessionModelsInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	return nil, nil
}

func (SessionModels) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in sessionModelsInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	if env.ListModels == nil {
		return agent.ToolResult{}, fmt.Errorf("the models tool is not available")
	}
	text, err := env.ListModels(ctx, ModelsRequest{
		Query:    in.Query,
		Provider: in.Provider,
		Limit:    in.Limit,
		Offset:   in.Offset,
	})
	if err != nil {
		return agent.ToolResult{}, err
	}
	return agent.ToolResult{Output: text}, nil
}
