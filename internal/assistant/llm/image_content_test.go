package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
)

// A user message with a picture part goes out as a content array with an image_url piece.
func TestChatContentWithImage(t *testing.T) {
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"seen\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	cfg := provider.Config{BaseURL: srv.URL + "/v1", ChatPath: "/chat/completions", Preset: provider.Custom}
	client := New(cfg, "test", "")
	msg := agent.Message{Role: agent.RoleUser, Text: "what is this?", Done: true, Parts: []agent.Part{
		{Type: agent.PartText, Text: "what is this?"},
		{Type: agent.PartImage, Image: "data:image/jpeg;base64,AAAA"},
	}}
	ch, err := client.Stream(context.Background(), []agent.Message{msg}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range ch {
	}
	var decoded struct {
		Messages []struct {
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	var parts []struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(decoded.Messages[0].Content, &parts); err != nil {
		t.Fatalf("content is not an array: %v (%s)", err, decoded.Messages[0].Content)
	}
	if len(parts) != 2 || parts[0].Type != "text" || parts[1].Type != "image_url" {
		t.Errorf("content parts %+v", parts)
	}
}
