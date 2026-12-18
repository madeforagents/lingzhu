package store

import (
	"testing"

	"lingzhu/internal/assistant/agent"
)

// Snapshot batches write messages and steps in one transaction, newest snapshot winning.
func TestSaveSnapshots(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	conv := agent.NewConversation(1)
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	first := &agent.Message{ID: 10, Role: agent.RoleAssistant, Parts: []agent.Part{
		{Type: agent.PartText, Text: "partial", Status: agent.PartStreaming},
	}}
	latest := &agent.Message{ID: 11, Role: agent.RoleAssistant, Text: "done", Done: true, Parts: []agent.Part{
		{Type: agent.PartText, Text: "done", Status: agent.PartDone},
	}}
	step := &agent.Step{ID: "step_1", MessageID: 11, Kind: agent.StepChat, Status: agent.StepDone, Provider: "test", Model: "m"}
	if err := s.SaveSnapshots(
		[]MessageSnapshot{
			{ConversationID: 1, Position: 0, Message: first},
			{ConversationID: 1, Position: 1, Message: latest},
			{ConversationID: 1, Position: 1, Message: latest},
		},
		[]StepSnapshot{{ConversationID: 1, Step: step}},
	); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	chats, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(chats.Conversations) != 1 || len(chats.Conversations[0].Messages) != 2 {
		t.Fatalf("chats %+v", chats)
	}
	if got := chats.Conversations[0].Messages[1]; got.ID != 11 || got.Text != "done" || !got.Done {
		t.Errorf("message %+v", got)
	}
	steps, err := s.LoadSteps(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 1 || steps[0].ID != "step_1" || steps[0].MessageID != 11 || steps[0].Status != agent.StepDone {
		t.Errorf("steps %+v", steps)
	}
}
