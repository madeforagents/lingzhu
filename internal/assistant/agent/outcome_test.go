package agent

import (
	"context"
	"errors"
	"testing"
)

type contentFilterModel struct{}

func (contentFilterModel) Stream(context.Context, []Message, []ToolDef) (<-chan Chunk, error) {
	ch := make(chan Chunk, 2)
	ch <- Chunk{Text: "partial"}
	ch <- Chunk{Response: &ResponseMeta{Finish: "content-filter", RawFinish: "content_filter"}}
	close(ch)
	return ch, nil
}

// A content-filter finish ends the reply with a clear localized error instead of looking complete.
func TestContentFilterEndsWithError(t *testing.T) {
	conv := NewConversation(1)
	if !conv.Send("hi", SendOptions{
		Model: contentFilterModel{},
		FormatError: func(err error) string {
			if errors.Is(err, ErrContentFilter) {
				return "blocked"
			}
			return err.Error()
		},
	}) {
		t.Fatal("Send refused")
	}
	reply := conv.Messages[1]
	if !reply.Done || reply.Err != "blocked" {
		t.Fatalf("reply %+v", reply)
	}
	if reply.Meta == nil || reply.Meta.Error == nil || reply.Meta.Finish != "content-filter" {
		t.Errorf("meta %+v", reply.Meta)
	}
}

type outputLimitModel struct{}

func (outputLimitModel) Stream(context.Context, []Message, []ToolDef) (<-chan Chunk, error) {
	ch := make(chan Chunk, 3)
	ch <- Chunk{Text: "partial"}
	ch <- Chunk{ToolCall: &ToolCallDelta{Index: 0, ID: "call_cut", Name: "read", Arguments: `{"path":"a.go"}`}}
	ch <- Chunk{Response: &ResponseMeta{Finish: "length", RawFinish: "length"}}
	close(ch)
	return ch, nil
}

// A reply cut off at the output limit never runs its unfinished tool call.
func TestOutputLimitDoesNotRunTools(t *testing.T) {
	conv := NewConversation(1)
	tools := &loopTools{}
	if !conv.Send("read", SendOptions{
		Model: outputLimitModel{},
		Tools: tools,
		FormatError: func(err error) string {
			if errors.Is(err, ErrOutputLimit) {
				return "limit"
			}
			return err.Error()
		},
	}) {
		t.Fatal("Send refused")
	}
	if len(tools.calls) != 0 {
		t.Errorf("truncated tool calls ran: %+v", tools.calls)
	}
	reply := conv.Messages[1]
	if !reply.Done || reply.Err != "limit" {
		t.Fatalf("reply %+v", reply)
	}
	if reply.Meta == nil || reply.Meta.Finish != "length" {
		t.Errorf("meta %+v", reply.Meta)
	}
	var tool *Part
	for i := range reply.Parts {
		if reply.Parts[i].Type == PartTool {
			tool = &reply.Parts[i]
		}
	}
	if tool == nil || tool.Status != PartError || tool.ErrorKind != ErrorIncomplete || tool.Dispatched {
		t.Errorf("tool part %+v", tool)
	}
}
