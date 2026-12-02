package app

import (
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"

	"github.com/egoist/mygo/ui"
)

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
