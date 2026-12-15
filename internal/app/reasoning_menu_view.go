package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo/ui"
)

// reasoningChoices lists the levels the composer offers: the model's default first, then the efforts its catalog names.
func (a *App) reasoningChoices(conv *agent.Conversation) []viewmodel.ReasoningChoice {
	return viewmodel.ReasoningChoices(a.reasoningEfforts(conv), a.text)
}

// reasoningLabel names conv's reasoning level for the composer chip.
func (a *App) reasoningLabel(conv *agent.Conversation) string {
	return viewmodel.ReasoningLabel(a.reasoningEffort(conv), a.text)
}

// reasoningMenu lists the levels the composer offers and remembers the choice in the conversation.
func (a *App) reasoningMenu(conv *agent.Conversation) func(*ui.Menu) {
	return func(m *ui.Menu) {
		current := a.reasoningEffort(conv)
		for _, choice := range a.reasoningChoices(conv) {
			components.MenuRadioItem(m, choice.Label, "", current == choice.Value, func() {
				a.chooseReasoning(conv, choice.Value)
			})
		}
	}
}
