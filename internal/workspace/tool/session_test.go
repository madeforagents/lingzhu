package tool

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

// Session tools stay out of the direct list and run only inside execute.
func TestSessionToolsOnlyInsideExecute(t *testing.T) {
	env := testEnv(t)
	var asked []string
	runtime := NewRuntime(env.Workspace, env.SessionID, func(_ context.Context, req permission.Request) error {
		asked = append(asked, req.Action)
		return nil
	})
	var requests []SessionRequest
	runtime.SetSessionHandler(func(_ context.Context, req SessionRequest) (string, error) {
		requests = append(requests, req)
		if req.Op == "move" {
			return "moved to " + req.Directory, nil
		}
		return "renamed", nil
	})
	runtime.SetModelsHandler(func(_ context.Context, req ModelsRequest) (string, error) {
		return "models:" + req.Query, nil
	})

	names := toolNames(runtime.Tools())
	for _, name := range []string{"opencode_session_rename", "opencode_session_move", "opencode_session_search", "opencode_session_read", "opencode_session_interrupt", "opencode_models"} {
		if names[name] {
			t.Errorf("%s offered as a direct tool", name)
		}
	}
	if _, err := runtime.Execute(context.Background(), agent.ToolCall{
		Name: "opencode_session_rename", Arguments: `{"title":"Hi"}`,
	}); err == nil || !strings.Contains(err.Error(), "only available inside execute") {
		t.Fatalf("direct session tool error %v", err)
	}

	result, err := runExecuteCode(t, runtime, `tools.opencode_session_rename({title: "Hi"})`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "renamed") {
		t.Errorf("rename output %q", result.Output)
	}
	result, err = runExecuteCode(t, runtime, `tools.opencode_models({query: "gpt"})`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "models:gpt") {
		t.Errorf("models output %q", result.Output)
	}
	if len(requests) != 1 || requests[0].Op != "rename" || requests[0].Title != "Hi" {
		t.Errorf("session requests %+v", requests)
	}

	before := len(asked)
	outside := t.TempDir()
	resolved, err := filepath.EvalSymlinks(outside)
	if err != nil {
		resolved = outside
	}
	result, err = runExecuteCode(t, runtime, `tools.opencode_session_move({directory: "`+strings.ReplaceAll(outside, `\`, `\\`)+`"})`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "moved to "+resolved) {
		t.Errorf("move output %q", result.Output)
	}
	found := false
	for _, action := range asked[before:] {
		if action == "external_directory" {
			found = true
		}
	}
	if !found {
		t.Errorf("move outside workspace asked %v", asked[before:])
	}
	before = len(asked)
	result, err = runExecuteCode(t, runtime, `tools.opencode_session_move({directory: "."})`)
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != before {
		t.Errorf("move inside workspace asked %v", asked[before:])
	}
}

// Without handlers, session tools are not in the execute catalog at all.
func TestSessionToolsAbsentWithoutHandler(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	for _, def := range runtime.Tools() {
		if def.Name == "execute" && strings.Contains(def.Description, "opencode_session_rename") {
			t.Errorf("execute catalog lists session tools without a handler:\n%s", def.Description)
		}
	}
	result, err := runExecuteCode(t, runtime, `tools.opencode_session_rename({title: "Hi"})`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "error:") {
		t.Errorf("handlerless rename output %q", result.Output)
	}
}
