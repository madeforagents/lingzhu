package app

import (
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo/ui"
)

// An assistant message with a lone tool call draws a summary line, opening to the call and its result, as opencode's timeline does.
func TestToolCard(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "read it", Done: true},
		{
			ID: 2, Role: agent.RoleAssistant, Text: "checking", Done: true,
			Parts: []agent.Part{
				{Type: "text", Text: "checking", Status: agent.PartDone},
				{
					Type: "tool", Status: agent.PartDone, ToolCallID: "call_1", Tool: "read",
					Input: `{"path":"main.go"}`, Output: "package main",
				},
			},
			ToolCalls: []agent.ToolCall{{ID: "call_1", Name: "read", Arguments: `{"path":"main.go"}`}},
		},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("读取 1 个文件") {
		t.Fatalf("no summary in %q", tt.Texts())
	}
	if tt.HasText("main.go") {
		t.Fatalf("the call shows while the summary is closed: %q", tt.Texts())
	}
	if err := tt.Click("读取 1 个文件"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	for _, want := range []string{"读取", "main.go"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if tt.HasText("package main") {
		t.Fatalf("output shows while the summary is closed: %q", tt.Texts())
	}
	if err := tt.Click("读取 main.go"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("package main") {
		t.Errorf("the read call still opens its raw output in %q", tt.Texts())
	}
}

// A tool call is visible while its input is still streaming.
func TestToolStreamingInput(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant,
		Parts: []agent.Part{{Type: agent.PartTool, Status: agent.PartStreaming, Tool: "read", Input: `{"path"`}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.ToolRead()) {
		t.Fatalf("no streaming tool row in %q", tt.Texts())
	}
}

// A diff part counts its changes on its row and shows the diff when opened.
func TestToolDiff(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{
			Type: "tool", Status: agent.PartDone, ToolCallID: "call_1", Tool: "edit",
			Input: `{"path":"main.go"}`,
			Diff:  "--- a/main.go\n+++ b/main.go\n@@ -1 +1 @@\n-old\n+new\n",
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.ToolGroupEdit()) || !tt.HasText("main.go") {
		t.Fatalf("no summary in %q", tt.Texts())
	}
	if err := tt.Click("main.go"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	if !tt.HasText("+1") || !tt.HasText("−1") {
		t.Errorf("no change counts in %q", tt.Texts())
	}
	if tt.HasText("old") || tt.HasText("new") {
		t.Fatalf("diff shows while the file card is closed: %q", tt.Texts())
	}
	card, ok := tt.AccessByRole(ui.RoleDisclosure, "main.go")
	if !ok {
		t.Fatalf("no file card trigger in %q", tt.Texts())
	}
	tt.ClickAt(card.Bounds.Center())
	tt.Frame()
	if !tt.HasText("old") || !tt.HasText("new") {
		t.Errorf("no diff after opening in %q", tt.Texts())
	}
}

// A running change shows the diff progress reported, so an edit's diff is visible before the call settles.
func TestToolDiffWhileRunning(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant,
		Parts: []agent.Part{{
			Type: agent.PartTool, Status: agent.PartRunning, Tool: "edit",
			Input: `{"path":"main.go"}`,
			Diff:  "--- a/main.go\n+++ b/main.go\n@@ -1 +1 @@\n-old\n+new\n",
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.Working()) {
		t.Fatalf("no working status in %q", tt.Texts())
	}
	if err := tt.Click("main.go"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	card, ok := tt.AccessByRole(ui.RoleDisclosure, "main.go")
	if !ok {
		t.Fatalf("no file card trigger in %q", tt.Texts())
	}
	tt.ClickAt(card.Bounds.Center())
	tt.Frame()
	if !tt.HasText("new") {
		t.Errorf("no diff while the call runs in %q", tt.Texts())
	}
}

// A truncated tool call says so on its row and names the saved full output.
func TestToolOutputTruncated(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{
			Type:       "tool",
			Status:     agent.PartDone,
			ToolCallID: "call_1",
			Tool:       "shell",
			Input:      `{"command":"yes"}`,
			Output:     "preview\n(output truncated: showing lines 1-1 of 2)",
			OutputID:   "out_1",
			Truncated:  true,
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if err := tt.Click("运行 1 个命令"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	if !tt.HasText(a.text.ToolOutputTruncated()) {
		t.Fatalf("no truncation label in %q", tt.Texts())
	}
	if err := tt.Click("运行 yes"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(a.text.ToolOutputKept()) {
		t.Errorf("no kept output note in %q", tt.Texts())
	}
}

// A shell command that exited non-zero says so on its row, before it is opened.
func TestToolShellExit(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{
			Type: "tool", Status: agent.PartDone, ToolCallID: "call_1", Tool: "shell",
			Input: `{"command":"false"}`, Output: "(exit code 1)\n",
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if err := tt.Click("运行 1 个命令"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(a.text.ToolExit(1)) {
		t.Errorf("no exit code in %q", tt.Texts())
	}
}

// A command that timed out says that on its row.
func TestToolShellTimeout(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{
			Type: "tool", Status: agent.PartDone, ToolCallID: "call_1", Tool: "shell",
			Input: `{"command":"sleep 10"}`, Output: "(command timed out after 2m0s)\n",
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if err := tt.Click("运行 1 个命令"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(a.text.ToolTimeout()) {
		t.Errorf("no timeout in %q", tt.Texts())
	}
}

// A failed call shows that it failed, and its error when opened.
func TestToolErrorRow(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{
			Type: "tool", Status: agent.PartError, ToolCallID: "call_1", Tool: "read",
			Input: `{"path":"missing.go"}`, Error: "file not found",
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("读取 1 个文件") {
		t.Fatalf("no summary in %q", tt.Texts())
	}
	if !tt.HasText(a.text.ToolFailed()) {
		t.Errorf("no failure in %q", tt.Texts())
	}
	if tt.HasText("file not found") {
		t.Fatalf("error shows while the summary is closed: %q", tt.Texts())
	}
	if err := tt.Click("读取 1 个文件"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("读取 missing.go"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("file not found") {
		t.Errorf("no error after opening in %q", tt.Texts())
	}
}

// toolSummary names a call's subject on one line, whatever the tool.
func TestToolSummary(t *testing.T) {
	if got := viewmodel.ToolSummary("shell", "{\"command\":\"go test\\n./...\"}"); got != "go test ./..." {
		t.Errorf("command summary %q", got)
	}
	if got := viewmodel.ToolSummary("read", `{"path":"main.go","pattern":"x"}`); got != "main.go" {
		t.Errorf("path summary %q", got)
	}
	if got := viewmodel.ToolSummary("grep", `{"path":"internal","pattern":"func main"}`); got != "func main" {
		t.Errorf("grep summary %q", got)
	}
	if got := viewmodel.ToolSummary("read", `not json`); got != "" {
		t.Errorf("bad input summary %q", got)
	}
}
