package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo/ui"
)

// A draft shows the workspace folder's name.
func TestDraftWorkspaceName(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Workspace = filepath.Join(t.TempDir(), "project")
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("project") {
		t.Errorf("no workspace name in %q", tt.Texts())
	}
}

// A new chat starts in the same workspace as the conversation it follows.
func TestNewChatInheritsWorkspace(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Workspace = t.TempDir()
	next := a.newChat()
	if next.Workspace != conv.Workspace {
		t.Errorf("workspace %q, want %q", next.Workspace, conv.Workspace)
	}
}

// A draft chooses its workspace between the welcome and the composer.
func TestDraftWorkspaceChoice(t *testing.T) {
	a := New()
	a.current().Workspace = filepath.Join(t.TempDir(), "project")
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	greeting, ok := tt.Find("你好，我是灵珠")
	if !ok {
		t.Fatalf("no welcome in %q", tt.Texts())
	}
	workspace, ok := tt.Find("project")
	if !ok {
		t.Fatalf("no workspace in %q", tt.Texts())
	}
	send, ok := tt.Find("发送")
	if !ok {
		t.Fatalf("no send button in %q", tt.Texts())
	}
	from, ok := tt.Find("从")
	if !ok {
		t.Fatalf("no workspace lead-in in %q", tt.Texts())
	}
	start, ok := tt.Find("开始")
	if !ok {
		t.Fatalf("no workspace lead-out in %q", tt.Texts())
	}
	if from.X+from.W > workspace.X {
		t.Errorf("workspace lead-in at x %.1f is not before it", from.X)
	}
	if start.X < workspace.X+workspace.W {
		t.Errorf("workspace lead-out at x %.1f is not after it", start.X)
	}
	if greeting.Y+greeting.H > workspace.Y {
		t.Errorf("workspace at y %.1f is not below the welcome", workspace.Y)
	}
	if workspace.Y+workspace.H > send.Y {
		t.Errorf("workspace at y %.1f is not above the composer", workspace.Y)
	}
}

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
		t.Fatalf("output shows while the row is closed: %q", tt.Texts())
	}
	if err := tt.Click("读取 main.go"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("package main") {
		t.Errorf("no output after opening in %q", tt.Texts())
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
	if !tt.HasText("编辑 1 个文件") {
		t.Fatalf("no summary in %q", tt.Texts())
	}
	if err := tt.Click("编辑 1 个文件"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	if !tt.HasText("+1") || !tt.HasText("−1") {
		t.Errorf("no change counts in %q", tt.Texts())
	}
	if tt.HasText("-old") || tt.HasText("+new") {
		t.Fatalf("diff shows while the row is closed: %q", tt.Texts())
	}
	if err := tt.Click("编辑 main.go"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("-old") || !tt.HasText("+new") {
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
	if err := tt.Click("编辑 1 个文件"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("编辑 main.go"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("+new") {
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

// Consecutive calls fold into one activity row, which opens to their own rows.
func TestToolGroup(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b"},
			{Type: "tool", Status: agent.PartDone, Tool: "shell", Input: `{"command":"go test"}`, Output: "ok"},
		},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	label := "运行 1 个命令 · 读取 2 个文件"
	if !tt.HasText(label) {
		t.Fatalf("no group label in %q", tt.Texts())
	}
	for _, hidden := range []string{"a.go", "go test"} {
		if tt.HasText(hidden) {
			t.Fatalf("%q shows while the group is closed: %q", hidden, tt.Texts())
		}
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"a.go", "b.go", "go test"} {
		if !tt.HasText(want) {
			t.Errorf("no %q after opening in %q", want, tt.Texts())
		}
	}
}

// A file read twice counts once in a group's label.
func TestToolGroupCountsFilesOnce(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"./a.go"}`, Output: "a"},
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
		},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("读取 1 个文件") {
		t.Errorf("no single-file label in %q", tt.Texts())
	}
}

// An empty text part draws nothing, so it does not split a group.
func TestToolGroupAcrossEmptyText(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
			{Type: "text", Text: "", Status: agent.PartDone},
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b"},
		},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("读取 2 个文件") {
		t.Errorf("empty text split the group in %q", tt.Texts())
	}
}

// Group labels use the singular and plural nouns of the interface language.
func TestToolGroupEnglish(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
			{Type: "tool", Status: agent.PartDone, Tool: "shell", Input: `{"command":"go test"}`, Output: "ok"},
			{Type: "tool", Status: agent.PartDone, Tool: "shell", Input: `{"command":"git status"}`, Output: "ok"},
		},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("Ran 2 commands · Read 1 file") {
		t.Errorf("no English group label in %q", tt.Texts())
	}
}

// A group with a failed call says so before it is opened.
func TestToolGroupFailure(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
			{Type: "tool", Status: agent.PartError, Tool: "read", Input: `{"path":"b.go"}`, Error: "file not found"},
		},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("读取 2 个文件") {
		t.Errorf("no group label in %q", tt.Texts())
	}
	if !tt.HasText(a.text.ToolFailed()) {
		t.Errorf("no failure in %q", tt.Texts())
	}
}

// A group whose calls were denied says that, not that they failed.
func TestToolGroupDenied(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
			{Type: "tool", Status: agent.PartError, Tool: "shell", Input: `{"command":"rm x"}`, Error: permission.ErrDenied.Error(), ErrorKind: agent.ErrorDenied},
		},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.ToolDenied()) {
		t.Errorf("no denial in %q", tt.Texts())
	}
	if tt.HasText(a.text.ToolFailed()) {
		t.Errorf("a denial reads as a failure in %q", tt.Texts())
	}
}

// A group with a call still running leaves the working status to the header.
func TestToolGroupRunning(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: false,
		Parts: []agent.Part{
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
			{Type: "tool", Status: agent.PartRunning, Tool: "shell", Input: `{"command":"go test"}`},
		},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.Working()) {
		t.Errorf("no working status in %q", tt.Texts())
	}
}

// Calls from separate assistant steps fold into one activity row, as opencode's timeline groups across messages.
func TestToolGroupAcrossMessages(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
		}},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b"},
		}},
		{ID: 3, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: "tool", Status: agent.PartDone, Tool: "shell", Input: `{"command":"go test"}`, Output: "ok"},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	label := "运行 1 个命令 · 读取 2 个文件"
	if !tt.HasText(label) {
		t.Fatalf("no cross-message group in %q", tt.Texts())
	}
	if tt.HasText("a.go") || tt.HasText("go test") {
		t.Fatalf("nested rows show while the group is closed: %q", tt.Texts())
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"a.go", "b.go", "go test"} {
		if !tt.HasText(want) {
			t.Errorf("no %q after opening in %q", want, tt.Texts())
		}
	}
}

// A text reply after a run of calls stays a row of its own.
func TestToolGroupAcrossMessagesFinalText(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
		}},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b"},
		}},
		{ID: 3, Role: agent.RoleAssistant, Done: true, Text: "done", Parts: []agent.Part{
			{Type: "text", Text: "done", Status: agent.PartDone},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("读取 2 个文件") {
		t.Fatalf("no cross-message group in %q", tt.Texts())
	}
	if !tt.HasText("done") {
		t.Errorf("the final text is missing in %q", tt.Texts())
	}
}

// Text between calls breaks the run, so the calls around it stay apart.
func TestToolGroupAcrossMessagesTextBreak(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
		}},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Text: "checking", Parts: []agent.Part{
			{Type: "text", Text: "checking", Status: agent.PartDone},
		}},
		{ID: 3, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b"},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if tt.HasText("读取 2 个文件") {
		t.Fatalf("text did not break the group: %q", tt.Texts())
	}
	if !tt.HasText("checking") || !tt.HasText("读取 1 个文件") {
		t.Errorf("the calls lost their summaries in %q", tt.Texts())
	}
	if tt.HasText("a.go") || tt.HasText("b.go") {
		t.Errorf("closed summaries show their calls in %q", tt.Texts())
	}
	runs := 0
	for _, row := range a.rowsFor(conv) {
		if row.Kind != viewmodel.RowActivity {
			continue
		}
		runs++
		if len(row.Parts) != 1 {
			t.Errorf("a run of %d calls across the reply", len(row.Parts))
		}
	}
	if runs != 2 {
		t.Errorf("%d runs around the reply, want 2", runs)
	}
}

// A message with prose and several calls still groups the calls within it.
func TestToolGroupWithinMessageWithText(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true, Text: "checking",
		Parts: []agent.Part{
			{Type: "text", Text: "checking", Status: agent.PartDone},
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
			{Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b"},
		},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("checking") || !tt.HasText("读取 2 个文件") {
		t.Fatalf("no within-message group in %q", tt.Texts())
	}
	if tt.HasText("a.go") {
		t.Fatalf("nested rows show while the group is closed: %q", tt.Texts())
	}
	if err := tt.Click("读取 2 个文件"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"a.go", "b.go"} {
		if !tt.HasText(want) {
			t.Errorf("no %q after opening in %q", want, tt.Texts())
		}
	}
}

// A tool row says how long the call took.
func TestToolRowDuration(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{
			Type: agent.PartTool, Status: agent.PartDone, Tool: "read",
			Input: `{"path":"a.go"}`, Output: "a",
			StartedAt: 1000, CompletedAt: 4200,
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if err := tt.Click("读取 1 个文件"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(a.text.ElapsedSeconds(3)) {
		t.Errorf("no call time in %q", tt.Texts())
	}
}

// A busy conversation shows one working status at the timeline's end.
func TestWorkingIndicator(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleAssistant}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.Working()) {
		t.Fatalf("no working status in %q", tt.Texts())
	}
	conv.Messages[0].Done = true
	tt.Frame()
	if tt.HasText(a.text.Working()) {
		t.Errorf("the working status stayed after the reply: %q", tt.Texts())
	}
}

// A thought streams as a row, collapsed to its text until opened.
func TestReasoningRow(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant,
		Parts: []agent.Part{{Type: agent.PartReasoning, Text: "checking the file", Status: agent.PartStreaming}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.ReasoningDone()) {
		t.Fatalf("no thought row in %q", tt.Texts())
	}
	if tt.HasText("checking the file") {
		t.Fatalf("thought shows while closed: %q", tt.Texts())
	}
	if err := tt.Click(a.text.ReasoningDone()); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("checking the file") {
		t.Errorf("no thought after opening in %q", tt.Texts())
	}
	conv.Messages[0].Parts[0].Status = agent.PartDone
	tt.Frame()
	if !tt.HasText(a.text.ReasoningDone()) {
		t.Errorf("the finished thought left the timeline in %q", tt.Texts())
	}
}

// Thoughts between calls do not split a run of calls across messages.
func TestToolGroupAcrossMessagesWithReasoning(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartReasoning, Text: "plan one", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
		}},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartReasoning, Text: "plan two", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b"},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("读取 2 个文件") {
		t.Fatalf("thoughts split the group in %q", tt.Texts())
	}
	if tt.HasText("a.go") || tt.HasText("plan one") {
		t.Fatalf("nested rows show while closed: %q", tt.Texts())
	}
	if err := tt.Click("读取 2 个文件"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	for _, want := range []string{"a.go", "b.go", a.text.ReasoningDone()} {
		if !tt.HasText(want) {
			t.Errorf("no %q after opening in %q", want, tt.Texts())
		}
	}
	if err := tt.Click(a.text.ReasoningDone()); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("plan one") {
		t.Errorf("no thought after opening in %q", tt.Texts())
	}
}

// A closed group whose thought still streams leaves the working status to the header.
func TestToolGroupThinking(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartReasoning, Text: "plan one", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
		}},
		{ID: 2, Role: agent.RoleAssistant, Parts: []agent.Part{
			{Type: agent.PartReasoning, Text: "plan two", Status: agent.PartStreaming},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b"},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("读取 2 个文件") || !tt.HasText(a.text.Working()) {
		t.Fatalf("no working group in %q", tt.Texts())
	}
}

// A lone call reads as a summary line like a run of calls, as opencode's timeline does, opening to its own row.
func TestToolGroupSingle(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{
			Type: "tool", Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a",
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("读取 1 个文件") {
		t.Fatalf("a single call has no summary in %q", tt.Texts())
	}
	if tt.HasText("a.go") {
		t.Fatalf("the call shows while the summary is closed: %q", tt.Texts())
	}
	if err := tt.Click("读取 1 个文件"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("读取 a.go") {
		t.Errorf("no row after opening in %q", tt.Texts())
	}
}

// A remembered approval settles the next identical request.
func TestAuthorizeToolAlways(t *testing.T) {
	a := New()
	asks := 0
	a.permissionAnswer = func(permission.Request) permission.Decision {
		asks++
		return permission.AllowAlways
	}
	req := permission.Request{
		Action:    "external_directory",
		Resources: []string{"/away/file"},
		Save:      []string{"/away/file"},
	}
	if err := a.authorizeTool(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if len(a.savedRules) != 1 || a.savedRules[0].Resource != "/away/file" {
		t.Errorf("saved rules %+v", a.savedRules)
	}
	if err := a.authorizeTool(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if asks != 1 {
		t.Errorf("asked %d times, want 1", asks)
	}
}

// Running a command needs no approval by default, as in opencode.
func TestAuthorizeToolAllowsShell(t *testing.T) {
	a := New()
	a.permissionAnswer = func(permission.Request) permission.Decision {
		t.Error("asked to approve a shell command")
		return permission.DenyOnce
	}
	req := permission.Request{
		Action:    "shell",
		Resources: []string{"go test ./..."},
		Save:      []string{"go test ./..."},
	}
	if err := a.authorizeTool(context.Background(), req); err != nil {
		t.Fatal(err)
	}
}

// The permission dialog shows the request and reports the answer.
func TestPermissionDialog(t *testing.T) {
	a := New()
	prompt := &permissionPrompt{
		action:    "shell",
		resources: []string{"go test ./..."},
		save:      []string{"go test ./..."},
		reply:     make(chan permission.Decision, 1),
	}
	a.permission.Enqueue(prompt)
	a.showPermission()
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	for _, want := range []string{"需要确认", "执行命令", "go test ./...", "本次允许", "始终允许", "拒绝"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if err := tt.Click("本次允许"); err != nil {
		t.Fatal(err)
	}
	select {
	case decision := <-prompt.reply:
		if decision != permission.AllowOnce {
			t.Errorf("decision %v", decision)
		}
	default:
		t.Error("the dialog did not answer")
	}
	if a.permission.Current() != nil {
		t.Errorf("permission still open: %+v", a.permission.Current())
	}
}

// A conversation reads a workspace file through a tool call and answers.
func TestToolCallThroughProvider(t *testing.T) {
	workspace := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "hello.txt"), []byte("world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		if requests == 1 {
			if !strings.Contains(string(body), `"tools"`) || !strings.Contains(string(body), `"read"`) {
				t.Errorf("first request has no tools: %s", body)
			}
			io.WriteString(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"read","arguments":"{\"path\":\"hello.txt\"}"}}]}}]}`+"\n\n")
		} else {
			var decoded struct {
				Messages []struct {
					Role       string `json:"role"`
					ToolCallID string `json:"tool_call_id"`
					Content    string `json:"content"`
				} `json:"messages"`
			}
			_ = json.Unmarshal(body, &decoded)
			found := false
			for _, message := range decoded.Messages {
				if message.Role == "tool" && message.ToolCallID == "call_1" && strings.Contains(message.Content, "1: world") {
					found = true
				}
			}
			if !found {
				t.Errorf("second request lacks the tool result: %s", body)
			}
			io.WriteString(w, `data: {"choices":[{"delta":{"content":"It says world."}}]}`+"\n\n")
		}
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	a.replaceProvider(provider.Config{
		ID: "openai", Preset: provider.OpenAI, Name: "OpenAI",
		BaseURL: srv.URL, Models: []provider.Model{{ID: "gpt", Name: "GPT", Tools: true}},
	})
	conv := a.current()
	conv.Workspace = workspace
	conv.ModelProvider = "openai"
	conv.ModelID = "gpt"
	if !a.send(conv, "what does hello.txt say?") {
		t.Fatal("send refused")
	}
	if requests != 2 {
		t.Fatalf("requests %d", requests)
	}
	if len(conv.Messages) != 3 {
		t.Fatalf("messages %+v", conv.Messages)
	}
	toolPart := conv.Messages[1].Parts[0]
	if toolPart.Type != "tool" || !strings.Contains(toolPart.Output, "1: world") {
		t.Errorf("tool part %+v", toolPart)
	}
	if got := conv.Messages[2].Text; got != "It says world." {
		t.Errorf("answer %q", got)
	}
}

// A call whose output is cut keeps its full text in the database, which the view copies from.
func TestToolOutputKeptInStore(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	conv := &agent.Conversation{Workspace: t.TempDir(), SessionID: "ses_test"}
	exec := a.toolRuntime(conv)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	result, err := exec.Execute(ctx, agent.ToolCall{
		ID: "call_1", Name: "shell", Arguments: `{"command":"` + longOutputCommand() + `"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Truncated || result.OutputID == "" {
		t.Fatalf("result %d bytes, truncated %v, id %q", len(result.Output), result.Truncated, result.OutputID)
	}
	full := a.outputText(result.OutputID)
	if len(full) <= len(result.Output) {
		t.Errorf("kept %d bytes, the preview is %d", len(full), len(result.Output))
	}
	if !strings.Contains(result.Output, "full output kept") {
		t.Errorf("preview %q", result.Output)
	}
}

// longOutputCommand prints more than a tool result keeps inline.
func longOutputCommand() string {
	if runtime.GOOS == "windows" {
		return `for /L %i in (1,1,3000) do @echo 0123456789012345678901234567890123456789`
	}
	return `awk 'BEGIN { for (i = 0; i < 3000; i++) print "0123456789012345678901234567890123456789" }'`
}
