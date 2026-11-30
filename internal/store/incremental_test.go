package store

import (
	"testing"

	"lingzhu/internal/agent"
)

// A save updates what changed, removes what is gone, and keeps the rows that
// are still there, so a long conversation is not rewritten each time.
func TestSaveChatsIncremental(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	conv := agent.NewConversation(1)
	conv.Title = "kept"
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "hi", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "old", Done: true},
	}
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}

	// Change one message, drop another, and add a conversation.
	conv.Messages = conv.Messages[:1]
	conv.Messages = append(conv.Messages, &agent.Message{ID: 3, Role: agent.RoleAssistant, Text: "new", Done: true})
	conv.Title = "changed"
	second := agent.NewConversation(2)
	second.Title = "second"
	if err := s.SaveChats(Chats{Selected: 2, Conversations: []*agent.Conversation{conv, second}}); err != nil {
		t.Fatal(err)
	}

	got, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if got.Selected != 2 || len(got.Conversations) != 2 {
		t.Fatalf("state %+v", got)
	}
	if got.Conversations[0].Title != "changed" {
		t.Errorf("title %q", got.Conversations[0].Title)
	}
	msgs := got.Conversations[0].Messages
	if len(msgs) != 2 || msgs[1].ID != 3 || msgs[1].Text != "new" {
		t.Errorf("messages %+v", msgs)
	}

	// Removing a conversation removes it and its messages.
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	got, err = s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Conversations) != 1 || got.Conversations[0].ID != 1 {
		t.Errorf("conversations after removing one: %+v", got.Conversations)
	}
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM messages WHERE conversation_id = 2").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("%d messages left for the removed conversation", count)
	}
}

// A message that changes in place keeps its conversation and is updated.
func TestSaveChatsUpdatesMessage(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	conv := agent.NewConversation(1)
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleAssistant, Text: "partial"}}
	if err := s.SaveChats(Chats{Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	conv.Messages[0].Text = "whole"
	conv.Messages[0].Done = true
	if err := s.SaveChats(Chats{Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}

	got, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Conversations) != 1 || len(got.Conversations[0].Messages) != 1 {
		t.Fatalf("state %+v", got)
	}
	message := got.Conversations[0].Messages[0]
	if message.Text != "whole" || !message.Done {
		t.Errorf("message %+v", message)
	}
}
