package tool

import (
	"strings"
	"testing"

	"lingzhu/internal/agent"
)

// A long output is cut, its full text is kept, and a shell's ending stays on the row.
func TestClipOutputKeepsFullText(t *testing.T) {
	runtime := NewRuntime(t.TempDir(), "ses_test", nil)
	kept := ""
	runtime.SetOutputSaver(func(text string) (string, error) {
		kept = text
		return "out_1", nil
	})
	full := strings.Repeat("line\n", 3000) + "(exit code 2)"
	result := runtime.clip(agent.ToolResult{Output: full})
	if !result.Truncated || result.OutputID != "out_1" {
		t.Fatalf("result %+v", result)
	}
	if !strings.Contains(result.Output, "output truncated") ||
		!strings.Contains(result.Output, "(exit code 2)") ||
		!strings.Contains(result.Output, "full output kept") {
		t.Errorf("preview %q", result.Output)
	}
	if kept != full {
		t.Errorf("kept output is %d bytes, want %d", len(kept), len(full))
	}
}

// A short output is left alone.
func TestClipOutputKeepsShortText(t *testing.T) {
	runtime := NewRuntime(t.TempDir(), "ses_test", nil)
	runtime.SetOutputSaver(func(text string) (string, error) { return "out_1", nil })
	result := runtime.clip(agent.ToolResult{Output: "ok\n"})
	if result.Truncated || result.OutputID != "" || result.Output != "ok\n" {
		t.Errorf("result %+v", result)
	}
}

// A single very long line is cut without splitting a character.
func TestClipOutputLongLine(t *testing.T) {
	runtime := NewRuntime(t.TempDir(), "ses_test", nil)
	runtime.SetOutputSaver(func(text string) (string, error) { return "out_1", nil })
	result := runtime.clip(agent.ToolResult{Output: strings.Repeat("灵", maxOutputBytes)})
	if !result.Truncated {
		t.Fatal("not truncated")
	}
	if !strings.Contains(result.Output, "output truncated") {
		t.Errorf("preview %q", result.Output)
	}
}
