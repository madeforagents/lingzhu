package tool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

type fakeBatchTool struct {
	name string
	run  func(context.Context, json.RawMessage, Env) (agent.ToolResult, error)
}

func (f fakeBatchTool) Name() string { return f.name }

func (f fakeBatchTool) Definition() agent.ToolDef {
	return definition(f.name, "test tool", `{"type":"object"}`)
}

func (fakeBatchTool) Requests(json.RawMessage, Env) ([]permission.Request, error) { return nil, nil }

func (f fakeBatchTool) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	return f.run(ctx, input, env)
}

func batchArguments(t *testing.T, calls ...map[string]any) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{"calls": calls})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func batchItem(toolName string, input any) map[string]any {
	return map[string]any{"tool": toolName, "input": input}
}

func TestBatchRunsCallsInOrder(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	runtime.env.ConversationID = 42
	var calls []string
	runtime.SetBackupHandler(func(convID uint64, callID, path string, existed bool, mode os.FileMode, body string) error {
		calls = append(calls, fmt.Sprintf("%d:%s:%s", convID, callID, filepath.Base(path)))
		return nil
	})
	args := batchArguments(t,
		batchItem("read", map[string]any{"path": "main.go"}),
		batchItem("edit", map[string]any{"path": "main.go", "oldString": `println("hi")`, "newString": `println("bye")`}),
		batchItem("read", map[string]any{"path": "main.go"}),
	)
	result, err := runtime.Execute(context.Background(), agent.ToolCall{ID: "call_batch", Name: "batch", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	out := result.Output
	first := strings.Index(out, "[1/3] read: ok")
	second := strings.Index(out, "[2/3] edit: ok")
	third := strings.Index(out, "[3/3] read: ok")
	if first < 0 || second < first || third < second {
		t.Fatalf("batch output not numbered in order:\n%s", out)
	}
	if !strings.Contains(out, `println("bye")`) {
		t.Errorf("later read did not see the edit:\n%s", out)
	}
	if result.Diff == "" || !strings.Contains(result.Diff, "println") {
		t.Errorf("batch diff %q", result.Diff)
	}
	if len(calls) != 1 || calls[0] != "42:call_batch:main.go" {
		t.Errorf("backups %v, want the batch call ID", calls)
	}
	body, err := os.ReadFile(filepath.Join(env.Workspace, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `println("bye")`) {
		t.Errorf("file after batch %q", body)
	}
}

func TestBatchContinuesAfterFailure(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	args := batchArguments(t,
		batchItem("read", map[string]any{"path": "missing.go"}),
		batchItem("read", map[string]any{"path": "main.go"}),
		batchItem("nosuch", map[string]any{}),
		map[string]any{"tool": ""},
	)
	result, err := runtime.Execute(context.Background(), agent.ToolCall{ID: "call_batch", Name: "batch", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	out := result.Output
	for _, want := range []string{
		"[1/4] read: error:",
		"file not found",
		"[2/4] read: ok",
		"package main",
		"[3/4] nosuch: error: unknown tool",
		"[4/4]: error: tool name must not be empty",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("batch output lacks %q:\n%s", want, out)
		}
	}
}

func TestBatchBlockedTools(t *testing.T) {
	env := testEnv(t)
	asked, delegated := 0, 0
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	runtime.SetQuestionHandler(func(context.Context, []QuestionPrompt) ([][]string, error) {
		asked++
		return nil, nil
	})
	runtime.SetSubagentHandler(func(context.Context, SubagentRequest) (string, error) {
		delegated++
		return "", nil
	})
	args := batchArguments(t,
		batchItem("batch", map[string]any{}),
		batchItem("question", map[string]any{}),
		batchItem("subagent", map[string]any{"task": "look"}),
		batchItem("tool_search", map[string]any{}),
	)
	result, err := runtime.Execute(context.Background(), agent.ToolCall{ID: "call_batch", Name: "batch", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	out := result.Output
	for _, name := range []string{"batch", "question", "subagent", "tool_search"} {
		if !strings.Contains(out, name+" cannot run inside batch") {
			t.Errorf("batch output lacks blocked %s:\n%s", name, out)
		}
	}
	if asked != 0 || delegated != 0 {
		t.Errorf("blocked tools ran: asked %d, delegated %d", asked, delegated)
	}
}

func TestBatchValidation(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	ctx := context.Background()
	if _, err := runtime.Execute(ctx, agent.ToolCall{ID: "c", Name: "batch", Arguments: `{}`}); err == nil || !strings.Contains(err.Error(), "at least one") {
		t.Errorf("empty calls error %v", err)
	}
	if _, err := runtime.Execute(ctx, agent.ToolCall{ID: "c", Name: "batch", Arguments: `{"calls":`}); err == nil || !strings.Contains(err.Error(), "invalid input") {
		t.Errorf("bad json error %v", err)
	}
	many := make([]map[string]any, maxBatchCalls+1)
	for i := range many {
		many[i] = batchItem("read", map[string]any{"path": "main.go"})
	}
	if _, err := runtime.Execute(ctx, agent.ToolCall{ID: "c", Name: "batch", Arguments: batchArguments(t, many...)}); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Errorf("too many calls error %v", err)
	}
}

func TestBatchPlanMode(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	runtime.SetPlanMode(true)
	hasBatch := false
	for _, def := range runtime.Tools() {
		if def.Name == "batch" {
			hasBatch = true
		}
		if def.Name == "edit" || def.Name == "write" || def.Name == "shell" {
			t.Errorf("plan runtime offers %s", def.Name)
		}
	}
	if !hasBatch {
		t.Error("plan runtime does not offer batch")
	}
	args := batchArguments(t,
		batchItem("read", map[string]any{"path": "main.go"}),
		batchItem("edit", map[string]any{"path": "main.go", "oldString": "hi", "newString": "bye"}),
		batchItem("shell", map[string]any{"command": "echo hi"}),
	)
	result, err := runtime.Execute(context.Background(), agent.ToolCall{ID: "call_batch", Name: "batch", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	out := result.Output
	if !strings.Contains(out, "[1/3] read: ok") {
		t.Errorf("plan batch read failed:\n%s", out)
	}
	if !strings.Contains(out, "[2/3] edit: error: the edit tool is not available in plan mode") ||
		!strings.Contains(out, "[3/3] shell: error: the shell tool is not available in plan mode") {
		t.Errorf("plan batch ran writing tools:\n%s", out)
	}
}

func TestBatchPermissions(t *testing.T) {
	env := testEnv(t)
	var actions []string
	runtime := NewRuntime(env.Workspace, env.SessionID, func(_ context.Context, req permission.Request) error {
		actions = append(actions, req.Action)
		if req.Action == "read" && len(req.Resources) == 1 && strings.HasSuffix(req.Resources[0], ".env") {
			return permission.ErrDenied
		}
		return nil
	})
	args := batchArguments(t,
		batchItem("read", map[string]any{"path": "main.go"}),
		batchItem("read", map[string]any{"path": "pkg/.env"}),
		batchItem("grep", map[string]any{"pattern": "func Add"}),
	)
	result, err := runtime.Execute(context.Background(), agent.ToolCall{ID: "call_batch", Name: "batch", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	out := result.Output
	if len(actions) != 3 || actions[0] != "read" || actions[1] != "read" || actions[2] != "grep" {
		t.Errorf("permission checks %v", actions)
	}
	if !strings.Contains(out, "[2/3] read: error: permission denied") {
		t.Errorf("denied call not reported:\n%s", out)
	}
	if !strings.Contains(out, "[3/3] grep: ok") {
		t.Errorf("batch stopped after a denied call:\n%s", out)
	}
}

func TestBatchCancellation(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runtime.tools = append(runtime.tools, fakeBatchTool{name: "halt", run: func(context.Context, json.RawMessage, Env) (agent.ToolResult, error) {
		cancel()
		return agent.ToolResult{Output: "cancelled next"}, nil
	}})
	args := batchArguments(t,
		batchItem("halt", map[string]any{}),
		batchItem("read", map[string]any{"path": "main.go"}),
	)
	result, err := runtime.Execute(ctx, agent.ToolCall{ID: "call_batch", Name: "batch", Arguments: args})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v, want context.Canceled", err)
	}
	if !strings.Contains(result.Output, "[1/2] halt: ok") || !strings.Contains(result.Output, "cancelled next") {
		t.Errorf("partial output %q", result.Output)
	}
	if strings.Contains(result.Output, "[2/2]") {
		t.Errorf("batch ran a call after cancellation:\n%s", result.Output)
	}
}

func TestBatchClipsLongCallOutput(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	runtime.tools = append(runtime.tools, fakeBatchTool{name: "big", run: func(context.Context, json.RawMessage, Env) (agent.ToolResult, error) {
		var b strings.Builder
		for i := range 500 {
			fmt.Fprintf(&b, "line %d\n", i)
		}
		return agent.ToolResult{Output: b.String()}, nil
	}})
	args := batchArguments(t,
		batchItem("big", map[string]any{}),
		batchItem("read", map[string]any{"path": "main.go"}),
	)
	result, err := runtime.Execute(context.Background(), agent.ToolCall{ID: "call_batch", Name: "batch", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Truncated {
		t.Error("clipped batch is not marked truncated")
	}
	out := result.Output
	if !strings.Contains(out, "(output truncated: showing") {
		t.Errorf("missing per-call cut marker:\n%s", out)
	}
	if !strings.Contains(out, "[2/2] read: ok") || !strings.Contains(out, "package main") {
		t.Errorf("later call lost after clipping:\n%s", out)
	}
}

func TestBatchClipsWholeOutput(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	text := strings.Repeat("word word word word word word word word\n", 120)
	runtime.tools = append(runtime.tools, fakeBatchTool{name: "filler", run: func(context.Context, json.RawMessage, Env) (agent.ToolResult, error) {
		return agent.ToolResult{Output: text}, nil
	}})
	kept := ""
	runtime.SetOutputSaver(func(full string) (string, error) {
		kept = full
		return "out_batch", nil
	})
	calls := make([]map[string]any, maxBatchCalls)
	for i := range calls {
		calls[i] = batchItem("filler", map[string]any{})
	}
	result, err := runtime.Execute(context.Background(), agent.ToolCall{ID: "call_batch", Name: "batch", Arguments: batchArguments(t, calls...)})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Truncated || result.OutputID != "out_batch" {
		t.Errorf("result truncated=%v outputID=%q", result.Truncated, result.OutputID)
	}
	if len(kept) <= maxOutputBytes || !strings.Contains(kept, fmt.Sprintf("[%d/%d] filler: ok", maxBatchCalls, maxBatchCalls)) {
		t.Errorf("saved output %d bytes lacks later calls", len(kept))
	}
	if !strings.Contains(result.Output, "full output kept") {
		t.Errorf("preview lacks saved note: %q", result.Output)
	}
}

func TestClipBatchBodyKeepsShellMarker(t *testing.T) {
	full := strings.Repeat("out\n", maxBatchCallLines+50) + "(exit code 2)"
	clipped, cut := clipBatchBody(full)
	if !cut || !strings.Contains(clipped, "(output truncated") || !strings.HasSuffix(clipped, "(exit code 2)") {
		t.Errorf("clipped %q, cut %v", clipped, cut)
	}
	short := "ok\n(exit code 2)"
	if got, cut := clipBatchBody(short); cut || got != short {
		t.Errorf("short output changed: %q, cut %v", got, cut)
	}
}
