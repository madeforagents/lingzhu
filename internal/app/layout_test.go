package app

import (
	"math"
	"testing"
	"time"

	"lingzhu/internal/agent"

	"github.com/egoist/mygo/ui"
)

// A tool row sits as far below its text as the next message sits below the
// tool row.
func TestTimelineGapsConsistent(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "USER", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "TEXT-A", Done: true, Parts: []agent.Part{
			{Type: agent.PartText, Text: "TEXT-A", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
		}},
		{ID: 3, Role: agent.RoleAssistant, Text: "TEXT-B", Done: true, Parts: []agent.Part{
			{Type: agent.PartText, Text: "TEXT-B", Status: agent.PartDone},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	user, ok := tt.Find("USER")
	if !ok {
		t.Fatal("no user message")
	}
	text, ok := tt.Find("TEXT-A")
	if !ok {
		t.Fatal("no first text")
	}
	tool, ok := tt.Find("读取 1 个文件")
	if !ok {
		t.Fatal("no tool row")
	}
	next, ok := tt.Find("TEXT-B")
	if !ok {
		t.Fatal("no next text")
	}
	beforeTool := tool.Y - (text.Y + text.H)
	afterTool := next.Y - (tool.Y + tool.H)
	if math.Abs(float64(beforeTool-afterTool)) > 1 {
		t.Errorf("gaps around tool row: before %.1f, after %.1f", beforeTool, afterTool)
	}
	if gap := text.Y - (user.Y + user.H); math.Abs(float64(gap-beforeTool)) > 1 {
		t.Errorf("gap before message %.1f, around tool row %.1f", gap, beforeTool)
	}
}

// An empty finished thought draws no row.
func TestEmptyReasoningHidden(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "go", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartReasoning, Text: "  ", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c2", Tool: "read", Input: `{"path":"b.go"}`, Output: "y"},
		}},
		{ID: 3, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartReasoning, Text: "\n", Status: agent.PartDone},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	label := a.text.ToolGroupRead() + " " + a.text.ToolGroupFilesOther(2)
	if !tt.HasText(label) {
		t.Fatalf("no tool group %q in %q", label, tt.Texts())
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if tt.HasText(a.text.ReasoningDone()) || tt.HasText(a.text.ReasoningThinking()) {
		t.Errorf("empty thought shows in %q", tt.Texts())
	}
}

// A read result is drawn without the empty line its trailing newline would
// add.
func TestReadOutputTrailingLine(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "read it", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "1: a\n2: b\n"},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if err := tt.Click("读取 1 个文件"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("读取 a.go"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("1: a\n2: b"); !ok {
		t.Errorf("read output keeps a trailing line: %q", tt.Texts())
	}
}

// A tool's trailing line break does not draw a blank line under its output.
func TestTrimToolText(t *testing.T) {
	if got := trimToolText("1: a\n2: b\n"); got != "1: a\n2: b" {
		t.Errorf("trimmed %q", got)
	}
	if got := trimToolText("a\r\nb\r\n"); got != "a\nb" {
		t.Errorf("trimmed %q", got)
	}
	if got := trimToolText("a\n\nb\n"); got != "a\n\nb" {
		t.Errorf("trimmed %q", got)
	}
}
