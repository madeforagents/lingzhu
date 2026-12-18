package app

import "lingzhu/internal/assistant/provider"

// providerState holds configured providers, API keys, refresh status and the last chosen model.
type providerState struct {
	providers      []provider.Config
	keys           map[string]string
	providerStatus map[string]providerStatus
	lastModel      provider.Ref
}

// newProviderState makes empty provider state.
func newProviderState() providerState {
	return providerState{
		keys:           map[string]string{},
		providerStatus: map[string]providerStatus{},
	}
}

// providerKeySet reports whether a provider has a key.
func (p *providerState) providerKeySet(id string) bool {
	return p.keys[id] != ""
}

// firstProviderID is the first configured provider, or empty.
func (p *providerState) firstProviderID() string {
	if len(p.providers) == 0 {
		return ""
	}
	return p.providers[0].ID
}

// providerByID returns a configured provider.
func (p *providerState) providerByID(id string) (provider.Config, bool) {
	for _, cfg := range p.providers {
		if cfg.ID == id {
			return cfg, true
		}
	}
	return provider.Config{}, false
}

// replaceProvider adds or replaces a configured provider.
func (p *providerState) replaceProvider(next provider.Config) {
	for i, cfg := range p.providers {
		if cfg.ID == next.ID {
			p.providers[i] = next
			return
		}
	}
	p.providers = append(p.providers, next)
}

// removeProvider forgets a configured provider.
func (p *providerState) removeProvider(id string) {
	out := p.providers[:0]
	for _, cfg := range p.providers {
		if cfg.ID == id {
			continue
		}
		out = append(out, cfg)
	}
	p.providers = out
}

// modelOptions lists every model the configured providers offer.
func (p *providerState) modelOptions() []modelOption {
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
		cfg, ok := p.providerByID(string(preset.ID))
		if !ok {
			continue
		}
		for _, model := range cfg.Models {
			add(cfg, model)
		}
	}
	for _, cfg := range p.providers {
		if cfg.Preset != provider.Custom {
			continue
		}
		for _, model := range cfg.Models {
			add(cfg, model)
		}
	}
	return out
}

// availableModel reports whether a configured provider still offers ref.
func (p *providerState) availableModel(ref provider.Ref) bool {
	if ref.Provider == "" || ref.Model == "" {
		return false
	}
	cfg, ok := p.providerByID(ref.Provider)
	if !ok {
		return false
	}
	model, ok := cfg.Model(ref.Model)
	return ok && !model.Disabled
}

// firstModelRef is the model a conversation without a choice uses.
func (p *providerState) firstModelRef() provider.Ref {
	if options := p.modelOptions(); len(options) > 0 {
		return options[0].Ref
	}
	return provider.Ref{}
}

// setProviderStatus records a provider's current refresh state.
func (p *providerState) setProviderStatus(id string, loading bool, message string) {
	if p.providerStatus == nil {
		p.providerStatus = map[string]providerStatus{}
	}
	p.providerStatus[id] = providerStatus{loading: loading, err: message}
}

// clearProviderStatus forgets a provider's refresh state.
func (p *providerState) clearProviderStatus(id string) {
	delete(p.providerStatus, id)
}
