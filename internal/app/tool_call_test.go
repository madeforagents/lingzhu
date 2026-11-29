package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lingzhu/internal/provider"
)

// A conversation reads a workspace file through a tool call and answers.
func TestToolCallThroughProvider(t *testing.T) {
	workspace := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "hello.txt"), []byte("world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		if requests == 1 {
			if !strings.Contains(string(body), `"tools"`) || !strings.Contains(string(body), `"read"`) {
				t.Errorf("first request has no tools: %s", body)
			}
			io.WriteString(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"read","arguments":"{\"path\":\"hello.txt\"}"}}]}}]}`+"\n\n")
		} else {
			var decoded struct {
				Messages []struct {
					Role       string `json:"role"`
					ToolCallID string `json:"tool_call_id"`
					Content    string `json:"content"`
				} `json:"messages"`
			}
			_ = json.Unmarshal(body, &decoded)
			found := false
			for _, message := range decoded.Messages {
				if message.Role == "tool" && message.ToolCallID == "call_1" && strings.Contains(message.Content, "1: world") {
					found = true
				}
			}
			if !found {
				t.Errorf("second request lacks the tool result: %s", body)
			}
			io.WriteString(w, `data: {"choices":[{"delta":{"content":"It says world."}}]}`+"\n\n")
		}
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	a.replaceProvider(provider.Config{
		ID: "openai", Preset: provider.OpenAI, Name: "OpenAI",
		BaseURL: srv.URL, Models: []provider.Model{{ID: "gpt", Name: "GPT", Tools: true}},
	})
	conv := a.current()
	conv.Workspace = workspace
	conv.ModelProvider = "openai"
	conv.ModelID = "gpt"
	if !a.send(conv, "what does hello.txt say?") {
		t.Fatal("send refused")
	}
	if requests != 2 {
		t.Fatalf("requests %d", requests)
	}
	if len(conv.Messages) != 3 {
		t.Fatalf("messages %+v", conv.Messages)
	}
	toolPart := conv.Messages[1].Parts[0]
	if toolPart.Type != "tool" || !strings.Contains(toolPart.Output, "1: world") {
		t.Errorf("tool part %+v", toolPart)
	}
	if got := conv.Messages[2].Text; got != "It says world." {
		t.Errorf("answer %q", got)
	}
}
