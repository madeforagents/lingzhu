package agent

import (
	"strings"
	"testing"
)

// A picture a tool returned rides into the history as its own user message right after the tool result.
func TestHistoryCarriesToolImage(t *testing.T) {
	conv := NewConversation(1)
	conv.add(RoleUser, "look at the screenshot", true)
	reply := conv.add(RoleAssistant, "", true)
	reply.Parts = []Part{
		{Type: PartTool, Status: PartDone, Tool: "read", ToolCallID: "c1", Output: "Image shot.png (image/jpeg)", Image: "data:image/jpeg;base64,AAAA"},
	}
	reply.SyncParts()
	history := conv.history("sys")
	var found bool
	for i, m := range history {
		if m.Role == RoleUser && len(m.Images) == 1 {
			found = true
			if i == 0 || history[i-1].Role != RoleTool {
				t.Errorf("image at %d not after its tool result", i)
			}
		}
	}
	if !found {
		t.Fatalf("no image message in history %+v", history)
	}
}

// Attachments sent with a message land on its parts beside the text part.
func TestSendWithAttachments(t *testing.T) {
	conv := NewConversation(1)
	ok := conv.Send("describe", SendOptions{
		Model:       staticModel("a cat"),
		Attachments: []Attachment{{Name: "cat.png", Mime: "image/jpeg", Data: "data:image/jpeg;base64,AAAA"}},
	})
	if !ok {
		t.Fatal("send refused")
	}
	user := conv.Messages[0]
	if user.Text != "describe" || len(user.Parts) != 2 {
		t.Fatalf("user message %+v", user)
	}
	if user.Parts[1].Type != PartImage || user.Parts[1].Image == "" || user.Parts[1].Input != "cat.png" {
		t.Errorf("image part %+v", user.Parts[1])
	}
}

// A media budget keeps the newest pictures, marks omissions in the request copy, and leaves stored messages untouched.
func TestHistoryTrimsOldImages(t *testing.T) {
	image := func(fill string) string { return "data:image/jpeg;base64," + strings.Repeat(fill, 20) }
	conv := NewConversation(1)
	conv.Messages = []*Message{
		{
			ID: 1, Role: RoleUser, Text: "first", Done: true,
			Parts: []Part{
				{Type: PartText, Text: "first", Status: PartDone},
				{Type: PartImage, Text: "image/jpeg", Input: "one.png", Image: image("a")},
				{Type: PartImage, Text: "image/jpeg", Input: "two.png", Image: image("b")},
			},
		},
		{ID: 2, Role: RoleAssistant, Text: "reply", Done: true},
		{
			ID: 3, Role: RoleUser, Text: "second", Done: true,
			Parts: []Part{
				{Type: PartText, Text: "second", Status: PartDone},
				{Type: PartImage, Text: "image/jpeg", Input: "three.png", Image: image("c")},
			},
		},
		{
			ID: 4, Role: RoleUser, Text: "third", Done: true,
			Parts: []Part{
				{Type: PartText, Text: "third", Status: PartDone},
				{Type: PartImage, Text: "image/jpeg", Input: "four.png", Image: image("d")},
			},
		},
	}
	history := conv.historyWithMedia("", MediaBudget{Images: 2, Bytes: 1 << 20})
	if got := historyImageCount(history); got != 2 {
		t.Fatalf("history images %d, want 2", got)
	}
	if !strings.Contains(history[0].Text, mediaOmittedMessage) {
		t.Errorf("old message text %q", history[0].Text)
	}
	sawFour := false
	for i := range history {
		for _, part := range history[i].Parts {
			if part.Type == PartImage && part.Image != "" && strings.Contains(part.Image, "dddd") {
				sawFour = true
			}
		}
	}
	if !sawFour {
		t.Error("the newest picture was dropped")
	}
	if conv.Messages[0].Text != "first" || conv.Messages[0].Parts[1].Image == "" {
		t.Errorf("stored message changed: %+v", conv.Messages[0])
	}
	byBytes := conv.historyWithMedia("", MediaBudget{Images: 10, Bytes: 60})
	if got := historyImageCount(byBytes); got != 1 {
		t.Errorf("byte-budgeted history images %d, want 1", got)
	}
}

// Compaction clears media caps learned from an earlier refusal.
func TestCompactClearsMediaCap(t *testing.T) {
	conv := NewConversation(1)
	for i := 1; i <= 2; i++ {
		conv.Messages = append(conv.Messages,
			&Message{ID: uint64(i*2 - 1), Role: RoleUser, Text: "question", Done: true},
			&Message{ID: uint64(i * 2), Role: RoleAssistant, Text: "answer", Done: true},
		)
	}
	conv.mediaCapped = true
	conv.mediaImages = 1
	conv.mediaBytes = 1
	if compacted, possible := conv.compact(t.Context(), SendOptions{Model: &compactModel{summary: "summary"}}, 100_000, 30, nil); !compacted || !possible {
		t.Fatalf("compacted %v possible %v", compacted, possible)
	}
	if conv.mediaCapped {
		t.Error("media cap survived compaction")
	}
}
