package viewmodel

import "lingzhu/internal/locales"

// ReasoningChoice is one effort level offered by a model.
type ReasoningChoice struct {
	Value string
	Label string
}

// ReasoningChoices lists the model default followed by its distinct effort levels.
func ReasoningChoices(efforts []string, text locales.Messages) []ReasoningChoice {
	choices := []ReasoningChoice{{Value: "", Label: text.ReasoningDefault()}}
	seen := map[string]bool{"": true}
	for _, effort := range efforts {
		if seen[effort] {
			continue
		}
		seen[effort] = true
		choices = append(choices, ReasoningChoice{Value: effort, Label: effort})
	}
	return choices
}

// ReasoningLabel names the reasoning level shown by the composer.
func ReasoningLabel(effort string, text locales.Messages) string {
	label := text.ReasoningDefault()
	if effort != "" {
		label = effort
	}
	return text.ReasoningChip(label)
}
