package app

import (
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo/ui"
)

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

// A closed group whose thought still streams leaves the thinking status to the header.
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
	if !tt.HasText("读取 2 个文件") || !tt.HasText(a.text.Thinking()) {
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
