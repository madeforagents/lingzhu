package tool

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lingzhu/internal/agent"
	"lingzhu/internal/permission"
)

func testEnv(t *testing.T) Env {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"main.go":        "package main\n\nfunc main() {\n\tprintln(\"hi\")\n}\n",
		"pkg/util.go":    "package pkg\n\nfunc Add(a, b int) int { return a + b }\n",
		"pkg/note.md":    "# Notes\n\nAdd things here.\n",
		"pkg/.env":       "TOKEN=secret\n",
		"pkg/.env.local": "LOCAL=1\n",
	}
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	return Env{Workspace: abs, SessionID: "ses_test"}
}

func runTool(t *testing.T, item Tool, env Env, input any) agent.ToolResult {
	t.Helper()
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	result, err := item.Run(context.Background(), data, env)
	if err != nil {
		t.Fatalf("%s: %v", item.Name(), err)
	}
	return result
}

func TestReadFileAndDirectory(t *testing.T) {
	env := testEnv(t)
	out := runTool(t, Read{}, env, readInput{Path: "main.go"}).Output
	if !strings.Contains(out, "1: package main") || !strings.Contains(out, "4: \tprintln") {
		t.Errorf("read output %q", out)
	}
	dir := runTool(t, Read{}, env, readInput{Path: "pkg"}).Output
	if !strings.Contains(dir, ".env\n") || !strings.Contains(dir, "util.go\n") {
		t.Errorf("directory output %q", dir)
	}
	page := runTool(t, Read{}, env, readInput{Path: "main.go", Offset: 3, Limit: 1}).Output
	if !strings.Contains(page, "3: func main()") || strings.Contains(page, "4:") {
		t.Errorf("paged output %q", page)
	}
}

func TestGlobAndGrep(t *testing.T) {
	env := testEnv(t)
	globbed := runTool(t, Glob{}, env, globInput{Pattern: "**/*.go"}).Output
	if !strings.Contains(globbed, "main.go") || !strings.Contains(globbed, "pkg/util.go") || strings.Contains(globbed, ".md") {
		t.Errorf("glob output %q", globbed)
	}
	grep := runTool(t, Grep{}, env, grepInput{Pattern: "func Add"}).Output
	if !strings.Contains(grep, "pkg/util.go") || !strings.Contains(grep, "Line 3:") {
		t.Errorf("grep output %q", grep)
	}
	literal := runTool(t, Grep{}, env, grepInput{Pattern: "Add things", Literal: true}).Output
	if !strings.Contains(literal, "note.md") {
		t.Errorf("literal grep %q", literal)
	}
}

func TestEditAndWrite(t *testing.T) {
	env := testEnv(t)
	result := runTool(t, Edit{}, env, editInput{
		Path:      "main.go",
		OldString: "println(\"hi\")",
		NewString: "println(\"hello\")",
	})
	if !strings.Contains(result.Output, "1 replacement") || !strings.Contains(result.Diff, "-	println(\"hi\")") {
		t.Errorf("edit %+v", result)
	}
	data, err := os.ReadFile(filepath.Join(env.Workspace, "main.go"))
	if err != nil || !strings.Contains(string(data), "hello") {
		t.Errorf("file after edit: %q, %v", string(data), err)
	}
	if _, err := (Edit{}).Run(context.Background(), json.RawMessage(`{"path":"main.go","oldString":"missing","newString":"x"}`), env); err == nil {
		t.Error("edit replaced missing text")
	}
	written := runTool(t, Write{}, env, writeInput{Path: "new/dir/file.txt", Content: "one\ntwo\n"})
	if !strings.Contains(written.Output, "Created") || !strings.Contains(written.Diff, "+one") {
		t.Errorf("write %+v", written)
	}
	crlf := filepath.Join(env.Workspace, "crlf.txt")
	if err := os.WriteFile(crlf, []byte("a\r\nb\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTool(t, Edit{}, env, editInput{Path: "crlf.txt", OldString: "a\nb", NewString: "A\nB"})
	data, err = os.ReadFile(crlf)
	if err != nil || string(data) != "A\r\nB\r\n" {
		t.Errorf("edited CRLF file: %q, %v", string(data), err)
	}
}

func TestShell(t *testing.T) {
	env := testEnv(t)
	result := runTool(t, Shell{}, env, shellInput{Command: "echo hi"})
	if !strings.Contains(result.Output, "hi") {
		t.Errorf("shell output %q", result.Output)
	}
}

// Reading is allowed anywhere; writing outside the workspace asks, and
// .env files are read like any other file.
func TestExternalPaths(t *testing.T) {
	env := testEnv(t)
	requests, err := Read{}.Requests(json.RawMessage(`{"path":"../outside.txt"}`), env)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0].Action != "read" {
		t.Fatalf("read requests %+v", requests)
	}
	requests, err = Write{}.Requests(json.RawMessage(`{"path":"../outside.txt","content":"x"}`), env)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 || requests[0].Action != "external_directory" || requests[1].Action != "edit" {
		t.Fatalf("write requests %+v", requests)
	}
	requests, err = Glob{}.Requests(json.RawMessage(`{"pattern":"**/*.go","path":"../outside"}`), env)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0].Action != "glob" {
		t.Fatalf("glob requests %+v", requests)
	}
	requests, err = Read{}.Requests(json.RawMessage(`{"path":"pkg/.env"}`), env)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0].Action != "read" || requests[0].Resources[0] != "pkg/.env" {
		t.Errorf("read requests %+v", requests)
	}
}

func TestToolSchemas(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	defs := runtime.Tools()
	if len(defs) != 8 {
		t.Fatalf("%d tools", len(defs))
	}
	names := map[string]bool{}
	for _, def := range defs {
		names[def.Name] = true
		if def.Name == "" || def.Description == "" || !json.Valid(def.Parameters) {
			t.Errorf("tool %q schema: %s", def.Name, def.Parameters)
		}
	}
	if !names["question"] || !names["webfetch"] {
		t.Errorf("tools %v", names)
	}
}

func TestRuntimeAsksAndExecutes(t *testing.T) {
	env := testEnv(t)
	var asked []string
	runtime := NewRuntime(env.Workspace, env.SessionID, func(_ context.Context, request permission.Request) error {
		asked = append(asked, request.Action)
		return nil
	})
	result, err := runtime.Execute(context.Background(), agent.ToolCall{
		ID: "call_1", Name: "read", Arguments: `{"path":"main.go"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "package main") {
		t.Errorf("output %q", result.Output)
	}
	if len(asked) != 1 || asked[0] != "read" {
		t.Errorf("asked %v", asked)
	}
}
