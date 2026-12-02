package app

import (
	"lingzhu/internal/assistant/agent"

	"github.com/egoist/mygo/ui"
)

// reasoningChoice is one level the composer offers, empty for the model's default.
type reasoningChoice struct {
	value string
	label string
}

// reasoningChoices lists the levels the composer offers: the model's default first, then the efforts its catalog names.
func (a *App) reasoningChoices(conv *agent.Conversation) []reasoningChoice {
	choices := []reasoningChoice{{value: "", label: a.text.ReasoningDefault()}}
	seen := map[string]bool{"": true}
	for _, effort := range a.reasoningEfforts(conv) {
		if seen[effort] {
			continue
		}
		seen[effort] = true
		choices = append(choices, reasoningChoice{value: effort, label: effort})
	}
	return choices
}

// reasoningLabel names conv's reasoning level for the composer chip.
func (a *App) reasoningLabel(conv *agent.Conversation) string {
	label := a.text.ReasoningDefault()
	if effort := a.reasoningEffort(conv); effort != "" {
		label = effort
	}
	return a.text.ReasoningChip(label)
}

// reasoningMenu lists the levels the composer offers and remembers the choice in the conversation.
func (a *App) reasoningMenu(conv *agent.Conversation) func(*ui.Menu) {
	return func(m *ui.Menu) {
		current := a.reasoningEffort(conv)
		for _, choice := range a.reasoningChoices(conv) {
			if m.Item(choice.label).Radio(current == choice.value).Chosen() {
				a.chooseReasoning(conv, choice.value)
			}
		}
	}
}
