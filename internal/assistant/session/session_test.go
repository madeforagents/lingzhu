package session

import (
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
)

// Model lists keep the caller's provider first and omit disabled models.
func TestModels(t *testing.T) {
	providers := []provider.Config{
		{ID: "openai", Name: "OpenAI", Models: []provider.Model{
			{ID: "gpt-x", Name: "GPT X"},
			{ID: "gpt-off", Name: "GPT Off", Disabled: true},
		}},
		{ID: "deepseek", Name: "DeepSeek", Models: []provider.Model{
			{ID: "deepseek-chat", Name: "DeepSeek Chat"},
		}},
	}
	text := Models(providers, "deepseek", "", "", 0, 0)
	own := strings.Index(text, "deepseek/deepseek-chat")
	other := strings.Index(text, "openai/gpt-x")
	if own < 0 || other < 0 || own > other {
		t.Errorf("own provider not first: %q", text)
	}
	if strings.Contains(text, "gpt-off") {
		t.Errorf("disabled model listed: %q", text)
	}
	if filtered := Models(providers, "deepseek", "gpt x", "", 0, 0); !strings.Contains(filtered, "openai/gpt-x") || strings.Contains(filtered, "deepseek") {
		t.Errorf("filtered list: %q", filtered)
	}
}

// Read renders the messages around an anchor, page bounds and direction.
func TestReadWindow(t *testing.T) {
	conv := &agent.Conversation{ID: 1, Messages: []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "one"},
		{ID: 2, Role: agent.RoleAssistant, Text: "two"},
		{ID: 3, Role: agent.RoleUser, Text: "three"},
		{ID: 4, Role: agent.RoleAssistant, Text: "four"},
	}}
	if text, err := Read(conv, "ses", 0, "", 2, false); err != nil || !strings.Contains(text, "4 |") || strings.Contains(text, "2 |") {
		t.Errorf("newest %q err %v", text, err)
	}
	if text, err := Read(conv, "ses", 3, "before", 1, false); err != nil || !strings.Contains(text, "2 |") || strings.Contains(text, "3 |") {
		t.Errorf("before %q err %v", text, err)
	}
	if _, err := Read(conv, "ses", 99, "", 2, false); err == nil {
		t.Error("unknown anchor accepted")
	}
}

// Search orders sessions newest first and filters by terms.
func TestSearch(t *testing.T) {
	now := time.Now()
	older := &agent.Conversation{ID: 1, Messages: []*agent.Message{{Text: "alpha note"}}}
	newer := &agent.Conversation{ID: 2, Messages: []*agent.Message{{Text: "beta note"}}}
	text := Search([]Candidate{
		{ID: "old", Title: "Old", Updated: now.Add(-time.Hour), Conv: older},
		{ID: "new", Title: "New", Updated: now, Conv: newer},
	}, nil, 20, 0)
	if strings.Index(text, "new") > strings.Index(text, "old") {
		t.Errorf("newer session not first: %q", text)
	}
	filtered := Search([]Candidate{
		{ID: "old", Title: "Old", Updated: now.Add(-time.Hour), Conv: older},
		{ID: "new", Title: "New", Updated: now, Conv: newer},
	}, []string{"alpha"}, 20, 0)
	if !strings.Contains(filtered, "old") || strings.Contains(filtered, "new") {
		t.Errorf("filtered search: %q", filtered)
	}
}
