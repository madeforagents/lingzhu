package app

import (
	"strings"

	"lingzhu/internal/assistant/agent"
)

// hiddenToolsFor returns built-in tools hidden for conv's model, as OpenCode's model policy does.
func (a *App) hiddenToolsFor(conv *agent.Conversation) []string {
	return hiddenToolsForModel(a.modelRef(conv).Model)
}

// hiddenToolsForModel hides edit and write on GPT-5+ models, which edit with patch, and hides patch on other models.
func hiddenToolsForModel(model string) []string {
	if model == "" {
		return nil
	}
	id := strings.ToLower(model)
	if strings.Contains(id, "gpt-") && !strings.Contains(id, "oss") && !strings.Contains(id, "gpt-4") {
		return []string{"edit", "write"}
	}
	return []string{"patch"}
}
