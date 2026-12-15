package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
)

type captured struct {
	path string
	auth string
	body chatRequest
}

func TestStream(t *testing.T) {
	got := make(chan captured, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body chatRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("request body: %v", err)
			return
		}
		got <- captured{path: r.URL.Path, auth: r.Header.Get("Authorization"), body: body}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"你好\"}}]}\n\n")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"，世界\"}}]}\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := New(provider.Config{BaseURL: srv.URL + "/v1"}, "test-model", "sk-test")
	ch, err := c.Stream(context.Background(), []agent.Message{
		{Role: agent.RoleUser, Text: "hi"},
		{Role: agent.RoleAssistant, Text: "hello"},
		{Role: agent.RoleUser, Text: "again"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for chunk := range ch {
		if chunk.Err != nil {
			t.Fatal(chunk.Err)
		}
		text.WriteString(chunk.Text)
	}
	if got := text.String(); got != "你好，世界" {
		t.Errorf("reply %q", got)
	}

	req := <-got
	if req.path != "/v1/chat/completions" {
		t.Errorf("path %q", req.path)
	}
	if req.auth != "Bearer sk-test" {
		t.Errorf("authorization %q", req.auth)
	}
	if !req.body.Stream || req.body.Model != "test-model" {
		t.Errorf("request %+v", req.body)
	}
	if req.body.ReasoningEffort != "" {
		t.Errorf("reasoning effort %q without a choice", req.body.ReasoningEffort)
	}
	want := []chatMessage{
		{Role: "user", Content: json.RawMessage(`"hi"`)},
		{Role: "assistant", Content: json.RawMessage(`"hello"`)},
		{Role: "user", Content: json.RawMessage(`"again"`)},
	}
	if len(req.body.Messages) != len(want) {
		t.Fatalf("messages %+v", req.body.Messages)
	}
	for i, m := range want {
		got := req.body.Messages[i]
		if got.Role != m.Role || string(got.Content) != string(m.Content) {
			t.Errorf("message %d is %+v, want %+v", i, got, m)
		}
	}
}

// A server that answers with one JSON completion still streams its text, reasoning and calls.
func TestStreamJSONResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{
			"id": "resp_1", "model": "m",
			"usage": {"prompt_tokens": 10, "completion_tokens": 3},
			"choices": [{"finish_reason": "tool_calls", "message": {
				"content": [{"type": "text", "text": "hi"}],
				"reasoning_content": "think",
				"tool_calls": [{"id": "call_1", "function": {"name": "read", "arguments": "{\"path\":\"a.go\"}"}}]
			}}]
		}`)
	}))
	defer srv.Close()

	ch, err := New(provider.Config{BaseURL: srv.URL}, "m", "").Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	var reasoning strings.Builder
	var calls []agent.ToolCallDelta
	var meta *agent.ResponseMeta
	for chunk := range ch {
		if chunk.Err != nil {
			t.Fatal(chunk.Err)
		}
		text.WriteString(chunk.Text)
		reasoning.WriteString(chunk.Reasoning)
		if chunk.ToolCall != nil {
			calls = append(calls, *chunk.ToolCall)
		}
		if chunk.Response != nil {
			if meta == nil {
				meta = &agent.ResponseMeta{}
			}
			if chunk.Response.ID != "" {
				meta.ID = chunk.Response.ID
			}
			if chunk.Response.Model != "" {
				meta.Model = chunk.Response.Model
			}
			if chunk.Response.Finish != "" {
				meta.Finish = chunk.Response.Finish
			}
			if chunk.Response.Tokens != nil {
				meta.Tokens = chunk.Response.Tokens
			}
		}
	}
	if text.String() != "hi" || reasoning.String() != "think" {
		t.Errorf("text %q reasoning %q", text.String(), reasoning.String())
	}
	if len(calls) != 1 || calls[0].ID != "call_1" || calls[0].Name != "read" || calls[0].Arguments != `{"path":"a.go"}` {
		t.Errorf("calls %+v", calls)
	}
	if meta == nil || meta.ID != "resp_1" || meta.Model != "m" || meta.Finish != "tool-calls" ||
		meta.Tokens == nil || meta.Tokens.Input != 10 || meta.Tokens.Output != 3 {
		t.Errorf("meta %+v", meta)
	}
}

// Reasoning streams beside the reply, in the shapes providers send it.
func TestStreamReasoning(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"choices":[{"delta":{"reasoning_content":"think "}}]}`+"\n\n")
		io.WriteString(w, `data: {"choices":[{"delta":{"reasoning":"more"}}]}`+"\n\n")
		io.WriteString(w, `data: {"choices":[{"delta":{"reasoning_details":[{"type":"reasoning.text","text":" details"}]}}]}`+"\n\n")
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"answer"}}]}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := New(provider.Config{BaseURL: srv.URL}, "m", "")
	ch, err := c.Stream(context.Background(), []agent.Message{{Role: agent.RoleUser, Text: "hi"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var reasoning, text strings.Builder
	for chunk := range ch {
		if chunk.Err != nil {
			t.Fatal(chunk.Err)
		}
		reasoning.WriteString(chunk.Reasoning)
		text.WriteString(chunk.Text)
	}
	if reasoning.String() != "think more details" || text.String() != "answer" {
		t.Errorf("reasoning %q, text %q", reasoning.String(), text.String())
	}
}

// A streamed tool call is reassembled from its deltas.
func TestStreamToolCalls(t *testing.T) {
	got := make(chan chatRequest, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body chatRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("request body: %v", err)
			return
		}
		got <- body
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"checking"}}]}`+"\n\n")
		io.WriteString(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"read","arguments":"{\"path\":"}}]}}]}`+"\n\n")
		io.WriteString(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"a.go\"}"}}]}}]}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := New(provider.Config{BaseURL: srv.URL}, "m", "key")
	tools := []agent.ToolDef{{Name: "read", Description: "read", Parameters: []byte(`{"type":"object"}`)}}
	ch, err := c.Stream(context.Background(), []agent.Message{{Role: agent.RoleUser, Text: "hi"}}, tools)
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	var args strings.Builder
	name := ""
	for chunk := range ch {
		if chunk.Err != nil {
			t.Fatal(chunk.Err)
		}
		text.WriteString(chunk.Text)
		if chunk.ToolCall != nil {
			if chunk.ToolCall.Name != "" {
				name = chunk.ToolCall.Name
			}
			args.WriteString(chunk.ToolCall.Arguments)
		}
	}
	if text.String() != "checking" || name != "read" || args.String() != `{"path":"a.go"}` {
		t.Errorf("text %q, call %q %q", text.String(), name, args.String())
	}
	body := <-got
	if len(body.Tools) != 1 || body.Tools[0].Function.Name != "read" {
		t.Errorf("tool definitions %+v", body.Tools)
	}
}

// A stream reports its response id, model, finish reason and token usage.
func TestStreamMetadata(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"id":"resp_1","model":"served-model","choices":[{"delta":{"content":"hi"}}]}`+"\n\n")
		io.WriteString(w, `data: {"id":"resp_1","model":"served-model","choices":[{"delta":{},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":2},"completion_tokens_details":{"reasoning_tokens":3}}}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := New(provider.Config{BaseURL: srv.URL}, "m", "")
	ch, err := c.Stream(context.Background(), []agent.Message{{Role: agent.RoleUser, Text: "hi"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var response agent.ResponseMeta
	for chunk := range ch {
		if chunk.Err != nil {
			t.Fatal(chunk.Err)
		}
		if chunk.Response == nil {
			continue
		}
		if chunk.Response.ID != "" {
			response.ID = chunk.Response.ID
		}
		if chunk.Response.Model != "" {
			response.Model = chunk.Response.Model
		}
		if chunk.Response.Finish != "" {
			response.Finish = chunk.Response.Finish
		}
		if chunk.Response.RawFinish != "" {
			response.RawFinish = chunk.Response.RawFinish
		}
		if chunk.Response.Tokens != nil {
			response.Tokens = chunk.Response.Tokens
		}
	}
	if response.ID != "resp_1" || response.Model != "served-model" {
		t.Errorf("response %+v", response)
	}
	if response.Finish != "tool-calls" || response.RawFinish != "tool_calls" {
		t.Errorf("finish %q raw %q", response.Finish, response.RawFinish)
	}
	if response.Tokens == nil || response.Tokens.Input != 10 || response.Tokens.Output != 5 ||
		response.Tokens.Reasoning != 3 || response.Tokens.CacheRead != 2 {
		t.Errorf("tokens %+v", response.Tokens)
	}
}

// Reasoning details and opaque state are kept for replay, with streamed text fragments joined.
func TestStreamReasoningNative(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"choices":[{"delta":{"reasoning_content":"think "}}]}`+"\n\n")
		io.WriteString(w, `data: {"choices":[{"delta":{"reasoning_details":[{"type":"reasoning.text","text":"a","signature":"sig"}]}}]}`+"\n\n")
		io.WriteString(w, `data: {"choices":[{"delta":{"reasoning_details":[{"type":"reasoning.text","text":"b","index":0}]}}]}`+"\n\n")
		io.WriteString(w, `data: {"choices":[{"delta":{"reasoning_opaque":"opaque"}}]}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := New(provider.Config{BaseURL: srv.URL}, "m", "")
	ch, err := c.Stream(context.Background(), []agent.Message{{Role: agent.RoleUser, Text: "hi"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var native *agent.ReasoningNative
	for chunk := range ch {
		if chunk.Err != nil {
			t.Fatal(chunk.Err)
		}
		if chunk.Response != nil && chunk.Response.Native != nil {
			native = chunk.Response.Native
		}
	}
	if native == nil {
		t.Fatal("no native reasoning")
	}
	if native.Field != "reasoning_content" || native.Opaque != "opaque" {
		t.Errorf("native %+v", native)
	}
	var details []struct {
		Type      string `json:"type"`
		Text      string `json:"text"`
		Index     *int   `json:"index"`
		Signature string `json:"signature"`
	}
	if err := json.Unmarshal(native.Details, &details); err != nil {
		t.Fatal(err)
	}
	if len(details) != 1 || details[0].Type != "reasoning.text" || details[0].Text != "ab" ||
		details[0].Signature != "sig" || (details[0].Index != nil && *details[0].Index != 0) {
		t.Errorf("details %+v", details)
	}
}

// A provider can use its own chat path and headers.
func TestStreamEndpoint(t *testing.T) {
	got := make(chan *http.Request, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.Clone(r.Context())
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := New(provider.Config{BaseURL: srv.URL, ChatPath: "/openai/v1/chat/completions"}, "m", "key")
	c.Headers = map[string]string{"x-session": "ses_1", "User-Agent": "Test/1"}
	ch, err := c.Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range ch {
	}
	req := <-got
	if req.URL.Path != "/openai/v1/chat/completions" {
		t.Errorf("path %q", req.URL.Path)
	}
	if req.Header.Get("x-session") != "ses_1" || req.Header.Get("User-Agent") != "Test/1" {
		t.Errorf("headers %v", req.Header)
	}
	if req.Header.Get("Authorization") != "Bearer key" {
		t.Errorf("authorization %q", req.Header.Get("Authorization"))
	}
}

// A stream that closes before its finish signal reports a retryable read error.
func TestStreamTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"half"}}]}`+"\n\n")
	}))
	defer srv.Close()

	ch, err := New(provider.Config{BaseURL: srv.URL}, "m", "").Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	var failure *Error
	for chunk := range ch {
		text.WriteString(chunk.Text)
		if chunk.Err != nil {
			if !errors.As(chunk.Err, &failure) {
				t.Fatalf("error %v", chunk.Err)
			}
		}
	}
	if text.String() != "half" {
		t.Errorf("text %q", text.String())
	}
	if failure == nil || failure.Kind != ErrRead || !errors.Is(failure.Err, io.ErrUnexpectedEOF) {
		t.Fatalf("failure %+v", failure)
	}
	if !failure.RetryHint().Retryable {
		t.Error("a truncated stream is not retryable")
	}
}

// A stream with a finish reason but no [DONE] marker ends cleanly.
func TestStreamFinishWithoutDone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`+"\n\n")
	}))
	defer srv.Close()

	ch, err := New(provider.Config{BaseURL: srv.URL}, "m", "").Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for chunk := range ch {
		if chunk.Err != nil {
			t.Fatalf("finish reason ended with an error: %v", chunk.Err)
		}
	}
}

// A large SSE event is read without a scanner line limit.
func TestStreamLargeEventLine(t *testing.T) {
	arguments := strings.Repeat("a", 1100*1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"edit","arguments":"`+arguments+`"}}]}}]}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	ch, err := New(provider.Config{BaseURL: srv.URL}, "m", "").Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	for chunk := range ch {
		if chunk.Err != nil {
			t.Fatal(chunk.Err)
		}
		if chunk.ToolCall != nil {
			got.WriteString(chunk.ToolCall.Arguments)
		}
	}
	if got.String() != arguments {
		t.Errorf("arguments length %d, want %d", got.Len(), len(arguments))
	}
}
