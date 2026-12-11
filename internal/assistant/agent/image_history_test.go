package agent

import "testing"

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
