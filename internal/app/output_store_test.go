package app

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/agent"
)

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
	result, err := exec.Execute(ctx, agent.ToolCall{
		ID: "call_1", Name: "shell", Arguments: `{"command":"` + longOutputCommand() + `"}`,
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
