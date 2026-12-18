package app

import (
	"slices"

	"lingzhu/internal/assistant/agent"
)

// reasoningEfforts returns the levels conv's model accepts, in the order its provider lists them and, when it lists none, the catalog's.
func (a *App) reasoningEfforts(conv *agent.Conversation) []string {
	ref := a.modelRef(conv)
	if ref.Provider == "" || ref.Model == "" {
		return nil
	}
	cfg, ok := a.providerByID(ref.Provider)
	if !ok {
		return nil
	}
	model, ok := cfg.Model(ref.Model)
	if !ok {
		return nil
	}
	if len(model.ReasoningEfforts) > 0 {
		return model.ReasoningEfforts
	}
	return a.catalog.Lookup(cfg.ID, model.ID)
}

// reasoningEffort returns the effort to send with conv's request: its choice when its model accepts it, and empty for the model's default.
func (a *App) reasoningEffort(conv *agent.Conversation) string {
	if conv == nil {
		return ""
	}
	if slices.Contains(a.reasoningEfforts(conv), conv.ReasoningEffort) {
		return conv.ReasoningEffort
	}
	return ""
}

// hasReasoning reports whether conv's model offers reasoning levels, so the composer shows them.
func (a *App) hasReasoning(conv *agent.Conversation) bool {
	return len(a.reasoningEfforts(conv)) > 0
}

// chooseReasoning sets conv's reasoning level and saves it. A level its model does not accept leaves the model's default.
func (a *App) chooseReasoning(conv *agent.Conversation, level string) {
	conv.ReasoningEffort = ""
	if level != "" && slices.Contains(a.reasoningEfforts(conv), level) {
		conv.ReasoningEffort = level
	}
	a.saveChats()
	a.touchScopes(scopeChat | scopeSidebar)
}

// dropUnsupportedReasoning clears a level the conversation's model no longer accepts, as after switching models.
func (a *App) dropUnsupportedReasoning(conv *agent.Conversation) {
	if conv.ReasoningEffort != "" && !slices.Contains(a.reasoningEfforts(conv), conv.ReasoningEffort) {
		conv.ReasoningEffort = ""
	}
}
