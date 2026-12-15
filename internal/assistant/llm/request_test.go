package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
)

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
