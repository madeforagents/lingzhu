package agent

import (
	"context"
	"strings"
	"testing"
)

// Without a post function, as in tests, a reply comes whole.
func TestSendWithoutPost(t *testing.T) {
	conv := NewConversation(1)
	if !conv.Send("  介绍一下你自己  ", SendOptions{Model: staticModel("reply")}) {
		t.Fatal("Send refused a message")
	}
	if conv.Draft != "" {
		t.Errorf("draft %q after sending", conv.Draft)
	}
	if len(conv.Messages) != 2 {
		t.Fatalf("%d messages after sending", len(conv.Messages))
	}
	if got := conv.Messages[0].Text; got != "介绍一下你自己" {
		t.Errorf("sent %q", got)
	}
	if conv.Title != "介绍一下你自己" {
		t.Errorf("title %q", conv.Title)
	}
	if reply := conv.Messages[1]; !reply.Done || reply.Text == "" {
		t.Errorf("reply %+v", reply)
	}
	if conv.Streaming() {
		t.Error("the reply still streams")
	}
}

// Empty messages send nothing, a streaming reply takes no other, and a missing model refuses the message.
func TestSendRefuses(t *testing.T) {
	conv := NewConversation(1)
	if conv.Send("   ", SendOptions{Model: staticModel("reply")}) {
		t.Error("sent an empty message")
	}
	if conv.Send("no model", SendOptions{}) {
		t.Error("sent without a model")
	}
	conv.add(RoleUser, "第一条", true)
	conv.add(RoleAssistant, "还在写", false)
	if conv.Send("第二条", SendOptions{Model: staticModel("reply")}) {
		t.Error("sent while streaming")
	}
}

// Stop ends the streaming reply and keeps its text.
func TestStop(t *testing.T) {
	conv := NewConversation(1)
	conv.add(RoleUser, "问题", true)
	reply := conv.add(RoleAssistant, "部分回答", false)
	reply.Parts = []Part{{Type: PartTool, Status: PartStreaming, Tool: "read", Input: `{"path"`}}
	conv.Stop()
	if conv.Streaming() {
		t.Error("the reply still streams after Stop")
	}
	if reply.Text != "部分回答" {
		t.Errorf("text %q after Stop", reply.Text)
	}
	if reply.Parts[0].Status != PartError || reply.Parts[0].ErrorKind != ErrorCanceled {
		t.Errorf("streamed tool %+v after Stop", reply.Parts[0])
	}
	if reply.Meta == nil || reply.Meta.Error == nil || reply.Meta.Error.Kind != ErrorCanceled {
		t.Errorf("stop outcome %+v", reply.Meta)
	}
}

// The interface reads a published copy of a running reply, not the message its loop still writes.
func TestPublishViewSnapshotsStreamingReply(t *testing.T) {
	conv := NewConversation(1)
	conv.add(RoleUser, "问题", true)
	reply := conv.add(RoleAssistant, "", false)
	reply.Parts = []Part{{Type: PartText, Text: "partial", Status: PartStreaming}}
	conv.running.Store(true)
	conv.PublishView()
	view := conv.View()
	if view == conv {
		t.Fatal("running conversation returned its live messages")
	}
	if view.ViewRevision() == 0 {
		t.Error("published view has no revision")
	}
	reply.Parts[0].Text = "changed"
	if view.Messages[1].Parts[0].Text != "partial" {
		t.Errorf("published part changed with the live message: %+v", view.Messages[1].Parts[0])
	}
	conv.PublishView()
	if next := conv.View(); next.Messages[1].Parts[0].Text != "changed" || next.ViewRevision() <= view.ViewRevision() {
		t.Errorf("next view %+v revision %d", next.Messages[1].Parts[0], next.ViewRevision())
	}
	conv.running.Store(false)
	if conv.View() != conv {
		t.Error("idle conversation did not return its live state")
	}
}

// Stopping a running reply only cancels its context; the loop settles the message.
func TestStopRunningOnlyCancels(t *testing.T) {
	conv := NewConversation(1)
	conv.add(RoleUser, "问题", true)
	reply := conv.add(RoleAssistant, "部分回答", false)
	reply.Parts = []Part{{Type: PartTool, Status: PartStreaming, Tool: "read"}}
	ctx, cancel := context.WithCancel(context.Background())
	conv.cancel = cancel
	conv.running.Store(true)
	conv.Stop()
	if !conv.Stopping() {
		t.Error("a stopped running reply did not report stopping")
	}
	select {
	case <-ctx.Done():
	default:
		t.Fatal("stop did not cancel the run")
	}
	if reply.Done || reply.Parts[0].Status != PartStreaming {
		t.Errorf("stop wrote a running reply: %+v", reply)
	}
}

// Stopping an idle conversation does not rewrite a completed reply as interrupted.
func TestStopIdleKeepsSuccess(t *testing.T) {
	conv := NewConversation(1)
	conv.add(RoleUser, "问题", true)
	reply := conv.add(RoleAssistant, "回答", true)
	reply.Meta = &MessageMeta{}
	conv.Stop()
	if reply.Meta.Error != nil {
		t.Errorf("idle stop outcome %+v", reply.Meta.Error)
	}
}

// Tool history keeps dispatched and legacy settled calls, but not streamed inputs that never ran.
func TestToolCallsFromPartsSkipsGhosts(t *testing.T) {
	calls := ToolCallsFromParts([]Part{
		{Type: PartTool, Status: PartStreaming, ToolCallID: "streaming", Tool: "read"},
		{Type: PartTool, Status: PartError, ToolCallID: "failed", Tool: "read"},
		{Type: PartTool, Status: PartError, ToolCallID: "ran", Tool: "read", StartedAt: 1},
		{Type: PartTool, Status: PartDone, ToolCallID: "legacy", Tool: "read"},
	})
	if len(calls) != 2 || calls[0].ID != "ran" || calls[1].ID != "legacy" {
		t.Errorf("tool calls %+v", calls)
	}
}

// The title keeps one line and at most 24 runes.
func TestTitleFrom(t *testing.T) {
	if got := titleFrom("  first\n second  "); got != "first second" {
		t.Errorf("title %q", got)
	}
	long := "一二三四五六七八九十一二三四五六七八九十一二三四五"
	if got := titleFrom(long); got != "一二三四五六七八九十一二三四五六七八九十一二三四…" {
		t.Errorf("title %q", got)
	}
}

// staticModel streams one text chunk.
type staticModel string

func (m staticModel) Stream(context.Context, []Message, []ToolDef) (<-chan Chunk, error) {
	ch := make(chan Chunk, 1)
	ch <- Chunk{Text: string(m)}
	close(ch)
	return ch, nil
}

// Instructions are checked before every step, so a change made while a tool runs reaches the next model call and leaves a notice.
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
	if base := model.messages[1][0]; base.Role != RoleSystem || !strings.Contains(base.Text, "Project instructions\nold") || strings.Contains(base.Text, "Project instructions\nnew") {
		t.Errorf("second request rewrote the base system prompt: %q", base.Text)
	}
	if !strings.Contains(second, "# Project instructions update\nnew") {
		t.Errorf("second request lacks the instruction update message: %q", second)
	}
}

// A change between turns is noticed before the next step, without reading the files again in the loop.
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

// An unavailable snapshot keeps the baseline instead of reporting every file as removed.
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

// The prompt guides the execute tool only when the runtime offers it.
func TestSystemPromptExecute(t *testing.T) {
	prompt := systemPrompt(t.TempDir(), []ToolDef{{Name: "read"}, {Name: "execute"}}, "")
	if !strings.Contains(prompt, "execute tool") || !strings.Contains(prompt, "Expr expression") {
		t.Errorf("prompt lacks execute guidance:\n%s", prompt)
	}
	plain := systemPrompt(t.TempDir(), []ToolDef{{Name: "read"}}, "")
	if strings.Contains(plain, "execute tool") {
		t.Errorf("prompt guides a tool it does not have:\n%s", plain)
	}
}

// A workspace's instructions join the system prompt.
func TestSystemPromptInstructions(t *testing.T) {
	prompt := systemPrompt(t.TempDir(), []ToolDef{{Name: "shell"}, {Name: "edit"}, {Name: "question"}}, "Instructions from: AGENTS.md\nUse tabs.")
	for _, want := range []string{"Lingzhu", "Prefer dedicated tools", "oldString", "Project instructions", "Use tabs.", "question tool", "Run independent tool calls in parallel"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}
	if prompt := systemPrompt("", nil, ""); strings.Contains(prompt, "oldString") || strings.Contains(prompt, "question tool") {
		t.Errorf("prompt guides tools it does not have:\n%s", prompt)
	}
	planned := systemPromptWith(t.TempDir(), []ToolDef{{Name: "read"}}, "", true, "Use server X.")
	for _, want := range []string{"# Plan mode", "# MCP server instructions", "Use server X."} {
		if !strings.Contains(planned, want) {
			t.Errorf("planned prompt lacks %q:\n%s", want, planned)
		}
	}
}

type captureModel struct {
	requests [][]Message
}

func (m *captureModel) Stream(_ context.Context, messages []Message, _ []ToolDef) (<-chan Chunk, error) {
	m.requests = append(m.requests, append([]Message(nil), messages...))
	ch := make(chan Chunk, 1)
	ch <- Chunk{Text: "ok"}
	close(ch)
	return ch, nil
}

// Instructions and skills changes keep the base system prompt and arrive as update messages.
func TestSkillAndInstructionUpdatesKeepPromptCache(t *testing.T) {
	conv := NewConversation(1)
	model := &captureModel{}
	snapshot := InstructionSnapshot{Text: "one", Digests: map[string]string{"a": "1"}}
	opts := SendOptions{
		Model:        model,
		Skills:       "- alpha",
		Instructions: func() InstructionSnapshot { return snapshot },
	}
	if !conv.Send("first", opts) {
		t.Fatal("first Send refused")
	}
	snapshot = InstructionSnapshot{Text: "two", Digests: map[string]string{"a": "2"}}
	opts.Skills = "- alpha\n- beta"
	if !conv.Send("second", opts) {
		t.Fatal("second Send refused")
	}
	second := model.requests[1]
	if !strings.Contains(systemText(second), "# Project instructions update\ntwo") {
		t.Errorf("instruction update missing: %q", systemText(second))
	}
	if !strings.Contains(systemText(second), "# Skills update") || !strings.Contains(systemText(second), "- beta") {
		t.Errorf("skills update missing: %q", systemText(second))
	}
	if base := second[0]; base.Role != RoleSystem || !strings.Contains(base.Text, "one") || !strings.Contains(base.Text, "- alpha") || strings.Contains(base.Text, "two") || strings.Contains(base.Text, "- beta") {
		t.Errorf("base system prompt changed: %q", base.Text)
	}
}
