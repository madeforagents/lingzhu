package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/llm"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/ui/viewmodel"
)

// setConversationModel applies a model choice and remembers it as the default for new conversations.
func (a *App) setConversationModel(convID uint64, ref provider.Ref) bool {
	conv := a.conversation(convID)
	if conv == nil {
		return false
	}
	conv.ModelProvider = ref.Provider
	conv.ModelID = ref.Model
	a.dropUnsupportedReasoning(conv)
	a.saveChats()
	a.rememberModel(ref)
	a.touch()
	return true
}

// modelRef is the model that answers conv: its own choice, the model the user chose last, or the first model the configured providers offer.
func (a *App) modelRef(conv *agent.Conversation) provider.Ref {
	if conv != nil && conv.ModelProvider != "" && conv.ModelID != "" {
		return provider.Ref{Provider: conv.ModelProvider, Model: conv.ModelID}
	}
	if a.availableModel(a.lastModel) {
		return a.lastModel
	}
	return a.firstModelRef()
}

// modelFor returns what answers conv's next message, or nil when no model is configured.
func (a *App) modelFor(conv *agent.Conversation) agent.Model {
	ref := a.modelRef(conv)
	if ref.Provider == "" || ref.Model == "" {
		return nil
	}
	cfg, ok := a.providerByID(ref.Provider)
	if !ok {
		return nil
	}
	client := llm.New(cfg, ref.Model, a.keys[ref.Provider])
	if conv != nil {
		client.Headers = cfg.Headers(conv.SessionID)
		client.ReasoningEffort = a.reasoningEffort(conv)
	}
	return client
}

// hasModel reports whether conv has a usable model.
func (a *App) hasModel(conv *agent.Conversation) bool {
	return a.modelFor(conv) != nil
}

// modelSupportsTools reports whether conv's model can call tools.
func (a *App) modelSupportsTools(conv *agent.Conversation) bool {
	ref := a.modelRef(conv)
	if ref.Provider == "" || ref.Model == "" {
		return false
	}
	cfg, ok := a.providerByID(ref.Provider)
	if !ok {
		return false
	}
	model, ok := cfg.Model(ref.Model)
	if !ok {
		return true
	}
	return model.Tools
}

// modelLimits returns the context window and output limit of conv's model, or zeros when its provider does not list them.
func (a *App) modelLimits(conv *agent.Conversation) (contextWindow, maxOutput int) {
	ref := a.modelRef(conv)
	cfg, ok := a.providerByID(ref.Provider)
	if !ok {
		return 0, 0
	}
	if model, ok := cfg.Model(ref.Model); ok {
		return model.ContextWindow, model.MaxOutput
	}
	return 0, 0
}

// modelLabel names what answers conv, or says that no model is available.
func (a *App) modelLabel(conv *agent.Conversation) string {
	ref := a.modelRef(conv)
	cfg, _ := a.providerByID(ref.Provider)
	return viewmodel.ModelLabel(cfg, ref, a.text)
}

// modelName is the provider-qualified label of a model.
func (a *App) modelName(ref provider.Ref) string {
	cfg, _ := a.providerByID(ref.Provider)
	return viewmodel.ModelName(cfg, ref)
}

// modelError says a model request's failure in the interface's language.
func (a *App) modelError(err error) string {
	return viewmodel.ModelError(err, a.text)
}
