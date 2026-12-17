package tool

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"
)

// Tools hidden by a model policy are neither offered nor runnable, including through direct calls.
func TestHiddenToolsAreNotOfferedOrRun(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	runtime.SetHiddenTools("edit", "write")
	names := toolNames(runtime.Tools())
	if names["edit"] || names["write"] {
		t.Errorf("hidden tools offered: %v", names)
	}
	if !names["patch"] {
		t.Error("patch hidden with edit and write")
	}
	_, err := runtime.Execute(context.Background(), agent.ToolCall{
		ID: "call_edit", Name: "edit", Arguments: `{"path":"main.go","oldString":"hi","newString":"bye"}`,
	})
	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Errorf("hidden edit error %v", err)
	}
	scripted, err := runtime.Execute(context.Background(), agent.ToolCall{
		ID: "call_exec", Name: "execute",
		Arguments: executeArguments(t, `call("edit", {path: "main.go", oldString: "hi", newString: "bye"})`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(scripted.Output, "not available") {
		t.Errorf("execute ran a hidden tool: %q", scripted.Output)
	}
}

// Dependencies decide whether websearch, skill and git are offered.
func TestToolsHideUnavailable(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	names := toolNames(runtime.Tools())
	for _, hidden := range []string{"websearch", "skill", "git"} {
		if names[hidden] {
			t.Errorf("%s offered without its dependency", hidden)
		}
	}
	runtime.SetSearchProvider(BingSearch{})
	runtime.SetSkillLoader(func(string) (string, bool) { return "", false })
	if err := os.MkdirAll(filepath.Join(env.Workspace, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	names = toolNames(runtime.Tools())
	for _, want := range []string{"websearch", "skill", "git"} {
		if !names[want] {
			t.Errorf("%s not offered once configured", want)
		}
	}
}

// A workspace inside a repository finds the .git directory above it.
func TestHasGit(t *testing.T) {
	root := t.TempDir()
	if hasGit(root) {
		t.Fatal("plain folder reported as a git repository")
	}
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(root, "nested", "project")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	if !hasGit(root) || !hasGit(child) {
		t.Error("git repository not found from its folder or child")
	}
}
