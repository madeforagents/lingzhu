// Package tool implements the file and shell tools a conversation can use inside its workspace.
package tool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/workspace/job"
	"lingzhu/internal/workspace/mcp"
)

// Env is where a tool runs.
type Env struct {
	Workspace string
	SessionID string
	// CallID is the model's ID for the call being run, so a background job can point back at it.
	CallID string
	// ConversationID names the chat a background command reports to.
	ConversationID uint64
	// Jobs runs a command in the background and reports when it ends.
	Jobs *job.Manager
	// Ask asks the user the question tool's prompts and returns one answer list per prompt.
	Ask func(context.Context, []QuestionPrompt) ([][]string, error)
	// RequestSecret asks the user for a named environment secret and waits until it is saved or declined.
	RequestSecret func(context.Context, SecretRequest) (SecretResult, error)
	// SecretEnv returns configured environment secrets injected into shell commands.
	SecretEnv func() map[string]string
	// SecretRedact scrubs configured secret values from text.
	SecretRedact func(string) string
	// Nested returns the instruction text and files for the directory holding a read path, the first time this run reads under that directory.
	Nested func(path string) (string, []string)
	// Backup remembers a file's content and mode before this call changes it, so the change can be undone.
	Backup func(path string, existed bool, mode os.FileMode, body string) error
	// Search finds web pages for the websearch tool.
	Search SearchProvider
	// Skill loads one skill's instructions by id.
	Skill func(id string) (string, bool)
	// Subagent runs a task in a fresh read-only conversation and returns its report.
	Subagent func(ctx context.Context, req SubagentRequest) (string, error)
	// CancelSubagent cancels one background subagent of this conversation by id.
	CancelSubagent func(id string) CancelOutcome
	// Sessions runs codemode session operations (rename, move, search, read, interrupt).
	Sessions SessionHandler
	// ListModels lists configured models for the codemode models tool.
	ListModels ModelsHandler
}

// backupFile records a file's pre-change state when the app keeps backups; a failure stops the change, since it could not be undone.
func (env Env) backupFile(path string, existed bool, mode os.FileMode, body string) error {
	if env.Backup == nil {
		return nil
	}
	return env.Backup(path, existed, mode, body)
}

// Tool is one function a model may call.
type Tool interface {
	Name() string
	Definition() agent.ToolDef
	// Requests are the permissions this input needs, checked in order.
	Requests(input json.RawMessage, env Env) ([]permission.Request, error)
	Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error)
}

// Runtime offers a workspace's tools and checks their permissions.
type Runtime struct {
	env            Env
	tools          []Tool
	saveOutput     func(string) (string, error)
	authorize      func(context.Context, permission.Request) error
	plan           bool
	nested         func(path string) (string, []string)
	backup         func(conversationID uint64, toolCallID, path string, existed bool, mode os.FileMode, body string) error
	search         SearchProvider
	skill          func(id string) (string, bool)
	subagent       func(ctx context.Context, req SubagentRequest) (string, error)
	cancelSubagent func(id string) CancelOutcome
	mcp            *mcp.Manager
	mu             sync.Mutex
	nestedSeen     map[string]bool
	activeMu       sync.Mutex
	active         map[string]bool
	hidden         map[string]bool
	secretEnv      func() map[string]string
	secretRedact   func(string) string
	requestSecret  func(context.Context, SecretRequest) (SecretResult, error)
	sessions       SessionHandler
	listModels     ModelsHandler
}

// NewRuntime makes the tools for a workspace. authorize is called for every request; nil allows everything, as tests do.
func NewRuntime(workspace, sessionID string, authorize func(context.Context, permission.Request) error) *Runtime {
	if abs, err := filepath.Abs(workspace); err == nil {
		workspace = abs
	}
	if resolved, err := filepath.EvalSymlinks(workspace); err == nil {
		workspace = resolved
	}
	if authorize == nil {
		authorize = func(context.Context, permission.Request) error { return nil }
	}
	return &Runtime{
		env: Env{Workspace: workspace, SessionID: sessionID},
		tools: []Tool{
			Read{}, Glob{}, Grep{}, Edit{}, Write{}, Shell{}, Patch{},
			WebFetch{}, Ask{}, RequestSecret{}, WebSearch{}, Skill{}, Subagent{}, Cancel{},
		},
		authorize:  authorize,
		nestedSeen: map[string]bool{},
		active:     map[string]bool{},
		hidden:     map[string]bool{},
	}
}

// SetQuestionHandler lets the question tool ask the user.
func (r *Runtime) SetQuestionHandler(fn func(context.Context, []QuestionPrompt) ([][]string, error)) {
	r.env.Ask = fn
}

// SetRequestSecretHandler lets request_secret ask the user for a secret.
func (r *Runtime) SetRequestSecretHandler(fn func(context.Context, SecretRequest) (SecretResult, error)) {
	r.requestSecret = fn
}

// SetSecretProvider lets shell commands receive environment secrets and tool output scrub their values.
func (r *Runtime) SetSecretProvider(env func() map[string]string, redact func(string) string) {
	r.secretEnv = env
	r.secretRedact = redact
}

// SetJobs lets the shell tool run commands in the background for conversationID.
func (r *Runtime) SetJobs(jobs *job.Manager, conversationID uint64) {
	r.env.Jobs = jobs
	r.env.ConversationID = conversationID
}

// SetPlanMode restricts the offered tools to ones that only read, as a plan conversation does.
func (r *Runtime) SetPlanMode(plan bool) {
	r.plan = plan
}

// SetHiddenTools hides built-in tools from this runtime, as a model policy does.
func (r *Runtime) SetHiddenTools(names ...string) {
	r.hidden = make(map[string]bool, len(names))
	for _, name := range names {
		if name = strings.TrimSpace(name); name != "" {
			r.hidden[name] = true
		}
	}
}

// SetSubagentHandler lets the subagent tool delegate to a fresh conversation. A runtime without one neither offers nor runs subagents, so nesting stops at one level.
func (r *Runtime) SetSubagentHandler(fn func(ctx context.Context, req SubagentRequest) (string, error)) {
	r.subagent = fn
}

// SetCancelSubagentHandler lets the cancel tool stop a background subagent of this conversation.
func (r *Runtime) SetCancelSubagentHandler(fn func(id string) CancelOutcome) {
	r.cancelSubagent = fn
}

// SetMCP lets the runtime offer tools from MCP servers; plan runs never offer them.
func (r *Runtime) SetMCP(manager *mcp.Manager) {
	r.mcp = manager
}

// SetSkillLoader lets the skill tool load a workspace skill by id.
func (r *Runtime) SetSkillLoader(fn func(id string) (string, bool)) {
	r.skill = fn
}

// SetSearchProvider decides how the websearch tool searches.
func (r *Runtime) SetSearchProvider(provider SearchProvider) {
	r.search = provider
}

// SetBackupHandler lets changing tools remember a file's prior content and mode under the call that is about to change it.
func (r *Runtime) SetBackupHandler(fn func(conversationID uint64, toolCallID, path string, existed bool, mode os.FileMode, body string) error) {
	r.backup = fn
}

// SetNestedInstructions lets the read tool prepend a directory's own instruction files the first time a run reads under it.
func (r *Runtime) SetNestedInstructions(fn func(path string) string) {
	r.nested = func(path string) (string, []string) { return fn(path), nil }
}

// SetNestedInstructionsWithFiles lets the read tool report which instruction files it loaded.
func (r *Runtime) SetNestedInstructionsWithFiles(fn func(path string) (string, []string)) {
	r.nested = fn
}

// markNested reports whether path's directory is new to this run.
func (r *Runtime) markNested(path string) bool {
	dir := filepath.Dir(path)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.nestedSeen[dir] {
		return false
	}
	r.nestedSeen[dir] = true
	return true
}

// planDenied are the tools a plan run never offers or runs.
var planDenied = map[string]bool{"edit": true, "write": true, "shell": true, "patch": true}

// offers reports whether a built-in tool is offered in this runtime.
func (r *Runtime) offers(item Tool) bool {
	name := item.Name()
	if r.plan && planDenied[name] {
		return false
	}
	if r.hidden[name] {
		return false
	}
	switch name {
	case "subagent":
		return r.subagent != nil
	case "question":
		return r.env.Ask != nil
	case "request_secret":
		return r.requestSecret != nil
	case "cancel":
		return r.env.Jobs != nil || r.cancelSubagent != nil
	case "websearch":
		return r.search != nil
	case "skill":
		return r.skill != nil
	}
	return true
}

// Tools returns the definitions sent to the model.
func (r *Runtime) Tools() []agent.ToolDef {
	out := make([]agent.ToolDef, 0, len(r.tools))
	for _, item := range r.tools {
		if !r.offers(item) {
			continue
		}
		out = append(out, item.Definition())
	}
	if !r.hidden["execute"] {
		out = append(out, executeDefinition(r.executeCatalog(), r.hasMCPTools()))
	}
	return out
}

// Execute checks the call's permissions and runs it.
func (r *Runtime) Execute(ctx context.Context, call agent.ToolCall) (agent.ToolResult, error) {
	switch call.Name {
	case "execute":
		return r.executeExpr(ctx, call)
	case "tool_search":
		return agent.ToolResult{}, fmt.Errorf("the tool_search tool is not available; use search inside execute to find and load MCP tools")
	}
	if r.isCodemodeTool(call.Name) {
		return agent.ToolResult{}, fmt.Errorf("the %s tool is only available inside execute", call.Name)
	}
	return r.runCall(ctx, call, r.envFor(call.ID))
}

// runCall resolves one tool call, checks its permissions and runs it in env.
func (r *Runtime) runCall(ctx context.Context, call agent.ToolCall, env Env) (agent.ToolResult, error) {
	item, err := r.tool(call.Name)
	if err != nil {
		return agent.ToolResult{}, err
	}
	input := json.RawMessage(strings.TrimSpace(call.Arguments))
	if len(input) == 0 {
		input = json.RawMessage("{}")
	}
	requests, err := item.Requests(input, env)
	if err != nil {
		return agent.ToolResult{}, err
	}
	for _, req := range requests {
		if len(req.Resources) == 0 {
			continue
		}
		if err := r.authorize(ctx, req); err != nil {
			return agent.ToolResult{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return agent.ToolResult{}, err
	}
	unlock := func() {}
	if call.Name == "edit" || call.Name == "write" {
		if key := fileMutationKey(env, input); key != "" {
			unlock = lockPath(key)
		}
	}
	defer unlock()
	if err := ctx.Err(); err != nil {
		return agent.ToolResult{}, err
	}
	if env.SecretRedact != nil {
		redact := env.SecretRedact
		ctx = agent.TransformToolProgress(ctx, func(progress agent.ToolProgress) agent.ToolProgress {
			progress.Output = redact(progress.Output)
			progress.Diff = redact(progress.Diff)
			return progress
		})
	}
	result, err := item.Run(ctx, input, env)
	if env.SecretRedact != nil {
		result.Output = env.SecretRedact(result.Output)
		result.Diff = env.SecretRedact(result.Diff)
		if err != nil {
			if message := env.SecretRedact(err.Error()); message != err.Error() {
				err = &redactedError{message: message, err: err}
			}
		}
	}
	if err != nil {
		return result, err
	}
	return r.clip(result), nil
}

// redactedError replaces an error's text with a scrubbed message while preserving errors.Is.
type redactedError struct {
	message string
	err     error
}

func (e *redactedError) Error() string { return e.message }

func (e *redactedError) Unwrap() error { return e.err }

// tool resolves the tool a call names and enforces plan mode's restrictions.
func (r *Runtime) tool(name string) (Tool, error) {
	item := r.find(name)
	if item == nil {
		mt, ok := r.mcpTool(name)
		if !ok {
			return nil, fmt.Errorf("unknown tool %q", name)
		}
		if r.plan {
			return nil, fmt.Errorf("the %s tool is not available in plan mode", name)
		}
		if !r.isActiveTool(name) {
			return nil, fmt.Errorf("MCP tool %q is not loaded; use search inside execute to find and load it", name)
		}
		return mt, nil
	}
	if r.plan && planDenied[name] {
		return nil, fmt.Errorf("the %s tool is not available in plan mode", name)
	}
	if r.hidden[name] {
		return nil, fmt.Errorf("the %s tool is not available", name)
	}
	return item, nil
}

// envFor returns the runtime's environment bound to one tool call's ID and handlers.
func (r *Runtime) envFor(callID string) Env {
	env := r.env
	env.CallID = callID
	env.Search = r.search
	env.Skill = r.skill
	env.Subagent = r.subagent
	env.CancelSubagent = r.cancelSubagent
	env.Sessions = r.sessions
	env.ListModels = r.listModels
	env.SecretEnv = r.secretEnv
	env.SecretRedact = r.secretRedact
	env.RequestSecret = r.requestSecret
	if r.backup != nil {
		backup := r.backup
		conversationID := r.env.ConversationID
		env.Backup = func(path string, existed bool, mode os.FileMode, body string) error {
			return backup(conversationID, callID, path, existed, mode, body)
		}
	}
	if r.nested != nil {
		nested := r.nested
		env.Nested = func(path string) (string, []string) {
			if !r.markNested(path) {
				return "", nil
			}
			return nested(path)
		}
	}
	return env
}

// fileMutationKey returns the canonical path a file-changing call mutates.
func fileMutationKey(env Env, input json.RawMessage) string {
	var target struct {
		Path string `json:"path"`
	}
	if json.Unmarshal(input, &target) != nil || strings.TrimSpace(target.Path) == "" {
		return ""
	}
	if info, err := env.resolve(target.Path); err == nil {
		return info.abs
	}
	return target.Path
}

func (r *Runtime) find(name string) Tool {
	for _, item := range r.tools {
		if item.Name() == name {
			return item
		}
	}
	for _, item := range r.codemodeTools() {
		if item.Name() == name {
			return item
		}
	}
	return nil
}

// definition builds a tool definition from a JSON schema object.
func definition(name, description, schema string) agent.ToolDef {
	return agent.ToolDef{
		Name:        name,
		Description: description,
		Parameters:  json.RawMessage(schema),
	}
}

// path is a resolved tool path and how the model sees it.
type toolPath struct {
	abs     string
	display string
	outside bool
}

// resolve turns a tool's path into an absolute path and checks whether it leaves the workspace.
func (env Env) resolve(value string) (toolPath, error) {
	if env.Workspace == "" {
		return toolPath{}, errors.New("no workspace is open")
	}
	value = strings.TrimSpace(value)
	if value == "" {
		value = "."
	}
	abs := value
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(env.Workspace, abs)
	}
	abs, err := filepath.Abs(abs)
	if err != nil {
		return toolPath{}, err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	} else if dir, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
		abs = filepath.Join(dir, filepath.Base(abs))
	}
	outside := !within(env.Workspace, abs)
	display := filepath.ToSlash(abs)
	if !outside {
		if rel, err := filepath.Rel(env.Workspace, abs); err == nil {
			display = filepath.ToSlash(rel)
			if display == "." {
				display = "."
			}
		}
	}
	return toolPath{abs: abs, display: display, outside: outside}, nil
}

// within reports whether child is inside parent.
func within(parent, child string) bool {
	parent = filepath.Clean(parent)
	child = filepath.Clean(child)
	equal := parent == child
	prefix := child
	if len(child) >= len(parent) {
		prefix = child[:len(parent)]
	}
	inside := len(child) > len(parent) && prefix == parent &&
		(child[len(parent)] == os.PathSeparator || child[len(parent)] == '/')
	if runtime.GOOS == "windows" {
		equal = strings.EqualFold(parent, child)
		inside = len(child) > len(parent) && strings.EqualFold(prefix, parent) &&
			(child[len(parent)] == os.PathSeparator || child[len(parent)] == '/')
	}
	return equal || inside
}

// externalRequest asks for a path outside the workspace, which a write needs.
func externalRequest(info toolPath) []permission.Request {
	if !info.outside {
		return nil
	}
	resource := permission.CleanResource(info.abs)
	return []permission.Request{{
		Action:    "external_directory",
		Resources: []string{resource},
		Save:      []string{resource},
	}}
}

// fileRequests resolves path and asks for external access plus action permission on the file.
func fileRequests(action, path string, env Env) ([]permission.Request, error) {
	info, err := env.resolve(path)
	if err != nil {
		return nil, err
	}
	requests := externalRequest(info)
	return append(requests, permission.Request{
		Action:    action,
		Resources: []string{permission.CleanResource(info.display)},
		Save:      []string{permission.CleanResource(info.abs)},
	}), nil
}

// patternRequests resolves path and asks for external access plus action permission on pattern.
func patternRequests(action, pattern, path string, env Env) ([]permission.Request, error) {
	info, err := env.resolve(path)
	if err != nil {
		return nil, err
	}
	requests := externalRequest(info)
	return append(requests, permission.Request{
		Action:    action,
		Resources: []string{pattern},
		Save:      []string{pattern},
	}), nil
}

// decode reads a tool's input.
func decode(input json.RawMessage, value any) error {
	if len(input) == 0 {
		input = json.RawMessage("{}")
	}
	if err := json.Unmarshal(input, value); err != nil {
		return fmt.Errorf("invalid input: %w", err)
	}
	return nil
}

// cappedBuffer keeps at most limit bytes and notes what it dropped. It is safe for stdout and stderr writing at once.
type cappedBuffer struct {
	mu        sync.Mutex
	buf       strings.Builder
	limit     int
	truncated bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.buf.Len() >= b.limit {
		b.truncated = true
		return len(p), nil
	}
	room := b.limit - b.buf.Len()
	if len(p) > room {
		b.buf.Write(p[:room])
		b.truncated = true
		return len(p), nil
	}
	return b.buf.Write(p)
}

func (b *cappedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := b.buf.String()
	if b.truncated {
		out += "\n(output truncated)"
	}
	return out
}
