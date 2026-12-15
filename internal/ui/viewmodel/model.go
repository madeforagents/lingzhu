package viewmodel

import (
	"errors"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/llm"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/locales"
)

// ModelLabel names the model a conversation uses or explains that none is available.
func ModelLabel(cfg provider.Config, ref provider.Ref, text locales.Messages) string {
	if ref.Provider == "" || ref.Model == "" {
		return text.NoModelsHint()
	}
	if cfg.ID == "" {
		return text.ModelUnavailable()
	}
	if model, ok := cfg.Model(ref.Model); ok {
		if model.Name != "" {
			return model.Name
		}
		return model.ID
	}
	return ref.Model
}

// ModelName returns the provider-qualified label of a model.
func ModelName(cfg provider.Config, ref provider.Ref) string {
	if cfg.ID == "" {
		return ref.Model
	}
	name := cfg.Name
	if name == "" {
		name = cfg.ID
	}
	if model, ok := cfg.Model(ref.Model); ok && model.Name != "" {
		return name + " · " + model.Name
	}
	return name + " · " + ref.Model
}

// ModelError maps a model request failure to localized interface text.
func ModelError(err error, text locales.Messages) string {
	if errors.Is(err, agent.ErrContentFilter) {
		return text.ModelContentFilter()
	}
	if errors.Is(err, agent.ErrOutputLimit) {
		return text.ModelOutputLimit()
	}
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
