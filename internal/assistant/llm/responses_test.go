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
)

// responsesServer records request bodies and replies with body.
func responsesServer(t *testing.T, body string, bodies *[]string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Errorf("path %s", r.URL.Path)
		}
		data, _ := io.ReadAll(r.Body)
		*bodies = append(*bodies, string(data))
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server
}

// collectChunks drains a chunk channel.
func collectChunks(t *testing.T, ch <-chan agent.Chunk) []agent.Chunk {
	t.Helper()
	var out []agent.Chunk
	for chunk := range ch {
		out = append(out, chunk)
	}
	return out
}

// A Responses stream carries text, one tool call, and the final usage.
func TestResponsesStream(t *testing.T) {
	body := "data: {\"type\":\"response.output_item.added\",\"output_index\":0,\"item\":{\"type\":\"function_call\",\"call_id\":\"call_1\",\"name\":\"read\",\"arguments\":\"\"}}\n\n" +
		"data: {\"type\":\"response.function_call_arguments.delta\",\"output_index\":0,\"delta\":\"{\\\"path\\\":\\\"a.go\\\"}\"}\n\n" +
		"data: {\"type\":\"response.output_item.done\",\"output_index\":0,\"item\":{\"type\":\"function_call\",\"call_id\":\"call_1\",\"name\":\"read\",\"arguments\":\"{\\\"path\\\":\\\"a.go\\\"}\"}}\n\n" +
		"data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n\n" +
		"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_1\",\"model\":\"gpt-5-mini\",\"status\":\"completed\",\"output\":[],\"usage\":{\"input_tokens\":11,\"output_tokens\":3,\"output_tokens_details\":{\"reasoning_tokens\":2}}}}\n\n"
	var bodies []string
	server := responsesServer(t, body, &bodies)
	client := &ResponsesClient{BaseURL: server.URL + "/v1", Model: "gpt-5-mini", APIKey: "k"}
	ch, err := client.Stream(context.Background(), []agent.Message{
		{Role: agent.RoleUser, Text: "hi"},
	}, []agent.ToolDef{{Name: "read", Parameters: json.RawMessage(`{"type":"object"}`)}})
	if err != nil {
		t.Fatal(err)
	}
	chunks := collectChunks(t, ch)
	var text, args string
	var meta *agent.ResponseMeta
	for _, chunk := range chunks {
		if chunk.Err != nil {
			t.Fatalf("chunk err %v", chunk.Err)
		}
		text += chunk.Text
		if chunk.ToolCall != nil {
			args += chunk.ToolCall.Arguments
		}
		if chunk.Response != nil {
			meta = chunk.Response
		}
	}
	if text != "hello" || args != `{"path":"a.go"}` {
		t.Errorf("text %q args %q", text, args)
	}
	if meta == nil || meta.ID != "resp_1" || meta.Finish != "tool-calls" || meta.Tokens == nil || meta.Tokens.Input != 11 || meta.Tokens.Reasoning != 2 {
		t.Errorf("meta %+v", meta)
	}
	if !strings.Contains(bodies[0], `"type":"function"`) || !strings.Contains(bodies[0], `"name":"read"`) {
		t.Errorf("request %s", bodies[0])
	}
}

// A native window is replayed verbatim ahead of the recent messages.
func TestResponsesReplaysNativeWindow(t *testing.T) {
	body := "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_2\",\"model\":\"gpt-5-mini\",\"status\":\"completed\",\"output\":[],\"usage\":{\"input_tokens\":5,\"output_tokens\":1}}}\n\n"
	var bodies []string
	server := responsesServer(t, body, &bodies)
	client := &ResponsesClient{BaseURL: server.URL + "/v1", Model: "gpt-5-mini", APIKey: "k"}
	ch, err := client.Stream(context.Background(), []agent.Message{
		{Role: agent.RoleSystem, NativeItems: []json.RawMessage{json.RawMessage(`{"type":"compaction","id":"cmp_1","encrypted_content":"sekrit"}`)}},
		{Role: agent.RoleUser, Text: "next question"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	collectChunks(t, ch)
	if !strings.Contains(bodies[0], "sekrit") || !strings.Contains(bodies[0], "next question") {
		t.Errorf("request %s", bodies[0])
	}
}

// CompactNative sends the trigger and keeps the checkpoint behind the retained user messages.
func TestResponsesCompactNative(t *testing.T) {
	body := "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_3\",\"model\":\"gpt-5-mini\",\"status\":\"completed\",\"output\":[{\"type\":\"compaction\",\"id\":\"cmp_9\",\"encrypted_content\":\"blob\"}],\"usage\":{\"input_tokens\":20,\"output_tokens\":4}}}\n\n"
	var bodies []string
	server := responsesServer(t, body, &bodies)
	client := &ResponsesClient{BaseURL: server.URL + "/v1", Model: "gpt-5-mini", APIKey: "k"}
	window, usage, err := client.CompactNative(context.Background(), []agent.Message{
		{Role: agent.RoleUser, Text: "first"},
		{Role: agent.RoleAssistant, Text: "answer"},
		{Role: agent.RoleUser, Text: "second"},
	}, nil, 10_000)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(bodies[0], "compaction_trigger") {
		t.Errorf("request %s has no trigger", bodies[0])
	}
	if len(window) != 3 {
		t.Fatalf("window %s", window)
	}
	if !strings.Contains(string(window[0]), "first") || !strings.Contains(string(window[1]), "second") || !strings.Contains(string(window[2]), "blob") {
		t.Errorf("window %s", window)
	}
	if usage == nil || usage.Input != 20 || usage.Output != 4 {
		t.Errorf("usage %+v", usage)
	}
}

// A refused request reports its overflow to the caller.
func TestResponsesOverflowError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"error":{"message":"Your input exceeds the context window","code":"context_length_exceeded"}}`)
	}))
	defer server.Close()
	client := &ResponsesClient{BaseURL: server.URL + "/v1", Model: "gpt-5-mini", APIKey: "k"}
	_, err := client.Stream(context.Background(), []agent.Message{{Role: agent.RoleUser, Text: "hi"}}, nil)
	if err == nil {
		t.Fatal("stream ran")
	}
	if modelErr, ok := errors.AsType[*Error](err); !ok || !modelErr.Overflow {
		t.Errorf("err %v", err)
	}
}
