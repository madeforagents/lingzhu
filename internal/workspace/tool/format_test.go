package tool

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"
)

// Writing a Go file formats it the way gofmt does.
func TestWriteFormatsGo(t *testing.T) {
	env := testEnv(t)
	runTool(t, Write{}, env, writeInput{Path: "bad.go", Content: "package bad\n\nfunc F() int {\nreturn 1\n}\n"})
	data, err := os.ReadFile(filepath.Join(env.Workspace, "bad.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\treturn 1\n") {
		t.Errorf("unformatted go written: %q", data)
	}
}

// Editing a Go file formats the result, while unparseable content still lands as written.
func TestEditFormatsGo(t *testing.T) {
	env := testEnv(t)
	path := filepath.Join(env.Workspace, "pkg", "util.go")
	if err := os.WriteFile(path, []byte("package pkg\n\nfunc Add(a, b int) int {\nreturn a+b\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTool(t, Edit{}, env, editInput{Path: "pkg/util.go", OldString: "return a+b", NewString: "return a + b"})
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\treturn a + b\n") {
		t.Errorf("edit result not formatted: %q", data)
	}
	runTool(t, Write{}, env, writeInput{Path: "broken.go", Content: "package broken\n\nfunc {\n"})
	data, err = os.ReadFile(filepath.Join(env.Workspace, "broken.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "package broken\n\nfunc {\n" {
		t.Errorf("broken go rewritten: %q", data)
	}
}

// Plan mode offers only read-only tools and refuses a writing one outright.
func TestPlanModeFiltersTools(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	runtime.SetPlanMode(true)
	runtime.SetQuestionHandler(func(context.Context, []QuestionPrompt) ([][]string, error) { return nil, nil })
	names := map[string]bool{}
	for _, def := range runtime.Tools() {
		names[def.Name] = true
	}
	for _, denied := range []string{"edit", "write", "shell", "patch"} {
		if names[denied] {
			t.Errorf("plan mode offers %s", denied)
		}
	}
	for _, allowed := range []string{"read", "grep", "glob", "webfetch", "question"} {
		if !names[allowed] {
			t.Errorf("plan mode hides %s", allowed)
		}
	}
	_, err := runtime.Execute(context.Background(), agent.ToolCall{
		Name: "edit", Arguments: `{"path":"main.go","oldString":"hi","newString":"bye"}`,
	})
	if err == nil || !strings.Contains(err.Error(), "plan mode") {
		t.Errorf("plan edit err %v", err)
	}
}

// The read tool prepends a subtree's instructions the first time a run reads under it.
func TestReadPrependsNestedOnce(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	runtime.SetNestedInstructions(func(path string) string {
		return "NESTED for " + filepath.Base(path)
	})
	first, err := runtime.Execute(context.Background(), agent.ToolCall{Name: "read", Arguments: `{"path":"pkg/util.go"}`})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(first.Output, "NESTED for util.go") {
		t.Errorf("first read %q", first.Output[:min(60, len(first.Output))])
	}
	second, err := runtime.Execute(context.Background(), agent.ToolCall{Name: "read", Arguments: `{"path":"pkg/util.go"}`})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(second.Output, "NESTED") {
		t.Errorf("second read repeats nested instructions: %q", second.Output[:min(60, len(second.Output))])
	}
	runtimeWithFiles := NewRuntime(env.Workspace, env.SessionID, nil)
	runtimeWithFiles.SetNestedInstructionsWithFiles(func(path string) (string, []string) {
		return "NESTED " + filepath.Base(path), []string{"pkg/AGENTS.md"}
	})
	loaded, err := runtimeWithFiles.Execute(context.Background(), agent.ToolCall{Name: "read", Arguments: `{"path":"pkg/util.go"}`})
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Loaded) != 1 || loaded.Loaded[0] != "pkg/AGENTS.md" {
		t.Errorf("loaded files %q", loaded.Loaded)
	}
}
