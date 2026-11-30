package agent

import (
	"strings"
	"testing"
)

// A workspace's instructions join the system prompt.
func TestSystemPromptInstructions(t *testing.T) {
	prompt := systemPrompt(t.TempDir(), []ToolDef{{Name: "shell"}, {Name: "edit"}, {Name: "question"}}, "Instructions from: AGENTS.md\nUse tabs.")
	for _, want := range []string{"Lingzhu", "Prefer dedicated tools", "oldString", "Project instructions", "Use tabs.", "question tool"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}
	if prompt := systemPrompt("", nil, ""); strings.Contains(prompt, "oldString") || strings.Contains(prompt, "question tool") {
		t.Errorf("prompt guides tools it does not have:\n%s", prompt)
	}
}
