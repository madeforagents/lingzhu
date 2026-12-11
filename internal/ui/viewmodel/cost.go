package viewmodel

import (
	"fmt"

	"lingzhu/internal/assistant/agent"
)

// FormatCost words a price in USD, finer for small amounts.
func FormatCost(cost float64) string {
	if cost <= 0 {
		return ""
	}
	if cost < 0.1 {
		return fmt.Sprintf("$%.4f", cost)
	}
	return fmt.Sprintf("$%.2f", cost)
}

// MessageCostLabel is the price of one assistant message's model calls, or empty when unpriced.
func MessageCostLabel(m *agent.Message) string {
	if m == nil || m.Meta == nil {
		return ""
	}
	return FormatCost(m.Meta.Cost)
}

// TotalCostLabel is the price of a whole conversation so far, or empty when nothing is priced.
func TotalCostLabel(conv *agent.Conversation) string {
	if conv == nil {
		return ""
	}
	total := 0.0
	for _, m := range conv.Messages {
		if m.Meta != nil {
			total += m.Meta.Cost
		}
	}
	return FormatCost(total)
}
