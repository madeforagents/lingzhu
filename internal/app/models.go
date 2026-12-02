package app

import (
	"errors"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/llm"
	"lingzhu/internal/assistant/provider"
)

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

// modelLimits returns the context window and output limit of conv's model, or zeros when its provider does not list them.
func (a *App) modelLimits(conv *agent.Conversation) (contextWindow, maxOutput int) {
	ref := a.modelRef(conv)
	cfg, ok := a.providerByID(ref.Provider)
	if !ok {
		return 0, 0
	}
	for _, model := range cfg.Models {
		if model.ID == ref.Model {
			return model.ContextWindow, model.MaxOutput
		}
	}
	return 0, 0
}

// modelLabel names what answers conv, or says that no model is available.
func (a *App) modelLabel(conv *agent.Conversation) string {
	ref := a.modelRef(conv)
	if ref.Provider == "" || ref.Model == "" {
		return a.text.NoModelsHint()
	}
	cfg, ok := a.providerByID(ref.Provider)
	if !ok {
		return a.text.ModelUnavailable()
	}
	for _, model := range cfg.Models {
		if model.ID == ref.Model {
			if model.Name != "" {
				return model.Name
			}
			return model.ID
		}
	}
	return ref.Model
}

// modelName is the provider-qualified label of a model.
func (a *App) modelName(ref provider.Ref) string {
	if cfg, ok := a.providerByID(ref.Provider); ok {
		name := cfg.Name
		if name == "" {
			name = cfg.ID
		}
		for _, model := range cfg.Models {
			if model.ID == ref.Model {
				if model.Name != "" {
					return name + " · " + model.Name
				}
				break
			}
		}
		return name + " · " + ref.Model
	}
	return ref.Model
}

// modelError says a model request's failure in the interface's language.
func (a *App) modelError(err error) string {
	text := a.text
	var model *llm.Error
	if !errors.As(err, &model) {
		return err.Error()
	}
	switch model.Kind {
	case llm.ErrStatus:
		return text.ModelStatus(model.Status, model.Body)
	case llm.ErrParse:
		return text.ModelParse(model.Err.Error())
	case llm.ErrServer:
		return text.ModelServer(model.Message)
	case llm.ErrIdle:
		return text.ModelIdle()
	default:
		return text.ModelRead(model.Err.Error())
	}
}
