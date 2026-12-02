package app

import (
	"net/url"
	"strings"

	"lingzhu/internal/assistant/provider"
)

// providerForm is the provider configuration draft the settings dialog edits.
type providerForm struct {
	id         string
	preset     provider.PresetID
	name       string
	baseURL    string
	chatPath   string
	modelsPath string
	key        string
	keySet     bool
	models     []provider.Model
	isNew      bool
}

// providerStatus is the runtime state of a provider's model refresh.
type providerStatus struct {
	loading bool
	err     string
}

// providerFormFor builds a provider draft from configured values or preset defaults.
func (a *App) providerFormFor(id string) providerForm {
	if cfg, ok := a.providerByID(id); ok {
		return providerForm{
			id:         cfg.ID,
			preset:     cfg.Preset,
			name:       cfg.Name,
			baseURL:    cfg.BaseURL,
			chatPath:   cfg.ChatPath,
			modelsPath: cfg.ModelsPath,
			models:     append([]provider.Model(nil), cfg.Models...),
			keySet:     a.providerKeySet(cfg.ID),
		}
	}
	if preset, ok := provider.PresetByID(provider.PresetID(id)); ok {
		return providerForm{
			id:         id,
			preset:     preset.ID,
			name:       preset.Name,
			baseURL:    preset.BaseURL,
			chatPath:   preset.ChatPath,
			modelsPath: preset.ModelsPath,
		}
	}
	return providerForm{id: id}
}

// saveProviderForm validates and stores a provider draft, returning the normalized draft.
func (a *App) saveProviderForm(form providerForm) (providerForm, bool) {
	name := strings.TrimSpace(form.name)
	base := strings.TrimSpace(form.baseURL)
	if form.preset == provider.Custom && name == "" {
		a.settingsErr = a.text.ErrProviderName()
		return form, false
	}
	if base == "" {
		a.settingsErr = a.text.ErrBaseURL()
		return form, false
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		a.settingsErr = a.text.ErrBaseURL()
		return form, false
	}
	preset, _ := provider.PresetByID(form.preset)
	if preset.KeyRequired && !form.keySet && strings.TrimSpace(form.key) == "" {
		a.settingsErr = a.text.ErrKeyRequired()
		return form, false
	}
	if a.dataDir == "" {
		a.settingsErr = a.text.ErrNoDataDir()
		return form, false
	}
	if err := a.openStore(); err != nil {
		a.settingsErr = a.text.ErrSaveSettings() + err.Error()
		return form, false
	}
	id := form.id
	if form.isNew || id == "" {
		if form.preset == provider.Custom {
			id = provider.NewCustomID()
		} else {
			id = string(form.preset)
		}
	}
	key := strings.TrimSpace(form.key)
	if key != "" {
		if !a.saveProviderKey(id, key) {
			return form, false
		}
		form.keySet = true
		form.key = ""
	}
	cfg := provider.Config{
		ID:          id,
		Preset:      form.preset,
		Name:        name,
		BaseURL:     base,
		ChatPath:    strings.TrimSpace(form.chatPath),
		ModelsPath:  strings.TrimSpace(form.modelsPath),
		KeyRequired: preset.KeyRequired,
		Models:      append([]provider.Model(nil), form.models...),
	}
	if cfg.Name == "" {
		cfg.Name = preset.Name
	}
	if cfg.ChatPath == "" {
		cfg.ChatPath = "/chat/completions"
	}
	if !a.storeProvider(cfg) {
		return form, false
	}
	form.id = id
	form.preset = cfg.Preset
	form.name = cfg.Name
	form.baseURL = cfg.BaseURL
	form.chatPath = cfg.ChatPath
	form.modelsPath = cfg.ModelsPath
	form.models = append([]provider.Model(nil), cfg.Models...)
	form.isNew = false
	a.settingsErr = ""
	a.clearProviderStatus(id)
	return form, true
}

// connectProviderForm saves a provider draft and starts refreshing its models.
func (a *App) connectProviderForm(form providerForm) (providerForm, bool) {
	form, ok := a.saveProviderForm(form)
	if !ok {
		return form, false
	}
	if cfg, ok := a.providerByID(form.id); ok && cfg.ModelsURL() != "" {
		a.refreshProvider(form.id)
	}
	return form, true
}

// disconnectProviderForm deletes a provider and returns its reset draft.
func (a *App) disconnectProviderForm(id string) (providerForm, bool) {
	if id == "" {
		return a.providerFormFor(id), false
	}
	if !a.deleteProvider(id) {
		return a.providerFormFor(id), false
	}
	a.settingsErr = ""
	a.clearProviderStatus(id)
	return a.providerFormFor(id), true
}

// setProviderStatus records a provider's current refresh state.
func (a *App) setProviderStatus(id string, loading bool, message string) {
	if a.providerStatus == nil {
		a.providerStatus = map[string]providerStatus{}
	}
	a.providerStatus[id] = providerStatus{loading: loading, err: message}
}

// clearProviderStatus forgets a provider's refresh state.
func (a *App) clearProviderStatus(id string) {
	delete(a.providerStatus, id)
}
