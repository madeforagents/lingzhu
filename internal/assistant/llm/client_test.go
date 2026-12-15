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
	"time"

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

// DeepSeek's thinking mode is switched beside the effort, and "none" turns it off without an effort.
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

// Usage counts arrive under more than one provider name.
func TestTokenUsageNames(t *testing.T) {
	got := tokenUsage(&usagePayload{
		InputTokens:           7,
		OutputTokens:          4,
		ReasoningTokens:       2,
		CacheReadInputTokens:  3,
		CacheWriteInputTokens: 1,
	})
	if got.Input != 7 || got.Output != 4 || got.Reasoning != 2 || got.CacheRead != 3 || got.CacheWrite != 1 {
		t.Errorf("usage %+v", got)
	}
}

// Finish reasons are normalized, with the provider's word kept beside them.
func TestFinishReason(t *testing.T) {
	for raw, want := range map[string]string{
		"stop":           "stop",
		"length":         "length",
		"tool_calls":     "tool-calls",
		"function_call":  "tool-calls",
		"content_filter": "content-filter",
		"other":          "unknown",
	} {
		if got := finishReason(raw); got != want {
			t.Errorf("finishReason(%q) = %q, want %q", raw, got, want)
		}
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

// Replayed assistant messages carry their reasoning field, details and opaque state, without the stream-only index Kimi rejects.
func TestReplayReasoning(t *testing.T) {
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
	ch, err := c.Stream(context.Background(), []agent.Message{{
		Role: agent.RoleAssistant,
		Text: "answer",
		Parts: []agent.Part{{
			Type: agent.PartReasoning, Text: "think", Status: agent.PartDone,
		}},
		Meta: &agent.MessageMeta{Native: json.RawMessage(`{
			"field":"reasoning_content",
			"details":[
				{"type":"summary","summary":"summary","index":1},
				{"type":"reasoning.text","text":"text","index":0,"signature":"sig"}
			],
			"opaque":"opaque"
		}`)},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range ch {
	}
	body := <-got
	if len(body.Messages) != 1 {
		t.Fatalf("messages %+v", body.Messages)
	}
	message := body.Messages[0]
	if message.ReasoningContent != "think" || message.ReasoningOpaque != "opaque" {
		t.Errorf("message %+v", message)
	}
	var details []struct {
		Type      string `json:"type"`
		Text      string `json:"text"`
		Summary   string `json:"summary"`
		Index     *int   `json:"index"`
		Signature string `json:"signature"`
	}
	if err := json.Unmarshal(message.ReasoningDetails, &details); err != nil {
		t.Fatal(err)
	}
	if len(details) != 2 || details[0].Type != "summary" || details[0].Summary != "summary" || details[0].Index != nil {
		t.Errorf("summary detail %+v", details)
	}
	if details[1].Type != "reasoning.text" || details[1].Text != "text" || details[1].Signature != "sig" ||
		details[1].Index == nil || *details[1].Index != 0 {
		t.Errorf("text detail %+v", details[1])
	}
}

// Kimi-style summary details replay with reasoning_content and without the stream-only index.
func TestReplayKimiReasoning(t *testing.T) {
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
	ch, err := c.Stream(context.Background(), []agent.Message{{
		Role:  agent.RoleAssistant,
		Parts: []agent.Part{{Type: agent.PartReasoning, Text: "thinking", Status: agent.PartDone}},
		Meta: &agent.MessageMeta{Native: json.RawMessage(`{
			"details":[{"type":"summary","summary":"thinking","index":0}]
		}`)},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range ch {
	}
	message := (<-got).Messages[0]
	if message.ReasoningContent != "thinking" {
		t.Errorf("reasoning content %q", message.ReasoningContent)
	}
	var details []map[string]any
	if err := json.Unmarshal(message.ReasoningDetails, &details); err != nil {
		t.Fatal(err)
	}
	if len(details) != 1 || details[0]["index"] != nil || details[0]["summary"] != "thinking" {
		t.Errorf("details %+v", details)
	}
}

// Native reasoning from one provider is not replayed to another.
func TestReasoningProviderMismatch(t *testing.T) {
	var target chatMessage
	source := agent.Message{
		Parts: []agent.Part{{Type: agent.PartReasoning, Text: "think"}},
		Meta: &agent.MessageMeta{
			Provider: "provider-a",
			Native:   json.RawMessage(`{"field":"reasoning_content"}`),
		},
	}
	applyReasoning(&target, source, "provider-b")
	if target.ReasoningContent != "" {
		t.Errorf("reasoning %q", target.ReasoningContent)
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

// A failed request is a structured error, so a caller can say it in its own language.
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

// A refusal for context length is reported as the overflow sentinel, so the agent can compact and retry.
func TestStreamContextOverflow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"error":{"code":"context_length_exceeded","message":"This model's maximum context length is 8192 tokens."}}`)
	}))
	defer srv.Close()

	_, err := New(provider.Config{BaseURL: srv.URL}, "test-model", "key").Stream(context.Background(), nil, nil)
	if !errors.Is(err, agent.ErrContextOverflow) {
		t.Fatalf("error %v", err)
	}
	var failure *Error
	if !errors.As(err, &failure) || !failure.Overflow {
		t.Errorf("failure %+v", failure)
	}
}

// Other failed statuses are not context overflows.
func TestStreamStatusIsNotOverflow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, "bad key")
	}))
	defer srv.Close()

	_, err := New(provider.Config{BaseURL: srv.URL}, "test-model", "bad").Stream(context.Background(), nil, nil)
	if errors.Is(err, agent.ErrContextOverflow) {
		t.Errorf("error %v counts as overflow", err)
	}
}

// A stream that goes silent is ended by the idle timeout, with an error the interface can say, rather than waiting for the user to stop it.
func TestStreamIdleTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-release
	}))
	defer srv.Close()
	defer close(release)

	c := New(provider.Config{BaseURL: srv.URL}, "m", "")
	c.IdleTimeout = 100 * time.Millisecond
	ch, err := c.Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.After(5 * time.Second)
	for {
		select {
		case chunk, ok := <-ch:
			if !ok {
				t.Fatal("the stream ended without a stall error")
			}
			if chunk.Err == nil {
				continue
			}
			var failure *Error
			if !errors.As(chunk.Err, &failure) || failure.Kind != ErrIdle {
				t.Fatalf("error %v", chunk.Err)
			}
			return
		case <-deadline:
			t.Fatal("a silent stream was never ended")
		}
	}
}

// A stream that keeps sending is not cut off by the idle timeout.
func TestStreamIdleTimeoutResets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for range 5 {
			io.WriteString(w, `data: {"choices":[{"delta":{"content":"x"}}]}`+"\n\n")
			w.(http.Flusher).Flush()
			time.Sleep(40 * time.Millisecond)
		}
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := New(provider.Config{BaseURL: srv.URL}, "m", "")
	c.IdleTimeout = 150 * time.Millisecond
	ch, err := c.Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for chunk := range ch {
		if chunk.Err != nil {
			t.Fatalf("a live stream was cut off: %v", chunk.Err)
		}
		text.WriteString(chunk.Text)
	}
	if text.String() != "xxxxx" {
		t.Errorf("text %q", text.String())
	}
}

// Requests ask OpenAI-compatible servers for streamed token usage.
func TestStreamRequestsUsage(t *testing.T) {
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

	ch, err := New(provider.Config{BaseURL: srv.URL}, "m", "").Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range ch {
	}
	body := <-got
	if body.StreamOptions == nil || !body.StreamOptions.IncludeUsage {
		t.Errorf("stream options %+v", body.StreamOptions)
	}
}

// A chosen output limit travels as max_tokens.
func TestStreamMaxOutput(t *testing.T) {
	bodies := make(chan chatRequest, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body chatRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("request body: %v", err)
			return
		}
		bodies <- body
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := New(provider.Config{BaseURL: srv.URL}, "m", "")
	c.MaxOutput = 512
	ch, err := c.Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range ch {
	}
	body := <-bodies
	if body.MaxTokens != 512 || body.MaxCompletionTokens != 0 {
		t.Errorf("output limit %+v", body)
	}
}

// A server that rejects max_tokens gets max_completion_tokens, and the choice is remembered.
func TestStreamFallbackMaxOutputField(t *testing.T) {
	bodies := make(chan chatRequest, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body chatRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("request body: %v", err)
			return
		}
		bodies <- body
		if body.MaxTokens != 0 {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"message":"Unsupported parameter: max_tokens. Use max_completion_tokens."}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := New(provider.Config{BaseURL: srv.URL}, "m", "")
	c.MaxOutput = 512
	for range 2 {
		ch, err := c.Stream(context.Background(), nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		for range ch {
		}
	}
	c2 := New(provider.Config{BaseURL: srv.URL}, "m", "")
	c2.MaxOutput = 512
	ch, err := c2.Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range ch {
	}
	first, second, third, fourth := <-bodies, <-bodies, <-bodies, <-bodies
	if first.MaxTokens != 512 || first.MaxCompletionTokens != 0 {
		t.Errorf("first request %+v", first)
	}
	if second.MaxTokens != 0 || second.MaxCompletionTokens != 512 {
		t.Errorf("second request %+v", second)
	}
	if third.MaxTokens != 0 || third.MaxCompletionTokens != 512 {
		t.Errorf("third request %+v", third)
	}
	if fourth.MaxTokens != 0 || fourth.MaxCompletionTokens != 512 {
		t.Errorf("fallback was not remembered across clients: %+v", fourth)
	}
}

// A server that rejects stream_options is retried once without it.
func TestStreamFallbackWithoutStreamOptions(t *testing.T) {
	bodies := make(chan chatRequest, 3)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body chatRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("request body: %v", err)
			return
		}
		bodies <- body
		if body.StreamOptions != nil {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"message":"Unsupported parameter: stream_options"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"ok"}}]}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := New(provider.Config{BaseURL: srv.URL}, "m", "")
	ch, err := c.Stream(context.Background(), nil, nil)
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
	if text.String() != "ok" {
		t.Errorf("text %q", text.String())
	}
	first, second := <-bodies, <-bodies
	if first.StreamOptions == nil || second.StreamOptions != nil {
		t.Errorf("stream options first %+v second %+v", first.StreamOptions, second.StreamOptions)
	}
	c2 := New(provider.Config{BaseURL: srv.URL}, "m", "")
	ch, err = c2.Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range ch {
	}
	third := <-bodies
	if third.StreamOptions != nil {
		t.Errorf("fallback was not remembered across clients: %+v", third.StreamOptions)
	}
}

// A server that rejects a reasoning parameter is retried once without it.
func TestStreamFallbackWithoutReasoning(t *testing.T) {
	bodies := make(chan chatRequest, 3)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body chatRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("request body: %v", err)
			return
		}
		bodies <- body
		if body.ReasoningEffort != "" {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"message":"unknown parameter: reasoning_effort"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := New(provider.Config{BaseURL: srv.URL}, "m", "")
	c.ReasoningEffort = "high"
	ch, err := c.Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range ch {
	}
	c2 := New(provider.Config{BaseURL: srv.URL}, "m", "")
	c2.ReasoningEffort = "high"
	ch, err = c2.Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range ch {
	}
	first, second := <-bodies, <-bodies
	if first.ReasoningEffort != "high" || second.ReasoningEffort != "" {
		t.Errorf("efforts first %q second %q", first.ReasoningEffort, second.ReasoningEffort)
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

// A media refusal reports both the media and payload sentinels.
func TestStreamMediaLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		io.WriteString(w, `{"error":{"message":"Request too large: too many images"}}`)
	}))
	defer srv.Close()

	_, err := New(provider.Config{BaseURL: srv.URL}, "m", "key").Stream(context.Background(), nil, nil)
	if !errors.Is(err, agent.ErrMediaLimit) {
		t.Fatalf("error %v is not a media limit", err)
	}
	if !errors.Is(err, agent.ErrContextOverflow) {
		t.Errorf("error %v is not an overflow", err)
	}
	var failure *Error
	if !errors.As(err, &failure) || !failure.MediaLimit || failure.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("failure %+v", failure)
	}
}

// A rate limit reports its status and Retry-After delay for the retry policy.
func TestStreamRateLimitHint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, "slow down")
	}))
	defer srv.Close()

	_, err := New(provider.Config{BaseURL: srv.URL}, "m", "key").Stream(context.Background(), nil, nil)
	var failure *Error
	if !errors.As(err, &failure) {
		t.Fatalf("error %v", err)
	}
	hint := failure.RetryHint()
	if failure.StatusCode != http.StatusTooManyRequests || failure.RetryAfter != 7*time.Second {
		t.Errorf("failure %+v", failure)
	}
	if !hint.Retryable || hint.After != 7*time.Second || hint.Timeout {
		t.Errorf("hint %+v", hint)
	}
}
