package app

import (
	"math"
	"testing"
	"time"

	"lingzhu/internal/agent"
	"lingzhu/internal/present"
	"lingzhu/internal/views"

	"github.com/egoist/mygo/ui"
)

// A reply keeps one rhythm: prose, its activity line, and the next prose sit the same distance apart.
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
	if math.Abs(float64(tool.H-28)) > 0.5 {
		t.Errorf("the activity line's hit area is %.1f, want 28", tool.H)
	}
	beforeTool := tool.Y + views.ChatRowPad - (text.Y + text.H)
	afterTool := next.Y - (tool.Y + tool.H - views.ChatRowPad)
	if math.Abs(float64(beforeTool-present.GapBlock)) > 1 || math.Abs(float64(afterTool-present.GapBlock)) > 1 {
		t.Errorf("gaps around the activity line: before %.1f, after %.1f, want %.1f", beforeTool, afterTool, present.GapBlock)
	}
	if gap := text.Y - (user.Y + user.H); math.Abs(float64(gap-present.GapBlock)) > 1 {
		t.Errorf("gap below the user's message %.1f, want %.1f", gap, present.GapBlock)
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
	if tt.HasText(a.text.ReasoningDone()) {
		t.Errorf("empty thought shows in %q", tt.Texts())
	}
}

// A read result is drawn without the empty line its trailing newline would add.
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
	if got := present.TrimToolText("1: a\n2: b\n"); got != "1: a\n2: b" {
		t.Errorf("trimmed %q", got)
	}
	if got := present.TrimToolText("a\r\nb\r\n"); got != "a\nb" {
		t.Errorf("trimmed %q", got)
	}
	if got := present.TrimToolText("a\n\nb\n"); got != "a\n\nb" {
		t.Errorf("trimmed %q", got)
	}
}
