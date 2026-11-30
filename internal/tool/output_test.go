package tool

import (
	"os"
	"strings"
	"testing"

	"lingzhu/internal/agent"
)

// A long output is cut, its full text is saved, and a shell's ending stays
// on the row.
func TestClipOutputSavesFullText(t *testing.T) {
	dir := t.TempDir()
	runtime := NewRuntime(dir, "ses_test", nil)
	runtime.SetOutputDir(t.TempDir())
	full := strings.Repeat("line\n", 3000) + "(exit code 2)"
	result := runtime.clip(agent.ToolResult{Output: full})
	if !result.Truncated || result.OutputPath == "" {
		t.Fatalf("result %+v", result)
	}
	if !strings.Contains(result.Output, "output truncated") ||
		!strings.Contains(result.Output, "(exit code 2)") ||
		!strings.Contains(result.Output, "full output saved to") {
		t.Errorf("preview %q", result.Output)
	}
	saved, err := os.ReadFile(result.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(saved) != full {
		t.Errorf("saved output is %d bytes, want %d", len(saved), len(full))
	}
}

// A short output is left alone.
func TestClipOutputKeepsShortText(t *testing.T) {
	runtime := NewRuntime(t.TempDir(), "ses_test", nil)
	runtime.SetOutputDir(t.TempDir())
	result := runtime.clip(agent.ToolResult{Output: "ok\n"})
	if result.Truncated || result.OutputPath != "" || result.Output != "ok\n" {
		t.Errorf("result %+v", result)
	}
}

// A single very long line is cut without splitting a character.
func TestClipOutputLongLine(t *testing.T) {
	runtime := NewRuntime(t.TempDir(), "ses_test", nil)
	runtime.SetOutputDir(t.TempDir())
	result := runtime.clip(agent.ToolResult{Output: strings.Repeat("灵", maxOutputBytes)})
	if !result.Truncated {
		t.Fatal("not truncated")
	}
	if !strings.Contains(result.Output, "output truncated") {
		t.Errorf("preview %q", result.Output)
	}
}
