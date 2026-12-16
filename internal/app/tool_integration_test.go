package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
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

// A call whose output is cut keeps its full text in the database, which the view copies from.
func TestToolOutputKeptInStore(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	conv := &agent.Conversation{Workspace: t.TempDir(), SessionID: "ses_test"}
	exec := a.toolRuntime(conv)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	args, err := json.Marshal(map[string]string{"command": longOutputCommand()})
	if err != nil {
		t.Fatal(err)
	}
	result, err := exec.Execute(ctx, agent.ToolCall{
		ID: "call_1", Name: "shell", Arguments: string(args),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Truncated || result.OutputID == "" {
		t.Fatalf("result %d bytes, truncated %v, id %q", len(result.Output), result.Truncated, result.OutputID)
	}
	full := a.outputText(result.OutputID)
	if len(full) <= len(result.Output) {
		t.Errorf("kept %d bytes, the preview is %d", len(full), len(result.Output))
	}
	if !strings.Contains(result.Output, "full output kept") {
		t.Errorf("preview %q", result.Output)
	}
}

// longOutputCommand prints more than a tool result keeps inline.
func longOutputCommand() string {
	if runtime.GOOS == "windows" {
		return `for /L %i in (1,1,3000) do @echo 0123456789012345678901234567890123456789`
	}
	return `awk 'BEGIN { for (i = 0; i < 3000; i++) print "0123456789012345678901234567890123456789" }'`
}
