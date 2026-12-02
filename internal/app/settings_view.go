package app

import (
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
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
			Preset:    preset.ID,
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
			Preset:    cfg.Preset,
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
func (a *App) settingsDialog(c *ui.Context) {
	f := &a.view.settings.form
	models := f.models
	if cfg, ok := a.providerByID(f.id); ok {
		models = cfg.Models
	}
	views.SettingsDialog(c, views.SettingsProps{
		Open:        &a.view.settings.open,
		Text:        a.text,
		Entries:     a.providerEntries(),
		SelectedID:  f.id,
		Preset:      f.preset,
		Title:       a.providerTitle(),
		Description: a.providerDescription(),
		KeyOptional: !a.providerPreset().KeyRequired,
		Form: views.SettingsForm{
			Name:       &f.name,
			BaseURL:    &f.baseURL,
			ChatPath:   &f.chatPath,
			ModelsPath: &f.modelsPath,
			Key:        &f.key,
			Advanced:   &a.view.settings.advanced,
		},
		Models:        models,
		Loading:       a.providerStatus[f.id].loading,
		IsNew:         f.isNew,
		ConfirmDelete: f.confirmDelete,
		Connected:     a.providerConnected(),
		Message:       a.providerMessage(),
		OnSelect:      a.selectProvider,
		OnAdd:         a.beginAddProvider,
		OnConnect:     a.connectProvider,
		OnDisconnect:  a.disconnectProvider,
		OnDelete:      a.deleteCustomProvider,
		OnToggleModel: a.setModelDisabled,
	})
}

// providerTitle names the selected provider.
func (a *App) providerTitle() string {
	if a.view.settings.form.isNew {
		return a.text.AddProvider()
	}
	if a.view.settings.form.name != "" {
		return a.view.settings.form.name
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
	default:
		return a.text.CustomProviderDescription()
	}
}
