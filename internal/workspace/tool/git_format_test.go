package tool

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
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
	if err := os.Mkdir(filepath.Join(env.Workspace, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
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
	for _, allowed := range []string{"read", "grep", "glob", "webfetch", "question", "git"} {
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
}

// Git status, log and diff read a real repository without changing it.
func TestGitToolReadsRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	env := testEnv(t)
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = env.Workspace
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init")
	run("add", "main.go")
	run("-c", "user.email=t@t", "-c", "user.name=t", "commit", "-m", "first")
	if err := os.WriteFile(filepath.Join(env.Workspace, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	status := runTool(t, Git{}, env, gitInput{Action: "status"}).Output
	if !strings.Contains(status, "main.go") {
		t.Errorf("status %q", status)
	}
	diff := runTool(t, Git{}, env, gitInput{Action: "diff"}).Output
	if !strings.Contains(diff, "println") {
		t.Errorf("diff %q", diff)
	}
	log := runTool(t, Git{}, env, gitInput{Action: "log"}).Output
	if !strings.Contains(log, "first") {
		t.Errorf("log %q", log)
	}
	data, err := json.Marshal(gitInput{Action: "push"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (Git{}).Run(context.Background(), data, env); err == nil {
		t.Error("a writing action was accepted")
	}
}
