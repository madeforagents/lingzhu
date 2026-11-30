package app

import (
	"context"
	"net/url"
	"strings"
	"time"

	"lingzhu/internal/provider"
	"lingzhu/internal/settings"
)

// openSettings shows the provider dialog on the current model's provider.
func (a *App) openSettings() {
	a.settingsErr = ""
	id := a.view.form.id
	if id == "" {
		id = a.modelRef(a.current()).Provider
	}
	if _, ok := a.providerByID(id); id != "" && !ok {
		id = ""
	}
	if _, ok := provider.PresetByID(provider.PresetID(id)); id != "" && !ok {
		id = ""
	}
	if id == "" && len(a.providers) > 0 {
		id = a.providers[0].ID
	}
	if id == "" {
		id = string(provider.OpenAI)
	}
	a.selectProvider(id)
	a.view.settingsOpen = true
}

// selectProvider fills the dialog with one provider's values.
func (a *App) selectProvider(id string) {
	a.view.form = a.formFor(id)
	a.view.advanced = false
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
			keySet:     a.keys[cfg.ID] != "",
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
	a.view.form = settingsForm{
		preset:     provider.Custom,
		chatPath:   "/chat/completions",
		modelsPath: "/models",
		isNew:      true,
	}
	a.view.advanced = false
	a.settingsErr = ""
}

// saveProvider validates and stores the current form, reporting whether it
// was saved.
func (a *App) saveProvider() bool {
	form := &a.view.form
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
		if err := settings.SaveKey(id, key); err != nil {
			a.settingsErr = a.text.ErrSaveKey() + err.Error()
			return false
		}
		a.keys[id] = key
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
	if err := a.store.SaveProvider(cfg); err != nil {
		a.settingsErr = a.text.ErrSaveSettings() + err.Error()
		return false
	}
	a.replaceProvider(cfg)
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
	if cfg, ok := a.providerByID(a.view.form.id); ok && cfg.ModelsURL() == "" {
		return
	}
	a.refreshProvider(a.view.form.id)
}

// refreshProvider fetches a provider's models in the background.
func (a *App) refreshProvider(id string) {
	cfg, ok := a.providerByID(id)
	if !ok {
		return
	}
	if cfg.ModelsURL() == "" {
		a.view.form.err = a.text.ErrNoModelList()
		return
	}
	if a.store == nil {
		a.openStore()
	}
	if a.store == nil {
		a.view.form.err = a.text.ErrNoDataDir()
		return
	}
	key := a.keys[id]
	if a.view.form.id == id {
		a.view.form.loading = true
		a.view.form.err = ""
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		models, err := a.lister.List(ctx, cfg, key)
		a.update(func() {
			a.finishModels(id, models, err)
		})
	}()
}

// finishModels stores a model list that arrived.
func (a *App) finishModels(id string, models []provider.Model, err error) {
	cfg, ok := a.providerByID(id)
	if !ok {
		if a.view.form.id == id {
			a.view.form.loading = false
		}
		return
	}
	if a.view.form.id == id {
		a.view.form.loading = false
	}
	if err != nil {
		if a.view.form.id == id {
			a.view.form.err = a.text.ErrModels() + err.Error()
		}
		return
	}
	cfg.Models = models
	if a.store != nil {
		if saveErr := a.store.SaveProvider(cfg); saveErr != nil {
			if a.view.form.id == id {
				a.view.form.err = a.text.ErrSaveSettings() + saveErr.Error()
			}
			return
		}
	}
	a.replaceProvider(cfg)
	if a.view.form.id == id {
		a.view.form.models = append([]provider.Model(nil), models...)
		a.view.form.err = ""
	}
}

// disconnectProvider forgets a built-in provider's key and configuration.
func (a *App) disconnectProvider() {
	id := a.view.form.id
	if id == "" {
		return
	}
	if err := settings.DeleteKey(id); err != nil {
		a.settingsErr = a.text.ErrDeleteKey() + err.Error()
		return
	}
	delete(a.keys, id)
	if a.store != nil {
		if err := a.store.DeleteProvider(id); err != nil {
			a.settingsErr = a.text.ErrSaveSettings() + err.Error()
			return
		}
	}
	a.removeProvider(id)
	a.view.form = a.formFor(id)
	a.settingsErr = ""
}

// deleteCustomProvider removes a custom provider after the user confirms.
func (a *App) deleteCustomProvider() {
	form := &a.view.form
	if form.preset != provider.Custom || form.id == "" {
		return
	}
	if !form.confirmDelete {
		form.confirmDelete = true
		return
	}
	id := form.id
	if err := settings.DeleteKey(id); err != nil {
		a.settingsErr = a.text.ErrDeleteKey() + err.Error()
		return
	}
	delete(a.keys, id)
	if a.store != nil {
		if err := a.store.DeleteProvider(id); err != nil {
			a.settingsErr = a.text.ErrSaveSettings() + err.Error()
			return
		}
	}
	a.removeProvider(id)
	a.beginAddProvider()
	a.settingsErr = ""
}

// setModelDisabled stores whether a provider's model appears in the model
// pickers.
func (a *App) setModelDisabled(id string, disabled bool) {
	cfg, ok := a.providerByID(a.view.form.id)
	if !ok {
		return
	}
	found := false
	for i := range cfg.Models {
		if cfg.Models[i].ID != id {
			continue
		}
		if cfg.Models[i].Disabled == disabled {
			return
		}
		cfg.Models[i].Disabled = disabled
		found = true
		break
	}
	if !found {
		return
	}
	if a.store != nil {
		if err := a.store.SaveProvider(cfg); err != nil {
			a.settingsErr = a.text.ErrSaveSettings() + err.Error()
			return
		}
	}
	a.replaceProvider(cfg)
	a.view.form.models = append([]provider.Model(nil), cfg.Models...)
	a.settingsErr = ""
}
