package tool

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

type executeFakeTool struct {
	name string
	run  func(context.Context, json.RawMessage, Env) (agent.ToolResult, error)
}

func (f executeFakeTool) Name() string { return f.name }

func (f executeFakeTool) Definition() agent.ToolDef {
	return definition(f.name, "test tool", `{"type":"object","properties":{}}`)
}

func (executeFakeTool) Requests(json.RawMessage, Env) ([]permission.Request, error) { return nil, nil }

func (f executeFakeTool) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	return f.run(ctx, input, env)
}

func executeArguments(t *testing.T, code string) string {
	t.Helper()
	data, err := json.Marshal(map[string]string{"code": code})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func runExecuteCode(t *testing.T, runtime *Runtime, code string) (agent.ToolResult, error) {
	t.Helper()
	return runtime.Execute(context.Background(), agent.ToolCall{ID: "call_exec", Name: "execute", Arguments: executeArguments(t, code)})
}

func TestExecuteChainsTools(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	result, err := runExecuteCode(t, runtime, `let files = ["main.go", "pkg/util.go"]; map(files, {tools.read({path: #})})`)
	if err != nil {
		t.Fatal(err)
	}
	out := result.Output
	for _, want := range []string{
		"package main",
		"func Add",
		"Tool calls:",
		`[1] read {"path":"main.go"}: ok`,
		`[2] read {"path":"pkg/util.go"}: ok`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("execute output lacks %q:\n%s", want, out)
		}
	}
	if result.Diff != "" {
		t.Errorf("read-only execute diff %q", result.Diff)
	}
	plain, err := runExecuteCode(t, runtime, `if 1 < 2 { "yes" } else { "no" }`)
	if err != nil {
		t.Fatal(err)
	}
	if plain.Output != "yes" {
		t.Errorf("expression result %q, want yes", plain.Output)
	}
}

func TestExecuteEditsAndBackups(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	runtime.env.ConversationID = 42
	var backups []string
	runtime.SetBackupHandler(func(convID uint64, callID, path string, existed bool, mode os.FileMode, body string) error {
		backups = append(backups, callID+":"+filepath.Base(path))
		return nil
	})
	code := `let edited = tools.edit({path: "main.go", oldString: "println(\"hi\")", newString: "println(\"bye\")"}); tools.read({path: "main.go"})`
	result, err := runExecuteCode(t, runtime, code)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, `println(\"bye\")`) && !strings.Contains(result.Output, `println("bye")`) {
		t.Errorf("execute output lacks edited content:\n%s", result.Output)
	}
	if result.Diff == "" || !strings.Contains(result.Diff, "println") {
		t.Errorf("execute diff %q", result.Diff)
	}
	if len(backups) != 1 || backups[0] != "call_exec:main.go" {
		t.Errorf("backups %v, want the execute call ID", backups)
	}
	body, err := os.ReadFile(filepath.Join(env.Workspace, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `println("bye")`) {
		t.Errorf("file after execute %q", body)
	}
}

func TestExecuteCallAndParallel(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	code := `let a = call("read", {path: "missing.go"});
let results = parallel([
  {tool: "read", input: {path: "main.go"}},
  {tool: "read", input: {path: "missing.go"}},
  {tool: "read", input: {path: "pkg/util.go"}}
]);
{ok: a.ok, passed: count(results, #.ok), failed: count(results, {!#.ok})}`
	result, err := runExecuteCode(t, runtime, code)
	if err != nil {
		t.Fatal(err)
	}
	out := result.Output
	for _, want := range []string{`"ok":false`, `"passed":2`, `"failed":1`, "Tool calls:"} {
		if !strings.Contains(out, want) {
			t.Errorf("execute output lacks %q:\n%s", want, out)
		}
	}
	if strings.Count(out, "file not found: missing.go") != 2 {
		t.Errorf("expected two missing.go failures:\n%s", out)
	}
}

func TestExecuteParallelRunsConcurrently(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	var started atomic.Int32
	ready := make(chan struct{})
	runtime.tools = append(runtime.tools, executeFakeTool{name: "pair", run: func(ctx context.Context, _ json.RawMessage, _ Env) (agent.ToolResult, error) {
		if started.Add(1) == 2 {
			close(ready)
		}
		select {
		case <-ready:
			return agent.ToolResult{Output: "paired"}, nil
		case <-ctx.Done():
			return agent.ToolResult{}, ctx.Err()
		}
	}})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	result, err := runtime.Execute(ctx, agent.ToolCall{
		ID:        "call_exec",
		Name:      "execute",
		Arguments: executeArguments(t, `parallel([{tool: "pair", input: {}}, {tool: "pair", input: {}}])`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, `"output":"paired"`) || !strings.Contains(result.Output, `"ok":true`) {
		t.Errorf("parallel output %q", result.Output)
	}
}

func TestExecuteCompileAndInputErrors(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	result, err := runExecuteCode(t, runtime, `return read({path: "main.go"})`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(result.Output, "error:") || !strings.Contains(result.Output, "compile error") {
		t.Errorf("compile error output %q", result.Output)
	}
	ctx := context.Background()
	if _, err := runtime.Execute(ctx, agent.ToolCall{ID: "c", Name: "execute", Arguments: `{}`}); err == nil || !strings.Contains(err.Error(), "code must not be empty") {
		t.Errorf("empty code error %v", err)
	}
	if _, err := runtime.Execute(ctx, agent.ToolCall{ID: "c", Name: "execute", Arguments: `{"code":`}); err == nil || !strings.Contains(err.Error(), "invalid input") {
		t.Errorf("bad json error %v", err)
	}
	long := strings.Repeat("1+", maxExecuteCodeBytes)
	if _, err := runtime.Execute(ctx, agent.ToolCall{ID: "c", Name: "execute", Arguments: executeArguments(t, long)}); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Errorf("long code error %v", err)
	}
}

func TestExecuteToolFailureStopsScript(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	result, err := runExecuteCode(t, runtime, `let a = tools.read({path: "main.go"}); let b = tools.read({path: "missing.go"}); b`)
	if err != nil {
		t.Fatal(err)
	}
	out := result.Output
	for _, want := range []string{
		"error:",
		"file not found: missing.go",
		"Tool calls:",
		`[1] read {"path":"main.go"}: ok`,
		`[2] read {"path":"missing.go"}: error: file not found: missing.go`,
		"completed before the error",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("execute failure output lacks %q:\n%s", want, out)
		}
	}
	after, err := runExecuteCode(t, runtime, `let a = tools.read({path: "main.go"}); fromJSON("not json")`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(after.Output, "error:") || !strings.Contains(after.Output, "1 tool call(s) completed before the error") {
		t.Errorf("runtime failure after a call output %q", after.Output)
	}
}

func TestExecuteBlockedToolsAndPlanMode(t *testing.T) {
	env := testEnv(t)
	asked := 0
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	runtime.SetQuestionHandler(func(context.Context, []QuestionPrompt) ([][]string, error) {
		asked++
		return nil, nil
	})
	code := `let q = call("question", {}); let t = call("tool_search", {}); let e = call("execute", {}); {q: q.error, t: t.error, e: e.error}`
	result, err := runExecuteCode(t, runtime, code)
	if err != nil {
		t.Fatal(err)
	}
	if asked != 0 {
		t.Errorf("blocked question tool ran %d times", asked)
	}
	if strings.Count(result.Output, "cannot run inside execute") != 3 {
		t.Errorf("blocked output:\n%s", result.Output)
	}
	runtime.SetPlanMode(true)
	result, err = runExecuteCode(t, runtime, `let e = call("edit", {path: "main.go"}); {ok: e.ok, error: e.error}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, `"ok":false`) || !strings.Contains(result.Output, "not available in plan mode") {
		t.Errorf("plan execute output %q", result.Output)
	}
	for _, def := range runtime.Tools() {
		if def.Name == "execute" {
			if strings.Contains(def.Description, "tools.edit(") || strings.Contains(def.Description, "tools.shell(") {
				t.Errorf("plan catalog lists writing tools:\n%s", def.Description)
			}
		}
	}
	runtime.SetPlanMode(false)
	runtime.SetHiddenTools("execute")
	for _, def := range runtime.Tools() {
		if def.Name == "execute" {
			t.Error("hidden execute still offered")
		}
	}
	if _, err := runExecuteCode(t, runtime, `1`); err == nil || !strings.Contains(err.Error(), "not available") {
		t.Errorf("hidden execute call error %v", err)
	}
}

func TestExecutePermissions(t *testing.T) {
	env := testEnv(t)
	var actions []string
	runtime := NewRuntime(env.Workspace, env.SessionID, func(_ context.Context, req permission.Request) error {
		actions = append(actions, req.Action)
		if req.Action == "read" && len(req.Resources) == 1 && strings.HasSuffix(req.Resources[0], ".env") {
			return permission.ErrDenied
		}
		return nil
	})
	code := `let denied = call("read", {path: "pkg/.env"}); let ok = tools.read({path: "main.go"}); {denied: denied.ok, error: denied.error, read: ok contains "package"}`
	result, err := runExecuteCode(t, runtime, code)
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 2 || actions[0] != "read" || actions[1] != "read" {
		t.Errorf("permission checks %v", actions)
	}
	for _, want := range []string{`"denied":false`, `"error":"permission denied"`, `"read":true`} {
		if !strings.Contains(result.Output, want) {
			t.Errorf("permission output lacks %q:\n%s", want, result.Output)
		}
	}
	aborted, err := runExecuteCode(t, runtime, `tools.read({path: "pkg/.env"})`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(aborted.Output, "permission denied") || !strings.Contains(aborted.Output, `[1] read {"path":"pkg/.env"}: error: permission denied`) {
		t.Errorf("denied tools.read output %q", aborted.Output)
	}
}

func TestExecuteToolCallLimit(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	var calls atomic.Int32
	runtime.tools = append(runtime.tools, executeFakeTool{name: "ping", run: func(context.Context, json.RawMessage, Env) (agent.ToolResult, error) {
		calls.Add(1)
		return agent.ToolResult{Output: "pong"}, nil
	}})
	result, err := runExecuteCode(t, runtime, `map(1..51, {tools.ping({})})`)
	if err != nil {
		t.Fatal(err)
	}
	if got := calls.Load(); got != maxExecuteToolCalls {
		t.Errorf("ping ran %d times, want %d", got, maxExecuteToolCalls)
	}
	if !strings.Contains(result.Output, "tool call limit") {
		t.Errorf("limit output %q", result.Output)
	}
}

func TestExecuteTimeout(t *testing.T) {
	old := executeTimeout
	executeTimeout = 40 * time.Millisecond
	defer func() { executeTimeout = old }()
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	runtime.tools = append(runtime.tools, executeFakeTool{name: "slow", run: func(ctx context.Context, _ json.RawMessage, _ Env) (agent.ToolResult, error) {
		<-ctx.Done()
		return agent.ToolResult{}, ctx.Err()
	}})
	result, err := runExecuteCode(t, runtime, `tools.slow({})`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "timed out") || !strings.Contains(result.Output, "40ms") {
		t.Errorf("timeout output %q", result.Output)
	}
}

func TestExecuteCancellation(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runtime.tools = append(runtime.tools, executeFakeTool{name: "halt", run: func(context.Context, json.RawMessage, Env) (agent.ToolResult, error) {
		cancel()
		return agent.ToolResult{Output: "halted"}, nil
	}})
	result, err := runtime.Execute(ctx, agent.ToolCall{
		ID:        "call_exec",
		Name:      "execute",
		Arguments: executeArguments(t, `let a = tools.halt({}); let b = tools.read({path: "main.go"}); b`),
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v, want context.Canceled", err)
	}
	if !strings.Contains(result.Output, "context canceled") || !strings.Contains(result.Output, "[1] halt") {
		t.Errorf("canceled output %q", result.Output)
	}
}

func TestExecuteCatalog(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	runtime.tools = append(runtime.tools, executeFakeTool{name: "my-tool", run: func(context.Context, json.RawMessage, Env) (agent.ToolResult, error) {
		return agent.ToolResult{Output: "dashed"}, nil
	}})
	var desc string
	for _, def := range runtime.Tools() {
		if def.Name == "execute" {
			desc = def.Description
		}
	}
	for _, want := range []string{
		"not JavaScript",
		"tools.read({path: string, offset?: int, limit?: int}) -> string",
		"tools.edit({path: string",
		`call("my-tool", {}) -> string`,
		"// Read the contents",
	} {
		if !strings.Contains(desc, want) {
			t.Errorf("execute description lacks %q:\n%s", want, desc)
		}
	}
	result, err := runExecuteCode(t, runtime, `call("my-tool", {})`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, `"ok":true`) || !strings.Contains(result.Output, `"output":"dashed"`) {
		t.Errorf("non-identifier tool output %q", result.Output)
	}
	runtime.SetHiddenTools("edit")
	for _, def := range runtime.Tools() {
		if def.Name == "execute" && strings.Contains(def.Description, "tools.edit(") {
			t.Errorf("hidden edit listed in execute catalog:\n%s", def.Description)
		}
	}
}
