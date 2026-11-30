package agent

import (
	"context"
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

// Empty messages send nothing, a streaming reply takes no other, and a
// missing model refuses the message.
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
	conv.Stop()
	if conv.Streaming() {
		t.Error("the reply still streams after Stop")
	}
	if reply.Text != "部分回答" {
		t.Errorf("text %q after Stop", reply.Text)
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
