package app

import (
	"slices"

	"lingzhu/internal/agent"

	"github.com/egoist/mygo/ui"
)

// reasoningChoice is one level the composer offers, empty for the model's
// default.
type reasoningChoice struct {
	value string
	label string
}

// reasoningEfforts returns the levels conv's model accepts, in the order its
// provider lists them and, when it lists none, the catalog's.
func (a *App) reasoningEfforts(conv *agent.Conversation) []string {
	ref := a.modelRef(conv)
	if ref.Provider == "" || ref.Model == "" {
		return nil
	}
	cfg, ok := a.providerByID(ref.Provider)
	if !ok {
		return nil
	}
	for _, model := range cfg.Models {
		if model.ID != ref.Model {
			continue
		}
		if len(model.ReasoningEfforts) > 0 {
			return model.ReasoningEfforts
		}
		return a.catalog.Lookup(cfg.ID, model.ID)
	}
	return nil
}

// reasoningChoices lists the levels the composer offers: the model's default
// first, then the efforts its catalog names.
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

// reasoningEffort returns the effort to send with conv's request: its choice
// when its model accepts it, and empty for the model's default.
func (a *App) reasoningEffort(conv *agent.Conversation) string {
	if conv == nil {
		return ""
	}
	if slices.Contains(a.reasoningEfforts(conv), conv.ReasoningEffort) {
		return conv.ReasoningEffort
	}
	return ""
}

// hasReasoning reports whether conv's model offers reasoning levels, so the
// composer shows them.
func (a *App) hasReasoning(conv *agent.Conversation) bool {
	return len(a.reasoningEfforts(conv)) > 0
}

// reasoningLabel names conv's reasoning level for the composer chip.
func (a *App) reasoningLabel(conv *agent.Conversation) string {
	label := a.text.ReasoningDefault()
	if effort := a.reasoningEffort(conv); effort != "" {
		label = effort
	}
	return a.text.ReasoningChip(label)
}

// reasoningMenu lists the levels the composer offers and remembers the
// choice in the conversation.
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

// chooseReasoning sets conv's reasoning level and saves it. A level its
// model does not accept leaves the model's default.
func (a *App) chooseReasoning(conv *agent.Conversation, level string) {
	conv.ReasoningEffort = ""
	if level != "" && slices.Contains(a.reasoningEfforts(conv), level) {
		conv.ReasoningEffort = level
	}
	a.saveChats()
}

// dropUnsupportedReasoning clears a level the conversation's model no longer
// accepts, as after switching models.
func (a *App) dropUnsupportedReasoning(conv *agent.Conversation) {
	if conv.ReasoningEffort != "" && !slices.Contains(a.reasoningEfforts(conv), conv.ReasoningEffort) {
		conv.ReasoningEffort = ""
	}
}
