package viewmodel

import (
	"testing"

	"lingzhu/internal/assistant/agent"
)

// A streamed text change updates the message view in place without rebuilding rows or waking other messages.
func TestProjectionStreamsTextInPlace(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "question", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartText, Text: "first", Status: agent.PartDone},
		}},
		{ID: 3, Role: agent.RoleAssistant, Parts: []agent.Part{
			{Type: agent.PartText, Text: "hel", Status: agent.PartStreaming},
		}},
	}}
	var p Projection
	rows, _, structural := p.Update(conv, false)
	if !structural || len(rows) != 4 {
		t.Fatalf("first update: rows %d structural %v", len(rows), structural)
	}
	firstView := rows[1].Message
	streamView := rows[2].Parts[0].Message
	streamPart := rows[2].Parts[0].Part
	firstPart := rows[1].Parts[0].Part
	rowPtr := &rows[0]

	conv.Messages[2].Parts[0].Text = "hello"
	rows, changed, structural := p.Update(conv, false)
	if structural || len(changed) != 1 || changed[0] != 3 {
		t.Fatalf("text update: changed %v structural %v", changed, structural)
	}
	if &rows[0] != rowPtr {
		t.Error("rows were rebuilt for a text change")
	}
	if rows[1].Message != firstView || rows[2].Parts[0].Message != streamView {
		t.Error("message views were replaced")
	}
	if rows[1].Parts[0].Part != firstPart || rows[2].Parts[0].Part != streamPart {
		t.Error("part pointers were replaced")
	}
	if streamPart.Text != "hello" || streamView.Parts[0].Text != "hello" {
		t.Errorf("streamed text %q / %q", streamPart.Text, streamView.Parts[0].Text)
	}
}

// A part status or shape change rebuilds the layout, keeps unchanged message views, and reports the changed message.
func TestProjectionRebuildsOnShapeChange(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "question", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Parts: []agent.Part{
			{Type: agent.PartText, Text: "answer", Status: agent.PartStreaming},
		}},
	}}
	var p Projection
	rows, _, _ := p.Update(conv, false)
	userView := rows[0].Message
	before := &rows[0]

	conv.Messages[1].Parts[0].Status = agent.PartDone
	conv.Messages[1].Done = true
	rows, changed, structural := p.Update(conv, false)
	if !structural || len(changed) != 1 || changed[0] != 2 {
		t.Fatalf("status update: changed %v structural %v", changed, structural)
	}
	if &rows[0] == before {
		t.Error("rows were not rebuilt after a shape change")
	}
	if rows[0].Message != userView {
		t.Error("unchanged message view was replaced")
	}
	if rows[1].Parts[0].Part.Status != agent.PartDone {
		t.Errorf("part status %q", rows[1].Parts[0].Part.Status)
	}

	conv.Messages[1].Parts = append(conv.Messages[1].Parts, agent.Part{
		Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a",
	})
	rows, changed, structural = p.Update(conv, false)
	if !structural || len(changed) != 1 || changed[0] != 2 {
		t.Fatalf("part append: changed %v structural %v", changed, structural)
	}
	if len(rows) != 4 || rows[2].Kind != RowActivity || rows[3].Kind != RowTail {
		t.Fatalf("rows after part append: %+v", rows)
	}
	if rows[0].Message != userView {
		t.Error("unchanged user view was replaced after a part append")
	}
}
