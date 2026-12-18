package app

import (
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/ui/views"
)

// providerEntries lists the built-in providers and the custom providers.
func (a *App) providerEntries() []views.ProviderEntry {
	var out []views.ProviderEntry
	for _, preset := range provider.Presets() {
		cfg, configured := a.providerByID(string(preset.ID))
		connected := configured && (!preset.KeyRequired || a.providerKeySet(string(preset.ID)))
		entry := views.ProviderEntry{
			ID:        string(preset.ID),
			Name:      preset.Name,
			Preset:    viewmodel.PresetID(preset.ID),
			Connected: connected,
		}
		if configured && cfg.Name != "" {
			entry.Name = cfg.Name
		}
		out = append(out, entry)
	}
	for _, cfg := range a.providers {
		if cfg.Preset != provider.Custom {
			continue
		}
		out = append(out, views.ProviderEntry{
			ID:        cfg.ID,
			Name:      cfg.Name,
			Preset:    viewmodel.PresetID(cfg.Preset),
			Connected: true,
			Custom:    true,
		})
	}
	return out
}

// providerMessage is what the settings dialog reports: the last action's error, then the provider's refresh error, then a load error.
func (a *App) providerMessage() string {
	if a.settingsErr != "" {
		return a.settingsErr
	}
	if status := a.providerStatus[a.view.settings.form.id]; status.err != "" {
		return status.err
	}
	return a.loadErr
}

// providerPreset is the built-in defaults of the selected provider.
func (a *App) providerPreset() provider.Preset {
	preset, _ := provider.PresetByID(a.view.settings.form.preset)
	return preset
}

// providerConnected reports whether the selected provider is ready to use.
func (a *App) providerConnected() bool {
	id := a.view.settings.form.id
	if _, ok := a.providerByID(id); !ok {
		return false
	}
	if a.providerPreset().KeyRequired {
		return a.providerKeySet(id)
	}
	return true
}

// settingsDialog draws the provider and model settings over the window while open.
func (a *App) settingsDialog() {
	views.SettingsDialog(views.SettingsProps{
		Rev:  a.view.settingsRev,
		Open: a.view.settings.open,
		Text: a.text,
		Entries: func() []views.ProviderEntry {
			a.view.settingsRev.Get()
			return a.providerEntries()
		},
		SelectedID:  func() string { return a.view.settings.form.id },
		Preset:      func() viewmodel.PresetID { return viewmodel.PresetID(a.view.settings.form.preset) },
		Title:       a.providerTitle,
		Description: a.providerDescription,
		KeyOptional: func() bool { return !a.providerPreset().KeyRequired },
		Form: views.SettingsForm{
			Name:       a.view.settings.name,
			BaseURL:    a.view.settings.baseURL,
			ChatPath:   a.view.settings.chatPath,
			ModelsPath: a.view.settings.models,
			Key:        a.view.settings.key,
			Advanced:   a.view.settings.advanced,
		},
		Models: func() []viewmodel.ProviderModel {
			a.view.settingsRev.Get()
			var models []provider.Model
			if cfg, ok := a.providerByID(a.view.settings.form.id); ok {
				models = cfg.Models
			} else {
				models = a.view.settings.form.models
			}
			out := make([]viewmodel.ProviderModel, len(models))
			for i, model := range models {
				out[i] = viewmodel.ProviderModel{ID: model.ID, Name: model.Name, Disabled: model.Disabled}
			}
			return out
		},
		Loading:       func() bool { return a.providerStatus[a.view.settings.form.id].loading },
		IsNew:         func() bool { return a.view.settings.form.isNew },
		ConfirmDelete: func() bool { return a.view.settings.form.confirmDelete },
		Connected:     a.providerConnected,
		Message:       a.providerMessage,
		OnSelect:      a.selectProvider,
		OnAdd:         a.beginAddProvider,
		OnConnect:     a.connectProvider,
		OnDisconnect:  a.disconnectProvider,
		OnDelete:      a.deleteCustomProvider,
		OnToggleModel: a.setModelDisabled,
		ManualModel:   a.view.settings.manualModel,
		OnAddModel:    a.addManualModel,
	})
}

// providerTitle names the selected provider.
func (a *App) providerTitle() string {
	a.view.settingsRev.Get()
	if a.view.settings.form.isNew {
		return a.text.AddProvider()
	}
	if name := a.view.settings.name.Get(); name != "" {
		return name
	}
	return a.providerPreset().Name
}

// providerDescription names what the selected provider offers, in the style of opencode's provider notes.
func (a *App) providerDescription() string {
	switch a.view.settings.form.preset {
	case provider.OpenAI:
		return a.text.OpenAIDescription()
	case provider.DeepSeek:
		return a.text.DeepSeekDescription()
	case provider.OpenCodeGo:
		return a.text.OpenCodeGoDescription()
	case provider.Ollama:
		return a.text.OllamaDescription()
	case provider.LMStudio:
		return a.text.LmStudioDescription()
	case provider.OpenRouter:
		return a.text.OpenRouterDescription()
	case provider.Groq:
		return a.text.GroqDescription()
	case provider.Mistral:
		return a.text.MistralDescription()
	default:
		return a.text.CustomProviderDescription()
	}
}
