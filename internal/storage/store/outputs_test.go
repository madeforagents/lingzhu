package store

import (
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/workspace/job"
)

// A kept output is read back by its id, and a cleanup drops only the old ones.
func TestOutputRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	id, err := s.SaveOutput("full output")
	if err != nil {
		t.Fatal(err)
	}
	text, ok, err := s.LoadOutput(id)
	if err != nil || !ok || text != "full output" {
		t.Fatalf("output %q %v %v", text, ok, err)
	}
	if _, ok, err := s.LoadOutput("missing"); err != nil || ok {
		t.Errorf("missing output %v %v", ok, err)
	}
	if err := s.CleanupOutputs(time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.LoadOutput(id); err != nil || ok {
		t.Errorf("output outlived its cleanup: %v %v", ok, err)
	}
}

// Unused-output cleanup keeps outputs still referenced by messages or shell jobs.
func TestCleanupUnusedOutputs(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	messageOutput, err := s.SaveOutput("message output")
	if err != nil {
		t.Fatal(err)
	}
	jobOutput, err := s.SaveOutput("job output")
	if err != nil {
		t.Fatal(err)
	}
	orphan, err := s.SaveOutput("orphan output")
	if err != nil {
		t.Fatal(err)
	}
	conv := agent.NewConversation(1)
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{Type: agent.PartTool, Status: agent.PartDone, Tool: "shell", OutputID: messageOutput}},
	}}
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveJob(job.Record{ID: "j1", OutputID: jobOutput, Status: job.Running}); err != nil {
		t.Fatal(err)
	}
	if err := s.CleanupUnusedOutputs(time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]string{"message": messageOutput, "job": jobOutput} {
		if _, ok, err := s.LoadOutput(id); err != nil || !ok {
			t.Errorf("%s output was deleted: %v %v", name, ok, err)
		}
	}
	if _, ok, err := s.LoadOutput(orphan); err != nil || ok {
		t.Errorf("orphan output survived: %v %v", ok, err)
	}
}
