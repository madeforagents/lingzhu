package app

import (
	"testing"

	"lingzhu/internal/agent"

	"github.com/egoist/mygo/ui"
)

// A thought in the step that writes the answer belongs to the run of calls
// before it: the timeline groups parts in order, not whole messages.
func TestFinalThoughtFoldsIntoActivity(t *testing.T) {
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
		{ID: 3, Role: agent.RoleAssistant, Done: true, Text: "done", Parts: []agent.Part{
			{Type: agent.PartReasoning, Text: "plan three", Status: agent.PartDone},
			{Type: agent.PartText, Text: "done", Status: agent.PartDone},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("读取 2 个文件") {
		t.Fatalf("no group in %q", tt.Texts())
	}
	if !tt.HasText("done") {
		t.Errorf("no answer in %q", tt.Texts())
	}
	if tt.HasText("思考过程") {
		t.Fatalf("the last thought stands outside the group: %q", tt.Texts())
	}

	// The projection holds the answer's thought in the same run as the
	// calls, and its text on a row of its own.
	rows := a.view.rows[conv.ID].rows
	var group *chatRow
	for i := range rows {
		if rows[i].kind == chatRowActivity && len(rows[i].parts) > 1 {
			group = &rows[i]
		}
		if rows[i].kind == chatRowActivity && len(rows[i].parts) == 1 && rows[i].parts[0].part.Type == agent.PartReasoning {
			t.Errorf("thought %q stands alone", rows[i].parts[0].part.Text)
		}
	}
	if group == nil {
		t.Fatal("no run of activity")
	}
	folded := false
	for _, part := range group.parts {
		if part.message.ID == 3 && part.part.Type == agent.PartReasoning && part.part.Text == "plan three" {
			folded = true
		}
	}
	if !folded {
		t.Errorf("the answer's thought is not in the run: %+v", group.parts)
	}

	if err := tt.Click("读取 2 个文件"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("思考过程") {
		t.Errorf("the run lists no thought in %q", tt.Texts())
	}
	if !tt.HasText("done") {
		t.Errorf("the answer left the timeline in %q", tt.Texts())
	}
}

// A thought that starts after a run of calls joins the run, and the group
// says it is thinking until the answer begins.
func TestStreamingFinalThoughtJoinsGroup(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartReasoning, Text: "plan one", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
		}},
		{ID: 2, Role: agent.RoleAssistant, Parts: []agent.Part{
			{Type: agent.PartReasoning, Text: "plan two", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b"},
			{Type: agent.PartReasoning, Text: "the last plan", Status: agent.PartStreaming},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("读取 2 个文件") || !tt.HasText(a.text.ReasoningThinking()) {
		t.Fatalf("no thinking group in %q", tt.Texts())
	}
	if tt.HasText("思考过程") {
		t.Fatalf("the last thought stands outside the group: %q", tt.Texts())
	}
	if !activityHolds(a, conv, "the last plan") {
		t.Fatal("the streaming thought is not in the run")
	}

	// The answer begins, so the thought settles and the text follows.
	conv.Messages[1].Parts[2].Status = agent.PartDone
	conv.Messages[1].Parts = append(conv.Messages[1].Parts, agent.Part{Type: agent.PartText, Text: "answer", Status: agent.PartDone})
	conv.Messages[1].Text, conv.Messages[1].Done = "answer", true
	tt.Frame()
	if !tt.HasText("answer") {
		t.Fatalf("no answer in %q", tt.Texts())
	}
	if tt.HasText(a.text.ReasoningThinking()) {
		t.Errorf("the group still says it is thinking in %q", tt.Texts())
	}
	if !activityHolds(a, conv, "the last plan") {
		t.Error("the settled thought left the run")
	}
}

// activityHolds reports whether the conversation's run of activity keeps a
// reasoning part with this text.
func activityHolds(a *App, conv *agent.Conversation, text string) bool {
	for _, row := range a.rowsFor(conv) {
		if row.kind != chatRowActivity || len(row.parts) < 2 {
			continue
		}
		for _, part := range row.parts {
			if part.part.Type == agent.PartReasoning && part.part.Text == text {
				return true
			}
		}
	}
	return false
}

// A thought folds into a call even when it is the only call, as opencode's
// default timeline groups thoughts with the calls beside them.
func TestThoughtFoldsIntoOneCall(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartReasoning, Text: "check the file", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
		}},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Text: "done", Parts: []agent.Part{
			{Type: agent.PartText, Text: "done", Status: agent.PartDone},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("读取 1 个文件") {
		t.Fatalf("no group around the only call in %q", tt.Texts())
	}
	for _, hidden := range []string{"a.go", "check the file"} {
		if tt.HasText(hidden) {
			t.Fatalf("%q shows while the group is closed: %q", hidden, tt.Texts())
		}
	}
	if err := tt.Click("读取 1 个文件"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"a.go", a.text.ReasoningDone()} {
		if !tt.HasText(want) {
			t.Errorf("no %q after opening in %q", want, tt.Texts())
		}
	}
}

// Thoughts one after another read as one row, opening to each of them, as
// opencode's timeline shows a run of thoughts.
func TestThoughtRunReadsAsOne(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartReasoning, Text: "first plan", Status: agent.PartDone},
		}},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartReasoning, Text: "second plan", Status: agent.PartDone},
		}},
		{ID: 3, Role: agent.RoleAssistant, Done: true, Text: "answer", Parts: []agent.Part{
			{Type: agent.PartText, Text: "answer", Status: agent.PartDone},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.ReasoningDone()) {
		t.Fatalf("no thought row in %q", tt.Texts())
	}
	if err := tt.Click(a.text.ReasoningDone()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"first plan", "second plan"} {
		if !tt.HasText(want) {
			t.Errorf("no %q inside the thought row in %q", want, tt.Texts())
		}
	}
	if !tt.HasText("answer") {
		t.Errorf("no answer in %q", tt.Texts())
	}
}

// The separate style lists reads and file changes on rows of their own,
// named by the files they touched.
func TestTimelineSeparateRows(t *testing.T) {
	a := New()
	a.timelineStyle = timelineSeparate
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b"},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "edit", Input: `{"path":"main.go"}`, Diff: "--- main.go\n+++ main.go\n+one"},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "shell", Input: `{"command":"go test"}`, Output: "ok"},
		},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	for _, want := range []string{"读取 a.go, b.go", "编辑 main.go", "运行 1 个命令"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	rows := a.rowsFor(conv)
	wantKinds := []activityKind{activityRead, activityFile, activityContext}
	if len(rows) != len(wantKinds) {
		t.Fatalf("%d rows, want %d", len(rows), len(wantKinds))
	}
	for i, kind := range wantKinds {
		if rows[i].kind != chatRowActivity || rows[i].activity != kind {
			t.Errorf("row %d is %d/%d, want activity/%d", i, rows[i].kind, rows[i].activity, kind)
		}
	}
	if err := tt.Click("读取 a.go, b.go"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"a.go", "b.go"} {
		if !tt.HasText(want) {
			t.Errorf("no %q after opening in %q", want, tt.Texts())
		}
	}
}

// In the separate style a failed call stands on a row of its own, apart from
// the run that worked.
func TestTimelineSeparateFailure(t *testing.T) {
	a := New()
	a.timelineStyle = timelineSeparate
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
			{Type: agent.PartTool, Status: agent.PartError, Tool: "read", Input: `{"path":"b.go"}`, Error: "file not found"},
		},
	}}
	rows := a.rowsFor(conv)
	if len(rows) != 2 {
		t.Fatalf("%d rows, want 2", len(rows))
	}
	if rows[0].activity != activityRead || rows[1].activity != activityContext {
		t.Errorf("row kinds %d/%d", rows[0].activity, rows[1].activity)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("读取 a.go") {
		t.Errorf("no read row in %q", tt.Texts())
	}
	if !tt.HasText(a.text.ToolFailed()) {
		t.Errorf("no failure row in %q", tt.Texts())
	}
}

// The timeline style survives a reopen.
func TestTimelineStylePersists(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	a.setTimelineStyle(timelineSeparate)
	if err := a.store.Close(); err != nil {
		t.Fatal(err)
	}
	a.store = nil

	b := New()
	b.dataDir = a.dataDir
	if err := b.openStore(); err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	b.loadTimelineStyle()
	if b.timelineStyle != timelineSeparate {
		t.Errorf("timeline style %q after reopen", b.timelineStyle)
	}
}
