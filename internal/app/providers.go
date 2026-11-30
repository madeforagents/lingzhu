package app

import (
	"context"
	"net/http"
	"time"

	"lingzhu/internal/agent"
	"lingzhu/internal/provider"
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
	a.dropUnsupportedReasoning(conv)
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
