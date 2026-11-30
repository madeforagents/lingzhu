package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A workspace's AGENTS.md joins the system prompt.
func TestSystemPromptInstructions(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("Use tabs.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	prompt := systemPrompt(dir, []ToolDef{{Name: "shell"}, {Name: "edit"}, {Name: "question"}})
	for _, want := range []string{"Lingzhu", "Prefer dedicated tools", "oldString", "Project instructions", "Use tabs.", "question tool"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}
	if prompt := systemPrompt("", nil); strings.Contains(prompt, "oldString") || strings.Contains(prompt, "question tool") {
		t.Errorf("prompt guides tools it does not have:\n%s", prompt)
	}
}
