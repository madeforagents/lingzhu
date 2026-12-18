package viewmodel

import (
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/locales"
)

// Search matches titles and message text, newest first, without needing an App.
func TestSearchResults(t *testing.T) {
	text := locales.In("en")
	now := time.Now()
	older := &agent.Conversation{ID: 1, Title: "alpha", UpdatedAt: now.Add(-time.Hour)}
	newer := &agent.Conversation{ID: 2, Title: "beta", UpdatedAt: now}
	newer.Messages = []*agent.Message{{Text: "an alpha note"}}

	got := SearchResults([]*agent.Conversation{older, newer}, "alpha", text)
	if len(got) != 2 || got[0].ID != 2 || got[1].ID != 1 {
		t.Fatalf("results %+v", got)
	}
	if got := SearchResults([]*agent.Conversation{older, newer}, "missing", text); len(got) != 0 {
		t.Errorf("found %+v", got)
	}
}

// Relative time reads against the given clock, not the process clock.
func TestRelativeTime(t *testing.T) {
	text := locales.In("en")
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		at   time.Time
		want string
	}{
		{time.Time{}, ""},
		{now.Add(-30 * time.Second), text.TimeJustNow()},
		{now.Add(-5 * time.Minute), text.TimeMinutesAgo(5)},
		{now.Add(-3 * time.Hour), text.TimeHoursAgo(3)},
		{now.Add(-2 * 24 * time.Hour), text.TimeDaysAgo(2)},
		{now.Add(-8 * 24 * time.Hour), "2026-11-23"},
	}
	for _, c := range cases {
		if got := RelativeTime(c.at, now, text); got != c.want {
			t.Errorf("at %v: %q, want %q", c.at, got, c.want)
		}
	}
}

// A run of calls and thoughts becomes one activity row, and a user turn follows a reply.
func TestRowsGroupActivity(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "go", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartReasoning, Text: "plan", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
			{Type: agent.PartText, Text: "done", Status: agent.PartDone},
		}},
	}}
	rows := rowsOf(conv, false)
	if len(rows) != 4 {
		t.Fatalf("rows %+v", rows)
	}
	if rows[0].Kind != RowMessage || rows[1].Kind != RowActivity || rows[2].Kind != RowText || rows[3].Kind != RowTail {
		t.Errorf("kinds %d/%d/%d/%d", rows[0].Kind, rows[1].Kind, rows[2].Kind, rows[3].Kind)
	}
	if len(rows[1].Parts) != 2 {
		t.Errorf("activity parts %d", len(rows[1].Parts))
	}
	if Text(rows[2]) != "done" {
		t.Errorf("text row %q", Text(rows[2]))
	}
	if !rows[3].Tail.Copy || rows[3].Tail.Part == nil || rows[3].Tail.Part.Text != "done" {
		t.Errorf("tail %+v", rows[3].Tail)
	}
}

// A reply's last text carries its copy control in the turn's tail, not the text a call follows.
func TestCopyFooterPosition(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "question", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartText, Text: "first", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
			{Type: agent.PartText, Text: "second", Status: agent.PartDone},
		}},
	}}
	marked := 0
	for _, row := range rowsOf(conv, false) {
		if row.Kind != RowTail || !row.Tail.Copy {
			continue
		}
		marked++
		if row.Tail.Part == nil || row.Tail.Part.Text != "second" {
			t.Errorf("the copy control copies %+v", row.Tail.Part)
		}
	}
	if marked != 1 {
		t.Errorf("%d tails carry a copy control, want 1", marked)
	}
}

// The text before a call keeps no copy footer: the call's gap separates it.
func TestNoFooterBeforeCall(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "go", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartText, Text: "checking", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
		}},
	}}
	for _, row := range rowsOf(conv, false) {
		if row.Kind == RowTail && row.Tail.Copy {
			t.Error("a turn ending on a call kept a copy footer")
		}
	}
}

// A turn ending on a call shows no footer before the next user message.
func TestNoFooterBeforeCallThenUser(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "go", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartText, Text: "checking", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
		}},
		{ID: 3, Role: agent.RoleUser, Text: "next", Done: true},
		{ID: 4, Role: agent.RoleAssistant, Text: "answer", Done: true},
	}}
	tails := 0
	for _, row := range rowsOf(conv, false) {
		if row.Kind != RowTail {
			continue
		}
		tails++
		if !row.Tail.Copy || row.Tail.Message == nil || row.Tail.Message.Text != "answer" {
			t.Errorf("tail of the answer %+v", row.Tail)
		}
	}
	if tails != 1 {
		t.Errorf("%d tails, want 1", tails)
	}
}

// A turn ending on text keeps its copy control in the tail before the next user message.
func TestCopyBeforeNextUser(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "go", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "answer", Done: true},
		{ID: 3, Role: agent.RoleUser, Text: "next", Done: true},
		{ID: 4, Role: agent.RoleAssistant, Text: "later", Done: true},
	}}
	marked := 0
	for _, row := range rowsOf(conv, false) {
		if row.Kind != RowTail || !row.Tail.Copy {
			continue
		}
		marked++
		if row.Tail.Message == nil || row.Tail.Message.Text != "answer" && row.Tail.Message.Text != "later" {
			t.Errorf("the copy tail %+v", row.Tail)
		}
	}
	if marked != 2 {
		t.Errorf("%d copy tails, want 2", marked)
	}
}

// Only the text the turn ends on carries the tail's copy control.
func TestFooterOnlyOnLastText(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "go", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartText, Text: "first", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
			{Type: agent.PartText, Text: "second", Status: agent.PartDone},
		}},
	}}
	footer := 0
	for _, row := range rowsOf(conv, false) {
		if row.Kind != RowTail || !row.Tail.Copy {
			continue
		}
		footer++
		if row.Tail.Part == nil || row.Tail.Part.Text != "second" {
			t.Errorf("the copy tail copies %+v, want second", row.Tail.Part)
		}
	}
	if footer != 1 {
		t.Errorf("%d copy tails, want 1", footer)
	}
}

// The separate style lists reads and file changes on rows of their own.
func TestRowsTimelineSeparate(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b"},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "edit", Input: `{"path":"main.go"}`, Diff: "--- main.go\n+++ main.go\n+one"},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "shell", Input: `{"command":"go test"}`, Output: "ok"},
		},
	}}}
	rows := rowsOf(conv, true)
	want := []ActivityKind{ActivityRead, ActivityFile, ActivityContext}
	if len(rows) != len(want) {
		t.Fatalf("%d rows, want %d", len(rows), len(want))
	}
	for i, kind := range want {
		if rows[i].Kind != RowActivity || rows[i].Activity != kind {
			t.Errorf("row %d is %d/%d, want activity/%d", i, rows[i].Kind, rows[i].Activity, kind)
		}
	}
}

// The last thought folds into the run of calls before the answer.
func TestRowsFinalThoughtFolds(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{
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
	}}
	rows := rowsOf(conv, false)
	folded := false
	for _, row := range rows {
		if row.Kind == RowActivity && len(row.Parts) == 1 && row.Parts[0].Part.Type == agent.PartReasoning {
			t.Errorf("thought %q stands alone", row.Parts[0].Part.Text)
		}
		for _, part := range row.Parts {
			if part.Message.ID == 3 && part.Part.Text == "plan three" {
				folded = true
			}
		}
	}
	if !folded {
		t.Error("the answer's thought is not in the run")
	}
}

// An empty thought draws nothing and does not split a run of calls.
func TestEmptyReasoningHidden(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartReasoning, Text: "  ", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
			{Type: agent.PartReasoning, Text: "\n", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b"},
		},
	}}}
	rows := rowsOf(conv, false)
	if len(rows) != 1 || rows[0].Kind != RowActivity || len(rows[0].Parts) != 2 {
		t.Fatalf("rows %+v", rows)
	}
}

// An empty finished reply draws no row, so it cannot leave a gap.
func TestEmptyReplyHidden(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{{ID: 1, Role: agent.RoleAssistant, Done: true}}}
	if rows := rowsOf(conv, false); len(rows) != 0 {
		t.Fatalf("%d rows for an empty reply: %+v", len(rows), rows)
	}
}

// A turn's tail stays the last row while the reply streams and seals its copy once done.
func TestLastRowGapFollowsTheTurn(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "go", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "answer", Done: false},
	}}
	rows := rowsOf(conv, false)
	last := rows[len(rows)-1]
	if last.Kind != RowTail || !last.Tail.Last || last.Tail.Copy {
		t.Fatalf("streaming tail %+v", last)
	}
	conv.Messages[1].Done = true
	rows = rowsOf(conv, false)
	last = rows[len(rows)-1]
	if last.Kind != RowTail || !last.Tail.Last || !last.Tail.Copy || last.Tail.Message == nil || last.Tail.Message.Text != "answer" {
		t.Errorf("sealed tail %+v", last)
	}
}

// A model error follows the existing content without changing text or activity keys.
func TestErrorRowKeepsContentIdentity(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{{
		ID: 2, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: agent.PartText, Text: "checking", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
		},
	}}}
	before := rowsOf(conv, false)
	conv.Messages[0].Err = "failed"
	after := rowsOf(conv, false)
	if len(after) != 4 || after[2].Kind != RowError || after[3].Kind != RowTail {
		t.Fatalf("rows after error %+v", after)
	}
	for i := range 2 {
		if before[i].Key != after[i].Key {
			t.Errorf("row %d key changed from %v to %v", i, before[i].Key, after[i].Key)
		}
	}
}

// A failed reply that ends on text keeps its copy control before the error row.
func TestErrorRowKeepsCopyFooter(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{{
		ID: 2, Role: agent.RoleAssistant, Done: true, Err: "failed",
		Parts: []agent.Part{{Type: agent.PartText, Text: "partial", Status: agent.PartDone}},
	}}}
	rows := rowsOf(conv, false)
	if len(rows) != 3 || rows[1].Kind != RowError || rows[2].Kind != RowTail || !rows[2].Tail.Copy || rows[2].Tail.Part == nil || rows[2].Tail.Part.Text != "partial" {
		t.Fatalf("rows %+v", rows)
	}
}

// rowsOf projects conv through a fresh incremental projection.
func rowsOf(conv *agent.Conversation, separate bool) []Row {
	var p Projection
	rows, _, _ := p.Update(conv, separate)
	return rows
}

// Every part status participates in the projection layout, including tool failures that split separate groups.
func TestProjectionTracksToolStatus(t *testing.T) {
	conv := &agent.Conversation{Messages: []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant,
		Parts: []agent.Part{{Type: agent.PartTool, Status: agent.PartRunning, Tool: "read"}},
	}}}
	var p Projection
	rows, _, structural := p.Update(conv, true)
	if !structural || len(rows) == 0 {
		t.Fatalf("initial update: rows %d structural %v", len(rows), structural)
	}
	conv.Messages[0].Parts[0].Status = agent.PartError
	if _, _, structural = p.Update(conv, true); !structural {
		t.Error("tool status did not rebuild the projection")
	}
	conv.Messages[0].Parts[0].Tool = "edit"
	if _, _, structural = p.Update(conv, true); !structural {
		t.Error("tool name did not rebuild the projection")
	}
}

// A tool's trailing line break does not draw a blank line under its output.
func TestTrimToolText(t *testing.T) {
	if got := TrimToolText("1: a\n2: b\n"); got != "1: a\n2: b" {
		t.Errorf("trimmed %q", got)
	}
	if got := TrimToolText("a\r\nb\r\n"); got != "a\nb" {
		t.Errorf("trimmed %q", got)
	}
	if got := TrimToolText("a\n\nb\n"); got != "a\n\nb" {
		t.Errorf("trimmed %q", got)
	}
}
