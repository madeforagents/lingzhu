package agent

import (
	"strings"
	"testing"
)

// The prompt lists environment secret names and scopes, guides request_secret, and never carries values.
func TestSystemPromptSecrets(t *testing.T) {
	prompt := withEnvSecrets(systemPrompt("", []ToolDef{{Name: "shell"}, {Name: "request_secret"}}, ""), "- API_KEY (project)\n- TOKEN (global)")
	for _, want := range []string{
		"Use request_secret", "Never ask the user to paste a secret",
		"# Environment secrets", "- API_KEY (project)", "- TOKEN (global)",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}
	if plain := withEnvSecrets("base", ""); plain != "base" {
		t.Errorf("empty secrets changed prompt: %q", plain)
	}
}

// SendOptions.Secrets reaches the request the model sees.
func TestSendSecretsInPrompt(t *testing.T) {
	conv := NewConversation(1)
	model := &captureModel{}
	if !conv.Send("hi", SendOptions{Model: model, Secrets: "- API_KEY (project)"}) {
		t.Fatal("send refused")
	}
	if got := systemText(model.requests[0]); !strings.Contains(got, "# Environment secrets") || !strings.Contains(got, "- API_KEY (project)") {
		t.Errorf("request lacks secrets list: %q", got)
	}
}
