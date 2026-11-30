package agent

import (
	"strings"
	"testing"
)

// Instructions are checked before every step, so a change made while a tool
// runs reaches the next model call and leaves a notice.
func TestInstructionChangeMidTurn(t *testing.T) {
	conv := NewConversation(1)
	conv.Workspace = t.TempDir()
	model := &loopModel{}
	calls := 0
	opts := SendOptions{
		Model: model,
		Tools: &loopTools{},
		Instructions: func() InstructionSnapshot {
			calls++
			if calls == 1 {
				return InstructionSnapshot{Text: "old", Digests: map[string]string{"a": "1"}}
			}
			return InstructionSnapshot{Text: "new", Digests: map[string]string{"a": "2"}}
		},
		InstructionsNotice: func(InstructionChange) string { return "instructions changed" },
	}
	if !conv.Send("find it", opts) {
		t.Fatal("Send refused a message")
	}
	if model.calls != 2 {
		t.Fatalf("model calls %d", model.calls)
	}
	if len(conv.Messages) != 4 {
		t.Fatalf("messages %+v", conv.Messages)
	}
	notice := conv.Messages[2]
	if notice.Role != RoleNotice || notice.Text != "instructions changed" {
		t.Fatalf("notice %+v", notice)
	}
	if !strings.Contains(systemText(model.messages[0]), "old") {
		t.Errorf("first request lacks old instructions: %q", systemText(model.messages[0]))
	}
	second := systemText(model.messages[1])
	if !strings.Contains(second, "new") || !strings.Contains(second, "instructions changed") {
		t.Errorf("second request lacks the update: %q", second)
	}
}

// A change between turns is noticed before the next step, without reading
// the files again in the loop.
func TestInstructionChangeBetweenTurns(t *testing.T) {
	conv := NewConversation(1)
	snapshot := InstructionSnapshot{Text: "one", Digests: map[string]string{"a": "1"}}
	opts := SendOptions{
		Model: staticModel("reply"),
		Instructions: func() InstructionSnapshot {
			return snapshot
		},
		InstructionsNotice: func(InstructionChange) string { return "instructions changed" },
	}
	if !conv.Send("first", opts) {
		t.Fatal("first Send refused")
	}
	if len(conv.Messages) != 2 || conv.Messages[1].Role != RoleAssistant {
		t.Fatalf("first turn %+v", conv.Messages)
	}
	snapshot = InstructionSnapshot{Text: "two", Digests: map[string]string{"a": "2"}}
	if !conv.Send("second", opts) {
		t.Fatal("second Send refused")
	}
	if len(conv.Messages) != 5 {
		t.Fatalf("messages %+v", conv.Messages)
	}
	if notice := conv.Messages[3]; notice.Role != RoleNotice || notice.Text != "instructions changed" {
		t.Errorf("notice %+v", notice)
	}
}

// An unavailable snapshot keeps the baseline instead of reporting every
// file as removed.
func TestInstructionUnavailable(t *testing.T) {
	conv := NewConversation(1)
	snapshot := InstructionSnapshot{Text: "one", Digests: map[string]string{"a": "1"}}
	opts := SendOptions{
		Model: staticModel("reply"),
		Instructions: func() InstructionSnapshot {
			return snapshot
		},
		InstructionsNotice: func(InstructionChange) string { return "instructions changed" },
	}
	conv.Send("first", opts)
	snapshot = InstructionSnapshot{}
	conv.Send("second", opts)
	for _, message := range conv.Messages {
		if message.Role == RoleNotice {
			t.Fatalf("notice for an unavailable snapshot: %+v", message)
		}
	}
}

func systemText(messages []Message) string {
	var text strings.Builder
	for _, message := range messages {
		if message.Role == RoleSystem {
			text.WriteString(message.Text)
			text.WriteString("\n")
		}
	}
	return text.String()
}
