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

	"lingzhu/internal/agent"
	"lingzhu/internal/provider"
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
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: "hello"},
		{Role: "user", Content: "again"},
	}
	if len(req.body.Messages) != len(want) {
		t.Fatalf("messages %+v", req.body.Messages)
	}
	for i, m := range want {
		got := req.body.Messages[i]
		if got.Role != m.Role || got.Content != m.Content {
			t.Errorf("message %d is %+v, want %+v", i, got, m)
		}
	}
}

// A chosen reasoning effort is sent with the request.
func TestStreamReasoningEffort(t *testing.T) {
	got := make(chan chatRequest, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body chatRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("request body: %v", err)
			return
		}
		got <- body
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := New(provider.Config{BaseURL: srv.URL}, "m", "")
	c.ReasoningEffort = "high"
	ch, err := c.Stream(context.Background(), []agent.Message{{Role: agent.RoleUser, Text: "hi"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range ch {
	}
	if effort := (<-got).ReasoningEffort; effort != "high" {
		t.Errorf("reasoning effort %q", effort)
	}
}

// DeepSeek's thinking mode is switched beside the effort, and "none" turns
// it off without an effort.
func TestStreamDeepSeekThinking(t *testing.T) {
	for _, tc := range []struct {
		effort, wantEffort, wantThinking string
	}{
		{effort: "high", wantEffort: "high", wantThinking: "enabled"},
		{effort: "none", wantThinking: "disabled"},
	} {
		t.Run(tc.effort, func(t *testing.T) {
			got := make(chan chatRequest, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body chatRequest
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("request body: %v", err)
					return
				}
				got <- body
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "data: [DONE]\n\n")
			}))
			defer srv.Close()

			c := New(provider.Config{Preset: provider.DeepSeek, BaseURL: srv.URL}, "m", "")
			c.ReasoningEffort = tc.effort
			ch, err := c.Stream(context.Background(), []agent.Message{{Role: agent.RoleUser, Text: "hi"}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			for range ch {
			}
			body := <-got
			if body.ReasoningEffort != tc.wantEffort {
				t.Errorf("reasoning effort %q", body.ReasoningEffort)
			}
			if body.Thinking == nil || body.Thinking.Type != tc.wantThinking {
				t.Errorf("thinking %+v", body.Thinking)
			}
		})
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

// A failed request reports the status and what the service said.
func TestStreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `{"error":{"message":"bad key"}}`)
	}))
	defer srv.Close()

	_, err := New(provider.Config{BaseURL: srv.URL}, "test-model", "bad").Stream(context.Background(), nil, nil)
	if err == nil {
		t.Fatal("no error for a 401")
	}
	if !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "bad key") {
		t.Errorf("error %q", err)
	}
}

// A failed request is a structured error, so a caller can say it in its own
// language.
func TestStreamErrorKind(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, "bad key")
	}))
	defer srv.Close()

	_, err := New(provider.Config{BaseURL: srv.URL}, "test-model", "bad").Stream(context.Background(), nil, nil)
	var failure *Error
	if !errors.As(err, &failure) {
		t.Fatalf("error %v", err)
	}
	if failure.Kind != ErrStatus || failure.Status != "401 Unauthorized" || failure.Body != "bad key" {
		t.Errorf("failure %+v", failure)
	}
	if !strings.Contains(failure.Error(), "401 Unauthorized") {
		t.Errorf("english error %q", failure.Error())
	}
}
