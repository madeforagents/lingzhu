package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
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
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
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

// Ignored paths, hidden files and default build directories stay out of glob and grep.
func TestGlobAndGrepHonorIgnores(t *testing.T) {
	env := testEnv(t)
	files := map[string]string{
		".gitignore":        "ignored.txt\nignored-dir/\n*.log\n!keep.log\n",
		".ignore":           "secret.txt\n",
		"visible.go":        "needle\n",
		"ignored.txt":       "needle\n",
		"ignored-dir/a.go":  "needle\n",
		"logs/app.log":      "needle\n",
		"logs/keep.log":     "needle\n",
		"logs/extra.go":     "needle\n",
		"node_modules/a.go": "needle\n",
		"vendor/v.go":       "needle\n",
		"dist/out.js":       "needle\n",
		"secret.txt":        "needle\n",
		".hidden.txt":       "needle\n",
	}
	for name, content := range files {
		path := filepath.Join(env.Workspace, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	globbed := runTool(t, Glob{}, env, globInput{Pattern: "**/*"}).Output
	for _, want := range []string{"visible.go", "logs/keep.log", "logs/extra.go"} {
		if !strings.Contains(globbed, want) {
			t.Errorf("glob misses %q: %q", want, globbed)
		}
	}
	for _, unwanted := range []string{"ignored.txt", "ignored-dir/a.go", "logs/app.log", "node_modules/a.go", "vendor/v.go", "dist/out.js", "secret.txt", ".hidden.txt"} {
		if strings.Contains(globbed, unwanted) {
			t.Errorf("glob includes ignored %q: %q", unwanted, globbed)
		}
	}
	grepped := runTool(t, Grep{}, env, grepInput{Pattern: "needle"}).Output
	for _, want := range []string{"visible.go", "logs/keep.log", "logs/extra.go"} {
		if !strings.Contains(grepped, want) {
			t.Errorf("grep misses %q: %q", want, grepped)
		}
	}
	for _, unwanted := range []string{"ignored.txt", "ignored-dir/a.go", "logs/app.log", "node_modules/a.go", "vendor/v.go", "dist/out.js", "secret.txt", ".hidden.txt"} {
		if strings.Contains(grepped, unwanted) {
			t.Errorf("grep includes ignored %q: %q", unwanted, grepped)
		}
	}
	hidden := runTool(t, Glob{}, env, globInput{Pattern: "**/*", Hidden: true}).Output
	if !strings.Contains(hidden, ".hidden.txt") {
		t.Errorf("hidden glob misses hidden file: %q", hidden)
	}
}

// Reading a page streams the file and still reports the total line count.
func TestReadPageReportsTotal(t *testing.T) {
	env := testEnv(t)
	path := filepath.Join(env.Workspace, "lines.txt")
	if err := os.WriteFile(path, []byte("a\r\nb\r\nc"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := runTool(t, Read{}, env, readInput{Path: "lines.txt", Offset: 2, Limit: 1}).Output
	if !strings.Contains(out, "2: b\n") || !strings.Contains(out, "showing 1 lines of 3; continue with offset 3") {
		t.Errorf("paged output %q", out)
	}
	if strings.Contains(out, "1: a") || strings.Contains(out, "3: c") {
		t.Errorf("paged output includes extra lines: %q", out)
	}
	if _, err := (Read{}).Run(context.Background(), json.RawMessage(`{"path":"lines.txt","offset":4}`), env); err == nil {
		t.Error("read accepted an offset past the end")
	}
}

// Concurrent edits to one file serialize so neither change is lost.
func TestConcurrentEditsSerialize(t *testing.T) {
	env := testEnv(t)
	path := filepath.Join(env.Workspace, "main.go")
	if err := os.WriteFile(path, []byte("a\nb\nc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	calls := []agent.ToolCall{
		{ID: "1", Name: "edit", Arguments: `{"path":"main.go","oldString":"a","newString":"A"}`},
		{ID: "2", Name: "edit", Arguments: `{"path":"main.go","oldString":"b","newString":"B"}`},
	}
	var wg sync.WaitGroup
	errs := make([]error, len(calls))
	for i, call := range calls {
		wg.Add(1)
		go func(i int, call agent.ToolCall) {
			defer wg.Done()
			_, errs[i] = runtime.Execute(context.Background(), call)
		}(i, call)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("edit %d: %v", i, err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "A\nB\nc\n" {
		t.Errorf("file after concurrent edits %q", data)
	}
}

// A long output preview keeps both its start and its end.
func TestClipOutputKeepsBothEnds(t *testing.T) {
	runtime := NewRuntime(t.TempDir(), "ses_test", nil)
	runtime.SetOutputSaver(func(string) (string, error) { return "out_1", nil })
	full := "FIRST\n" + strings.Repeat("middle\n", 3000) + "LAST\n"
	result := runtime.clip(agent.ToolResult{Output: full})
	if !result.Truncated || !strings.Contains(result.Output, "FIRST") || !strings.Contains(result.Output, "LAST") {
		t.Errorf("preview %q", result.Output)
	}
	if !strings.Contains(result.Output, "output truncated") || !strings.Contains(result.Output, "full output kept") {
		t.Errorf("preview lacks marker: %q", result.Output)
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

// Replacing a file keeps its permission bits.
func TestWritePreservesMode(t *testing.T) {
	env := testEnv(t)
	path := filepath.Join(env.Workspace, "secret.txt")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	runTool(t, Write{}, env, writeInput{Path: "secret.txt", Content: "new"})
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v after write", info.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "new" {
		t.Errorf("content %q err %v", data, err)
	}
}

func TestShell(t *testing.T) {
	env := testEnv(t)
	result := runTool(t, Shell{}, env, shellInput{Command: "echo hi"})
	if !strings.Contains(result.Output, "hi") {
		t.Errorf("shell output %q", result.Output)
	}
	if got := (shellInput{Cwd: "pkg"}).directory(); got != "pkg" {
		t.Errorf("cwd alias %q", got)
	}
	description := (Shell{}).Definition().Description
	osName, shellName := "Windows", "cmd"
	if runtime.GOOS != "windows" {
		osName, shellName = "Linux", "sh"
	}
	if runtime.GOOS == "darwin" {
		osName = "macOS"
	}
	for _, want := range []string{osName, shellName, "LINGZHU_SESSION_ID"} {
		if !strings.Contains(description, want) {
			t.Errorf("shell description lacks %q: %s", want, description)
		}
	}
}

// Reading, searching and writing outside the workspace all ask for the directory first; inside files do not.
func TestExternalPaths(t *testing.T) {
	env := testEnv(t)
	for _, test := range []struct {
		name     string
		requests func() ([]permission.Request, error)
		action   string
	}{
		{"read", func() ([]permission.Request, error) {
			return (Read{}).Requests(json.RawMessage(`{"path":"../outside.txt"}`), env)
		}, "read"},
		{"glob", func() ([]permission.Request, error) {
			return (Glob{}).Requests(json.RawMessage(`{"pattern":"**/*.go","path":"../outside"}`), env)
		}, "glob"},
		{"grep", func() ([]permission.Request, error) {
			return (Grep{}).Requests(json.RawMessage(`{"pattern":"x","path":"../outside"}`), env)
		}, "grep"},
	} {
		requests, err := test.requests()
		if err != nil {
			t.Fatalf("%s: %v", test.name, err)
		}
		if len(requests) != 2 || requests[0].Action != "external_directory" || requests[1].Action != test.action {
			t.Errorf("%s requests %+v", test.name, requests)
		}
	}
	requests, err := Write{}.Requests(json.RawMessage(`{"path":"../outside.txt","content":"x"}`), env)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 || requests[0].Action != "external_directory" || requests[1].Action != "edit" {
		t.Fatalf("write requests %+v", requests)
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
	if len(defs) != 12 {
		t.Fatalf("%d tools", len(defs))
	}
	names := map[string]bool{}
	for _, def := range defs {
		names[def.Name] = true
		if def.Name == "" || def.Description == "" || !json.Valid(def.Parameters) {
			t.Errorf("tool %q schema: %s", def.Name, def.Parameters)
		}
	}
	if !names["webfetch"] || !names["batch"] || !names["patch"] {
		t.Errorf("tools %v", names)
	}
	if names["question"] {
		t.Error("question offered without a handler")
	}
	if names["subagent"] {
		t.Error("subagent offered without a handler")
	}
	if names["cancel"] {
		t.Error("cancel offered without background work")
	}
	runtime.SetQuestionHandler(func(context.Context, []QuestionPrompt) ([][]string, error) { return nil, nil })
	runtime.SetSubagentHandler(func(context.Context, SubagentRequest) (string, error) { return "", nil })
	runtime.SetCancelSubagentHandler(func(string) CancelOutcome { return OutcomeMissing })
	found := map[string]bool{}
	for _, def := range runtime.Tools() {
		found[def.Name] = true
	}
	if !found["question"] || !found["subagent"] || !found["cancel"] {
		t.Errorf("handlers did not add tools %v", found)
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

// Every tool the app ships reads as the kind of work it does, and names the input a row shows.
func TestDescribe(t *testing.T) {
	cases := []struct {
		name  string
		kind  Kind
		first string
		path  bool
	}{
		{"read", KindRead, "path", true},
		{"edit", KindEdit, "path", true},
		{"write", KindEdit, "path", true},
		{"glob", KindSearch, "pattern", false},
		{"grep", KindSearch, "pattern", false},
		{"shell", KindShell, "command", false},
	}
	for _, c := range cases {
		d := Describe(c.name)
		if d.Kind != c.kind {
			t.Errorf("%s kind %v, want %v", c.name, d.Kind, c.kind)
		}
		if len(d.Summary) == 0 || d.Summary[0] != c.first {
			t.Errorf("%s summary %q", c.name, d.Summary)
		}
		if d.Path != c.path {
			t.Errorf("%s path %v, want %v", c.name, d.Path, c.path)
		}
	}
}

// A tool the app does not ship still names something to show.
func TestDescribeUnknown(t *testing.T) {
	d := Describe("mcp_thing")
	if d.Kind != KindOther {
		t.Errorf("kind %v", d.Kind)
	}
	if len(d.Summary) == 0 {
		t.Error("no summary keys for an unknown tool")
	}
}

// DiffStats reads a diff's file and its added and removed lines.
func TestDiffStats(t *testing.T) {
	path, additions, deletions := DiffStats("--- a/main.go\n+++ b/main.go\n@@ -1 +1 @@\n-old\n+new\n")
	if path != "main.go" || additions != 1 || deletions != 1 {
		t.Errorf("path %q, +%d, -%d", path, additions, deletions)
	}
}

// DiffLines drops only the diff's own file headers, not changed lines that happen to begin with dashes or pluses.
func TestDiffLinesKeepsChangedDashes(t *testing.T) {
	lines := DiffLines("--- a/x\n+++ b/x\n@@ -1 +1 @@\n--- old comment\n+++ new comment\n")
	if len(lines) != 3 || lines[1] != "--- old comment" || lines[2] != "+++ new comment" {
		t.Errorf("lines %q", lines)
	}
}

// A diff longer than the bound is cut, with a marker where it stopped.
func TestDiffLinesBound(t *testing.T) {
	var b strings.Builder
	b.WriteString("--- a/x\n+++ b/x\n")
	for range diffMaxLines + 10 {
		b.WriteString("+line\n")
	}
	lines := DiffLines(b.String())
	if len(lines) != diffMaxLines+1 || lines[len(lines)-1] != "…" {
		t.Errorf("%d lines, last %q", len(lines), lines[len(lines)-1])
	}
}

// ShellExit reads the exit code a shell result appended to its output.
func TestShellExit(t *testing.T) {
	if code, ok := ShellExit("out\n(exit code 2)\n"); !ok || code != 2 {
		t.Errorf("exit %d, %v", code, ok)
	}
	if _, ok := ShellExit("all good\n"); ok {
		t.Error("read an exit code from a successful command")
	}
}

// A timed-out shell result is told apart from a successful one.
func TestShellTimedOut(t *testing.T) {
	if !ShellTimedOut("out\n(command timed out after 2m0s)") {
		t.Error("missed a timeout")
	}
	if !ShellTimedOut("out\n(command timed out after 2m0s)\n") {
		t.Error("missed a timeout with a trailing line break")
	}
	if ShellTimedOut("out\n(exit code 1)") {
		t.Error("read a timeout from a failed command")
	}
	if ShellTimedOut("grep: (command timed out after 2m0s)\nmore output\n") {
		t.Error("read a timeout from command output")
	}
}

// A long output is cut, its full text is kept, and a shell's ending stays on the row.
func TestClipOutputKeepsFullText(t *testing.T) {
	runtime := NewRuntime(t.TempDir(), "ses_test", nil)
	kept := ""
	runtime.SetOutputSaver(func(text string) (string, error) {
		kept = text
		return "out_1", nil
	})
	full := strings.Repeat("line\n", 3000) + "(exit code 2)"
	result := runtime.clip(agent.ToolResult{Output: full})
	if !result.Truncated || result.OutputID != "out_1" {
		t.Fatalf("result %+v", result)
	}
	if !strings.Contains(result.Output, "output truncated") ||
		!strings.Contains(result.Output, "(exit code 2)") ||
		!strings.Contains(result.Output, "full output kept") {
		t.Errorf("preview %q", result.Output)
	}
	if kept != full {
		t.Errorf("kept output is %d bytes, want %d", len(kept), len(full))
	}
}

// A short output is left alone.
func TestClipOutputKeepsShortText(t *testing.T) {
	runtime := NewRuntime(t.TempDir(), "ses_test", nil)
	runtime.SetOutputSaver(func(text string) (string, error) { return "out_1", nil })
	result := runtime.clip(agent.ToolResult{Output: "ok\n"})
	if result.Truncated || result.OutputID != "" || result.Output != "ok\n" {
		t.Errorf("result %+v", result)
	}
}

// A single very long line is cut without splitting a character.
func TestClipOutputLongLine(t *testing.T) {
	runtime := NewRuntime(t.TempDir(), "ses_test", nil)
	runtime.SetOutputSaver(func(text string) (string, error) { return "out_1", nil })
	result := runtime.clip(agent.ToolResult{Output: strings.Repeat("灵", maxOutputBytes)})
	if !result.Truncated {
		t.Fatal("not truncated")
	}
	if !strings.Contains(result.Output, "output truncated") {
		t.Errorf("preview %q", result.Output)
	}
}

func TestQuestionAsksAndFormats(t *testing.T) {
	env := testEnv(t)
	var asked []QuestionPrompt
	env.Ask = func(_ context.Context, questions []QuestionPrompt) ([][]string, error) {
		asked = questions
		return [][]string{{"Fast", "Safe"}, nil, {"custom"}}, nil
	}
	result := runTool(t, Ask{}, env, askInput{Questions: []QuestionPrompt{
		{Question: "Which?", Options: []QuestionOption{{Label: "Fast"}, {Label: "Safe"}}, Multiple: true},
		{Question: "Anything?"},
		{Question: "Name?"},
	}})
	if len(asked) != 3 || asked[0].Question != "Which?" {
		t.Fatalf("asked %+v", asked)
	}
	for _, want := range []string{`"Which?"="Fast, Safe"`, `"Anything?"="Unanswered"`, `"Name?"="custom"`} {
		if !strings.Contains(result.Output, want) {
			t.Errorf("output %q lacks %q", result.Output, want)
		}
	}
}

func TestQuestionRejectsBadInput(t *testing.T) {
	env := testEnv(t)
	cases := []string{
		`{"questions":[]}`,
		`{"questions":[{"question":"  "}]}`,
		`{"questions":[{"question":"x","options":[{"label":""}]}]}`,
	}
	for _, input := range cases {
		if _, err := (Ask{}).Run(context.Background(), json.RawMessage(input), env); err == nil {
			t.Errorf("accepted %s", input)
		}
	}
	if _, err := (Ask{}).Run(context.Background(), json.RawMessage(`{"questions":[{"question":"x"}]}`), env); err == nil {
		t.Error("asked without a handler")
	}
}

// A running command reports what it has printed, so the view can show it before the command ends.
func TestShellProgressReportsOutput(t *testing.T) {
	buf := &cappedBuffer{limit: 1024}
	var reports []string
	ctx := agent.WithToolProgress(context.Background(), func(progress agent.ToolProgress) {
		reports = append(reports, progress.Output)
	})
	w := &shellProgress{buf: buf, progress: newProgressThrottle(ctx)}
	if _, err := w.Write([]byte("first\n")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(120 * time.Millisecond)
	if _, err := w.Write([]byte("second\n")); err != nil {
		t.Fatal(err)
	}
	if len(reports) < 2 {
		t.Fatalf("reports %q", reports)
	}
	if reports[0] != "first\n" {
		t.Errorf("first report %q", reports[0])
	}
	if last := reports[len(reports)-1]; last != "first\nsecond\n" {
		t.Errorf("last report %q", last)
	}
}

func fetchServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/json":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"ok":true}`)
		case "/missing":
			http.NotFound(w, r)
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<html><head><title>Hidden title</title><style>.x{}</style></head><body>
				<h1>Docs</h1>
				<p>Hello <strong>world</strong> and <a href="/guide">guide</a>.</p>
				<script>bad()</script>
				<ul><li>One</li><li>Two</li></ul>
				<pre><code>a := 1
b := 2</code></pre>
			</body></html>`)
		}
	}))
}

func TestWebFetchReadsHTML(t *testing.T) {
	server := fetchServer(t)
	defer server.Close()
	env := testEnv(t)
	result := runTool(t, WebFetch{}, env, webFetchInput{URL: server.URL + "/docs"})
	out := result.Output
	for _, want := range []string{"# Docs", "Hello **world**", "[guide](/guide)", "- One", "a := 1"} {
		if !strings.Contains(out, want) {
			t.Errorf("markdown %q lacks %q", out, want)
		}
	}
	for _, unwanted := range []string{"Hidden title", "bad()", ".x{}"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("markdown keeps %q: %q", unwanted, out)
		}
	}
	text := runTool(t, WebFetch{}, env, webFetchInput{URL: server.URL, Format: "text"}).Output
	if strings.Contains(text, "# Docs") || strings.Contains(text, "**world**") {
		t.Errorf("text has markup: %q", text)
	}
	if !strings.Contains(text, "Docs") || !strings.Contains(text, "One") {
		t.Errorf("text misses content: %q", text)
	}
	html := runTool(t, WebFetch{}, env, webFetchInput{URL: server.URL, Format: "html"}).Output
	if !strings.Contains(html, "<h1>Docs</h1>") {
		t.Errorf("html %q", html)
	}
}

func TestWebFetchJSONAndErrors(t *testing.T) {
	server := fetchServer(t)
	defer server.Close()
	env := testEnv(t)
	jsonOut := runTool(t, WebFetch{}, env, webFetchInput{URL: server.URL + "/json"}).Output
	if !strings.Contains(jsonOut, "```json") || !strings.Contains(jsonOut, `"ok":true`) {
		t.Errorf("json %q", jsonOut)
	}
	for _, input := range []webFetchInput{
		{URL: server.URL + "/missing"},
		{URL: "ftp://example.com/file"},
		{URL: "https://user:pass@example.com/"},
		{URL: server.URL, Format: "pdf"},
	} {
		if _, err := (WebFetch{}).Run(context.Background(), mustJSON(t, input), env); err == nil {
			t.Errorf("accepted %+v", input)
		}
	}
}

func TestWebFetchRequests(t *testing.T) {
	requests, err := WebFetch{}.Requests(json.RawMessage(`{"url":"https://example.com/a#part"}`), Env{})
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0].Action != "webfetch" || requests[0].Resources[0] != "https://example.com/a" {
		t.Errorf("requests %+v", requests)
	}
}

func mustJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
