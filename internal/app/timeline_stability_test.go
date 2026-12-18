package app

import (
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Toggling a tool group while reading older history keeps the pressed header where it is.
func TestToolGroupHoldKeepsHeader(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	for i := range 12 {
		conv.Messages = append(conv.Messages,
			&agent.Message{ID: uint64(i*2 + 1), Role: agent.RoleUser, Text: "question", Done: true},
			&agent.Message{ID: uint64(i*2 + 2), Role: agent.RoleAssistant, Text: "answer", Done: true},
		)
	}
	conv.Messages = append(conv.Messages,
		&agent.Message{ID: 100, Role: agent.RoleUser, Text: "ANCHOR", Done: true},
		&agent.Message{ID: 101, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
		}},
	)
	for i := range 12 {
		conv.Messages = append(conv.Messages,
			&agent.Message{ID: uint64(200 + i*2), Role: agent.RoleUser, Text: "later question", Done: true},
			&agent.Message{ID: uint64(201 + i*2), Role: agent.RoleAssistant, Text: "later answer", Done: true},
		)
	}
	rows := a.rowsFor(conv)
	activity := -1
	label := ""
	for i, row := range rows {
		if row.Kind == viewmodel.RowActivity {
			activity = i
			label = viewmodel.ToolGroupLabel(row.Parts, a.text)
		}
	}
	if activity < 0 || label == "" {
		t.Fatalf("no activity row in %+v", rows)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	list := a.view.chatList
	list.ScrollTo(activity, s.Start)
	tt.Frame()
	before, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no group %q in %q", label, tt.Texts())
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	after, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no group %q after opening in %q", label, tt.Texts())
	}
	if delta := after.Y - before.Y; delta > 1 || delta < -1 {
		t.Errorf("the group header moved %.1f when opened", delta)
	}
}

// A call coming after the last text takes the room the timeline kept for it, so the text above does not move.
func TestToolCallKeepsTheTimeline(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	for i := range 12 {
		conv.Messages = append(conv.Messages,
			&agent.Message{ID: uint64(i*2 + 1), Role: agent.RoleUser, Text: "问题", Done: true},
			&agent.Message{ID: uint64(i*2 + 2), Role: agent.RoleAssistant, Text: "回答", Done: true},
		)
	}
	conv.Messages = append(conv.Messages, &agent.Message{ID: 100, Role: agent.RoleUser, Text: "ANCHOR", Done: true})
	reply := &agent.Message{ID: 101, Role: agent.RoleAssistant, Parts: []agent.Part{
		{Type: agent.PartText, Text: "先看看。", Status: agent.PartStreaming},
	}}
	conv.Messages = append(conv.Messages, reply)

	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	before, ok := tt.Find("ANCHOR")
	if !ok {
		t.Fatalf("no anchor in %q", tt.Texts())
	}
	reply.Parts[0].Status = agent.PartDone
	reply.Parts = append(reply.Parts, agent.Part{
		Type: agent.PartTool, Status: agent.PartRunning, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`,
	})
	a.touch()
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	after, ok := tt.Find("ANCHOR")
	if !ok {
		t.Fatalf("no anchor after the call in %q", tt.Texts())
	}
	if delta := after.Y - before.Y; delta > 0.5 || delta < -0.5 {
		t.Errorf("the timeline moved %.2f when the call came", delta)
	}
}

// A call after earlier text keeps the prose gap, even when more text follows later in the turn.
func TestCallAfterEarlierTextKeepsItsGap(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "go", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartText, Text: "first", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
		}},
		{ID: 3, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartText, Text: "second", Status: agent.PartDone},
		}},
	}
	label := ""
	for _, row := range a.rowsFor(conv) {
		if row.Kind == viewmodel.RowActivity {
			label = viewmodel.ToolGroupLabel(row.Parts, a.text)
		}
	}
	if label == "" {
		t.Fatalf("no call summary in %d rows", len(a.rowsFor(conv)))
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	first, ok := tt.Find("first")
	if !ok {
		t.Fatalf("no earlier text in %q", tt.Texts())
	}
	summary, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no %q in %q", label, tt.Texts())
	}
	if gap := summary.Y - (first.Y + first.H); gap < 12 {
		t.Errorf("the call summary starts %.1f below the earlier text", gap)
	}
}

// A reply that failed after a call still draws its text, the call, and the error.
func TestErrorAfterCallKeepsParts(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "go", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Err: agent.ErrToolLimit, Parts: []agent.Part{
			{Type: agent.PartText, Text: "checking", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	group := a.text.ToolGroupRead() + " " + a.text.ToolGroupFilesOne(1)
	for _, want := range []string{"checking", group, a.text.ToolLimit()} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
}

// A call before the next turn keeps its gap too, rather than borrowing the turn above it.
func TestCallBeforeNextTurnKeepsItsGap(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "go", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartText, Text: "first", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
		}},
		{ID: 3, Role: agent.RoleUser, Text: "next", Done: true},
		{ID: 4, Role: agent.RoleAssistant, Text: "answer", Done: true},
	}
	label := ""
	for _, row := range a.rowsFor(conv) {
		if row.Kind == viewmodel.RowActivity {
			label = viewmodel.ToolGroupLabel(row.Parts, a.text)
		}
	}
	if label == "" {
		t.Fatalf("no call summary in %d rows", len(a.rowsFor(conv)))
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	first, ok := tt.Find("first")
	if !ok {
		t.Fatalf("no earlier text in %q", tt.Texts())
	}
	summary, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no %q in %q", label, tt.Texts())
	}
	if gap := summary.Y - (first.Y + first.H); gap < 12 {
		t.Errorf("the call summary starts %.1f below the earlier text", gap)
	}
}

// The assistant's first row keeps the turn gap below the user's message.
func TestAssistantStartsBelowTheUser(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "ANCHOR", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Parts: []agent.Part{
			{Type: agent.PartReasoning, Text: "想想", Status: agent.PartRunning},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	user, ok := tt.Find("ANCHOR")
	if !ok {
		t.Fatalf("no user message in %q", tt.Texts())
	}
	reply, ok := tt.Find(a.text.ReasoningDone())
	if !ok {
		t.Fatalf("no assistant row in %q", tt.Texts())
	}
	if gap := reply.Y - (user.Y + user.H); gap < 12 {
		t.Errorf("the assistant starts %.1f below the user message", gap)
	}
}

// A call's summary stays put while the next reply waits and begins, so the text after it is what moves the list.
func TestToolSummaryKeepsTheTimeline(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	for i := range 12 {
		conv.Messages = append(conv.Messages,
			&agent.Message{ID: uint64(i*2 + 1), Role: agent.RoleUser, Text: "问题", Done: true},
			&agent.Message{ID: uint64(i*2 + 2), Role: agent.RoleAssistant, Text: "回答", Done: true},
		)
	}
	conv.Messages = append(conv.Messages, &agent.Message{ID: 100, Role: agent.RoleUser, Text: "ANCHOR", Done: true})
	reply := &agent.Message{ID: 101, Role: agent.RoleAssistant, Done: false, Parts: []agent.Part{
		{Type: agent.PartText, Text: "先看看。", Status: agent.PartDone},
		{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
	}}
	conv.Messages = append(conv.Messages, reply)
	label := ""
	for _, row := range a.rowsFor(conv) {
		if row.Kind == viewmodel.RowActivity && len(row.Parts) > 0 && row.Parts[0].Part.Type == agent.PartTool {
			label = viewmodel.ToolGroupLabel(row.Parts, a.text)
		}
	}
	if label == "" {
		t.Fatalf("no call summary in %d rows", len(a.rowsFor(conv)))
	}

	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	before, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no %q in %q", label, tt.Texts())
	}
	beforeText, ok := tt.Find("先看看。")
	if !ok {
		t.Fatalf("no text before the call in %q", tt.Texts())
	}
	if gap := before.Y - (beforeText.Y + beforeText.H); gap < 12 {
		t.Errorf("the call summary starts %.1f below the text", gap)
	}
	at := func(name string) {
		tt.Frame()
		for _, probe := range []struct {
			what   string
			text   string
			before ui.Rect
		}{
			{"summary", label, before},
			{"text", "先看看。", beforeText},
		} {
			box, ok := tt.Find(probe.text)
			if !ok {
				t.Fatalf("no %q after %s in %q", probe.text, name, tt.Texts())
			}
			if delta := box.Y - probe.before.Y; delta > 0.5 || delta < -0.5 {
				t.Errorf("the %s moved %.2f when %s", probe.what, delta, name)
			}
		}
	}

	next := &agent.Message{ID: 102, Role: agent.RoleAssistant}
	conv.Messages = append(conv.Messages, next)
	at("the next reply waited")
	next.Parts = []agent.Part{{Type: agent.PartReasoning, Text: "再想想", Status: agent.PartStreaming}}
	at("the next reply began")
}

// The working status coming and going keeps the lane, so the reply above it does not move.
func TestWorkingStatusKeepsTheTimeline(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	for i := range 12 {
		conv.Messages = append(conv.Messages,
			&agent.Message{ID: uint64(i*2 + 1), Role: agent.RoleUser, Text: "问题", Done: true},
			&agent.Message{ID: uint64(i*2 + 2), Role: agent.RoleAssistant, Text: "回答", Done: true},
		)
	}
	conv.Messages = append(conv.Messages, &agent.Message{ID: 100, Role: agent.RoleUser, Text: "ANCHOR", Done: true})
	reply := &agent.Message{ID: 101, Role: agent.RoleAssistant, Parts: []agent.Part{
		{Type: agent.PartText, Text: "答案", Status: agent.PartStreaming},
		{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
	}}
	conv.Messages = append(conv.Messages, reply)

	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	before, ok := tt.Find("ANCHOR")
	if !ok {
		t.Fatalf("no anchor in %q", tt.Texts())
	}

	reply.Parts[0].Status = agent.PartDone
	reply.Done = true
	a.touch()
	tt.Frame()
	after, ok := tt.Find("ANCHOR")
	if !ok {
		t.Fatalf("no anchor after the reply in %q", tt.Texts())
	}
	if delta := after.Y - before.Y; delta > 0.5 || delta < -0.5 {
		t.Errorf("the timeline moved %.2f when the reply ended", delta)
	}
}

// The first call after a message takes the room kept below it, so the message does not move.
func TestFirstCallKeepsTheTimeline(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	for i := range 12 {
		conv.Messages = append(conv.Messages,
			&agent.Message{ID: uint64(i*2 + 1), Role: agent.RoleUser, Text: "问题", Done: true},
			&agent.Message{ID: uint64(i*2 + 2), Role: agent.RoleAssistant, Text: "回答", Done: true},
		)
	}
	conv.Messages = append(conv.Messages, &agent.Message{ID: 100, Role: agent.RoleUser, Text: "ANCHOR", Done: true})
	reply := &agent.Message{ID: 101, Role: agent.RoleAssistant}
	conv.Messages = append(conv.Messages, reply)

	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	before, ok := tt.Find("ANCHOR")
	if !ok {
		t.Fatalf("no anchor in %q", tt.Texts())
	}
	reply.Parts = []agent.Part{{Type: agent.PartReasoning, Text: "想想", Status: agent.PartStreaming}}
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	after, ok := tt.Find("ANCHOR")
	if !ok {
		t.Fatalf("no anchor after the call in %q", tt.Texts())
	}
	if delta := after.Y - before.Y; delta > 0.5 || delta < -0.5 {
		t.Errorf("the timeline moved %.2f when the call came", delta)
	}
}
