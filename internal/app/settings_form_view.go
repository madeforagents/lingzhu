package app

import (
	"net/url"
	"strings"

	"lingzhu/internal/assistant/provider"
)

// settingsView is the provider settings dialog's state: whether it is open, which provider it edits, and that provider's values.
type settingsView struct {
	open     bool
	form     settingsForm
	advanced bool
}

// settingsForm is the provider settings dialog's values while it is open.
type settingsForm struct {
	id         string
	preset     provider.PresetID
	name       string
	baseURL    string
	chatPath   string
	modelsPath string
	key        string
	keySet     bool
	models     []provider.Model

	loading       bool
	err           string
	isNew         bool
	confirmDelete bool
}

// openSettings shows the provider dialog on the current model's provider.
func (a *App) openSettings() {
	a.settingsErr = ""
	id := a.view.settings.form.id
	if id == "" {
		id = a.modelRef(a.current()).Provider
	}
	if _, ok := a.providerByID(id); id != "" && !ok {
		id = ""
	}
	if _, ok := provider.PresetByID(provider.PresetID(id)); id != "" && !ok {
		id = ""
	}
	if id == "" {
		id = a.firstProviderID()
	}
	if id == "" {
		id = string(provider.OpenAI)
	}
	a.selectProvider(id)
	a.view.settings.open = true
}

// selectProvider fills the dialog with one provider's values.
func (a *App) selectProvider(id string) {
	a.view.settings.form = a.formFor(id)
	a.view.settings.advanced = false
	a.settingsErr = ""
}

// formFor builds the form values for a provider, configured or not.
func (a *App) formFor(id string) settingsForm {
	if cfg, ok := a.providerByID(id); ok {
		form := settingsForm{
			id:         cfg.ID,
			preset:     cfg.Preset,
			name:       cfg.Name,
			baseURL:    cfg.BaseURL,
			chatPath:   cfg.ChatPath,
			modelsPath: cfg.ModelsPath,
			models:     append([]provider.Model(nil), cfg.Models...),
			keySet:     a.providerKeySet(cfg.ID),
		}
		return form
	}
	if preset, ok := provider.PresetByID(provider.PresetID(id)); ok {
		form := settingsForm{
			id:         id,
			preset:     preset.ID,
			name:       preset.Name,
			baseURL:    preset.BaseURL,
			chatPath:   preset.ChatPath,
			modelsPath: preset.ModelsPath,
		}
		return form
	}
	return settingsForm{id: id}
}

// beginAddProvider starts an empty custom provider form.
func (a *App) beginAddProvider() {
	a.view.settings.form = settingsForm{
		preset:     provider.Custom,
		chatPath:   "/chat/completions",
		modelsPath: "/models",
		isNew:      true,
	}
	a.view.settings.advanced = false
	a.settingsErr = ""
}

// saveProvider validates and stores the current form, reporting whether it was saved.
func (a *App) saveProvider() bool {
	form := &a.view.settings.form
	name := strings.TrimSpace(form.name)
	base := strings.TrimSpace(form.baseURL)
	if form.preset == provider.Custom && name == "" {
		a.settingsErr = a.text.ErrProviderName()
		return false
	}
	if base == "" {
		a.settingsErr = a.text.ErrBaseURL()
		return false
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		a.settingsErr = a.text.ErrBaseURL()
		return false
	}
	preset, _ := provider.PresetByID(form.preset)
	if preset.KeyRequired && !form.keySet && strings.TrimSpace(form.key) == "" {
		a.settingsErr = a.text.ErrKeyRequired()
		return false
	}
	if a.dataDir == "" {
		a.settingsErr = a.text.ErrNoDataDir()
		return false
	}
	if err := a.openStore(); err != nil {
		a.settingsErr = a.text.ErrSaveSettings() + err.Error()
		return false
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
			return false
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
		return false
	}
	form.id = id
	form.preset = cfg.Preset
	form.name = cfg.Name
	form.baseURL = cfg.BaseURL
	form.chatPath = cfg.ChatPath
	form.modelsPath = cfg.ModelsPath
	form.isNew = false
	form.confirmDelete = false
	form.err = ""
	a.settingsErr = ""
	return true
}

// connectProvider saves the form and refreshes its models.
func (a *App) connectProvider() {
	if !a.saveProvider() {
		return
	}
	if cfg, ok := a.providerByID(a.view.settings.form.id); ok && cfg.ModelsURL() == "" {
		return
	}
	a.refreshProvider(a.view.settings.form.id)
}

// disconnectProvider forgets a built-in provider's key and configuration.
func (a *App) disconnectProvider() {
	id := a.view.settings.form.id
	if id == "" {
		return
	}
	if !a.deleteProvider(id) {
		return
	}
	a.view.settings.form = a.formFor(id)
	a.settingsErr = ""
}

// deleteCustomProvider removes a custom provider after the user confirms.
func (a *App) deleteCustomProvider() {
	form := &a.view.settings.form
	if form.preset != provider.Custom || form.id == "" {
		return
	}
	if !form.confirmDelete {
		form.confirmDelete = true
		return
	}
	if !a.deleteProvider(form.id) {
		return
	}
	a.beginAddProvider()
	a.settingsErr = ""
}

// setModelDisabled stores whether a provider's model appears in the model pickers.
func (a *App) setModelDisabled(id string, disabled bool) {
	cfg, ok := a.setProviderModelDisabled(a.view.settings.form.id, id, disabled)
	if !ok {
		return
	}
	a.view.settings.form.models = append([]provider.Model(nil), cfg.Models...)
	a.settingsErr = ""
}

// settingsLoading marks the selected provider's form busy or idle.
func (a *App) settingsLoading(id string, loading bool) {
	if a.view.settings.form.id == id {
		a.view.settings.form.loading = loading
	}
}

// settingsError shows an error on the selected provider's form.
func (a *App) settingsError(id, message string) {
	if a.view.settings.form.id == id {
		a.view.settings.form.err = message
	}
}

// settingsModels shows a provider's fresh model list on the selected form.
func (a *App) settingsModels(id string, models []provider.Model) {
	if a.view.settings.form.id == id {
		a.view.settings.form.models = append([]provider.Model(nil), models...)
		a.view.settings.form.err = ""
	}
}
