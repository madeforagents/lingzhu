package agent

import (
	"context"
	"testing"
	"time"
)

// Without a post function, as in tests, a reply comes whole.
func TestSendWithoutPost(t *testing.T) {
	conv := NewConversation(1)
	if !conv.Send("  介绍一下你自己  ", SendOptions{}) {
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

// Empty messages send nothing, and a streaming reply takes no other.
func TestSendRefuses(t *testing.T) {
	conv := NewConversation(1)
	if conv.Send("   ", SendOptions{}) {
		t.Error("sent an empty message")
	}
	conv.add(RoleUser, "第一条", true)
	conv.add(RoleAssistant, "还在写", false)
	if conv.Send("第二条", SendOptions{}) {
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

// The demo streams its reply, and stopping closes the channel.
func TestDemoStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := Demo{}.Stream(ctx, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case chunk, ok := <-ch:
		if !ok || chunk.Text == "" {
			t.Fatalf("first chunk %+v, open %v", chunk, ok)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no first chunk")
	}
	cancel()
	select {
	case _, ok := <-ch:
		for ok {
			_, ok = <-ch
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the stream did not stop")
	}
}
