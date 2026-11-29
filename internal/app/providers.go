package app

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"lingzhu/internal/agent"
	"lingzhu/internal/provider"
	"lingzhu/internal/settings"
)

// modelLister reads a provider's models; tests replace it.
type modelLister interface {
	List(ctx context.Context, cfg provider.Config, key string) ([]provider.Model, error)
}

// newLister returns the real model list reader.
func newLister() modelLister {
	return provider.Lister{HTTP: &http.Client{Timeout: 20 * time.Second}}
}

// providerEntry is one row of the provider list.
type providerEntry struct {
	ID        string
	Name      string
	Preset    provider.PresetID
	Connected bool
	Custom    bool
}

// providerEntries lists the built-in providers and the custom providers.
func (a *App) providerEntries() []providerEntry {
	var out []providerEntry
	for _, preset := range provider.Presets() {
		cfg, configured := a.providerByID(string(preset.ID))
		connected := configured && (!preset.KeyRequired || a.keys[string(preset.ID)] != "")
		entry := providerEntry{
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
		out = append(out, providerEntry{
			ID:        cfg.ID,
			Name:      cfg.Name,
			Preset:    cfg.Preset,
			Connected: true,
			Custom:    true,
		})
	}
	return out
}

// providerByID returns a configured provider.
func (a *App) providerByID(id string) (provider.Config, bool) {
	for _, cfg := range a.providers {
		if cfg.ID == id {
			return cfg, true
		}
	}
	return provider.Config{}, false
}

// replaceProvider adds or replaces a configured provider.
func (a *App) replaceProvider(next provider.Config) {
	for i, cfg := range a.providers {
		if cfg.ID == next.ID {
			a.providers[i] = next
			return
		}
	}
	a.providers = append(a.providers, next)
}

// removeProvider forgets a configured provider.
func (a *App) removeProvider(id string) {
	out := a.providers[:0]
	for _, cfg := range a.providers {
		if cfg.ID == id {
			continue
		}
		out = append(out, cfg)
	}
	a.providers = out
}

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

// modelOption is one choice of the conversation model.
type modelOption struct {
	Ref   provider.Ref
	Label string
}

// modelOptions lists every model the configured providers offer.
func (a *App) modelOptions() []modelOption {
	var out []modelOption
	seen := map[provider.Ref]bool{}
	add := func(cfg provider.Config, model provider.Model) {
		ref := provider.Ref{Provider: cfg.ID, Model: model.ID}
		if ref.Model == "" || model.Disabled || seen[ref] {
			return
		}
		seen[ref] = true
		name := model.Name
		if name == "" {
			name = model.ID
		}
		providerName := cfg.Name
		if providerName == "" {
			providerName = cfg.ID
		}
		out = append(out, modelOption{Ref: ref, Label: providerName + " · " + name})
	}
	for _, preset := range provider.Presets() {
		cfg, ok := a.providerByID(string(preset.ID))
		if !ok {
			continue
		}
		for _, model := range cfg.Models {
			add(cfg, model)
		}
	}
	for _, cfg := range a.providers {
		if cfg.Preset != provider.Custom {
			continue
		}
		for _, model := range cfg.Models {
			add(cfg, model)
		}
	}
	return out
}

// loadLastModel reads the model the user chose last.
func (a *App) loadLastModel() {
	if a.store == nil {
		return
	}
	ref, err := a.store.LoadLastModel()
	if err != nil {
		a.loadErr = a.text.ErrLoadSettings() + err.Error()
		return
	}
	a.lastModel = ref
}

// rememberModel saves ref as the model conversations without one start
// from.
func (a *App) rememberModel(ref provider.Ref) {
	if ref.Provider == "" || ref.Model == "" {
		return
	}
	a.lastModel = ref
	if a.dataDir == "" {
		return
	}
	if err := a.openStore(); err != nil {
		a.settingsErr = a.text.ErrSaveSettings() + err.Error()
		return
	}
	if err := a.store.SaveLastModel(ref); err != nil {
		a.settingsErr = a.text.ErrSaveSettings() + err.Error()
	}
}

// availableModel reports whether a configured provider still offers ref.
func (a *App) availableModel(ref provider.Ref) bool {
	if ref.Provider == "" || ref.Model == "" {
		return false
	}
	cfg, ok := a.providerByID(ref.Provider)
	if !ok {
		return false
	}
	for _, model := range cfg.Models {
		if model.ID == ref.Model && !model.Disabled {
			return true
		}
	}
	return false
}

// firstModelRef is the model a conversation without a choice uses.
func (a *App) firstModelRef() provider.Ref {
	if options := a.modelOptions(); len(options) > 0 {
		return options[0].Ref
	}
	return provider.Ref{}
}

// openModelPicker shows the conversation's model choices.
func (a *App) openModelPicker(conv *agent.Conversation) {
	a.view.modelPickerOpen = true
	a.view.modelPickerConv = conv.ID
	a.view.modelPickerRef = a.modelRef(conv)
}

// chooseModel applies the model picker's choice to its conversation.
func (a *App) chooseModel(ref provider.Ref) {
	conv := a.conversation(a.view.modelPickerConv)
	if conv == nil {
		a.view.modelPickerOpen = false
		return
	}
	conv.ModelProvider = ref.Provider
	conv.ModelID = ref.Model
	a.saveChats()
	a.rememberModel(ref)
	a.view.modelPickerOpen = false
}

// conversation returns the conversation with id.
func (a *App) conversation(id uint64) *agent.Conversation {
	for _, conv := range a.chats {
		if conv.ID == id {
			return conv
		}
	}
	return nil
}
