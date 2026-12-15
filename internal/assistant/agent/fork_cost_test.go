package agent

import (
	"context"
	"testing"
)

// tokenModel streams text with one usage report.
type tokenModel struct{}

func (tokenModel) Stream(context.Context, []Message, []ToolDef) (<-chan Chunk, error) {
	ch := make(chan Chunk, 2)
	ch <- Chunk{Text: "answer", Response: &ResponseMeta{Tokens: &TokenUsage{Input: 1000, Output: 500}}}
	close(ch)
	return ch, nil
}

// A finished call's price lands on both its step and the reply it wrote.
func TestPriceLandsOnStepAndReply(t *testing.T) {
	var steps []*Step
	conv := NewConversation(1)
	ok := conv.Send("question", SendOptions{
		Model: tokenModel{},
		Price: func(tokens *TokenUsage) float64 {
			return float64(tokens.Input+tokens.Output) / 1000
		},
		OnStep: func(step *Step) { steps = append(steps, step) },
	})
	if !ok {
		t.Fatal("send refused")
	}
	reply := conv.Messages[1]
	if reply.Meta == nil || reply.Meta.Cost != 1.5 {
		t.Fatalf("reply cost %+v", reply.Meta)
	}
	found := false
	for _, step := range steps {
		if step.Cost == 1.5 {
			found = true
		}
	}
	if !found {
		t.Errorf("no step priced at 1.5 in %+v", steps)
	}
}

// Forking copies the prompt instruction and skill state so its cache prefix stays intact.
func TestForkCopiesPromptState(t *testing.T) {
	conv := NewConversation(1)
	conv.add(RoleUser, "m", true)
	conv.InstructionsBase = "base"
	conv.InstructionsText = "latest"
	conv.InstructionDigests = map[string]string{"AGENTS.md": "abc"}
	conv.SkillsBase = "- a"
	conv.SkillsText = "- a\n- b"
	forked := conv.ForkAt(1, 2)
	if forked == nil {
		t.Fatal("fork failed")
	}
	if forked.InstructionsBase != "base" || forked.InstructionsText != "latest" ||
		forked.SkillsBase != "- a" || forked.SkillsText != "- a\n- b" {
		t.Errorf("forked prompt state %+v", forked)
	}
	if forked.InstructionDigests["AGENTS.md"] != "abc" {
		t.Errorf("digests %v", forked.InstructionDigests)
	}
	forked.InstructionDigests["AGENTS.md"] = "changed"
	if conv.InstructionDigests["AGENTS.md"] != "abc" {
		t.Error("fork shares instruction digests")
	}
}

// Forking copies the history up to a message, keeps a summary only when it still covers the copy, and shares nothing mutable.
func TestForkAt(t *testing.T) {
	conv := NewConversation(1)
	conv.Title = "Original"
	conv.Workspace = "/tmp/ws"
	conv.Summary = "earlier"
	conv.SummaryCutoff = 3
	for range 4 {
		conv.add(RoleUser, "m", true)
	}

	early := conv.ForkAt(2, 9)
	if early == nil || len(early.Messages) != 2 {
		t.Fatalf("early fork %+v", early)
	}
	if early.Summary != "" {
		t.Errorf("summary kept past its cutoff: %q", early.Summary)
	}
	late := conv.ForkAt(4, 10)
	if late == nil || len(late.Messages) != 4 || late.Summary != "earlier" || late.SummaryCutoff != 3 {
		t.Fatalf("late fork %+v", late)
	}
	if late.SessionID == conv.SessionID || late.ID != 10 || late.Workspace != "/tmp/ws" {
		t.Errorf("fork identity %+v", late)
	}
	late.Messages[0].Text = "changed"
	if conv.Messages[0].Text == "changed" {
		t.Error("fork shares messages with the original")
	}
	if conv.ForkAt(99, 11) != nil {
		t.Error("fork at a missing message")
	}
}
