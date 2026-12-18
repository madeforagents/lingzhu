package app

import (
	"context"
	"net/http"
	"time"

	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/storage/credentials"
)

// modelLister reads a provider's models; tests replace it.
type modelLister interface {
	List(ctx context.Context, cfg provider.Config, key string) ([]provider.Model, error)
}

// newLister returns the real model list reader.
func newLister() modelLister {
	return provider.Lister{HTTP: &http.Client{Timeout: 20 * time.Second}}
}

// modelOption is one choice of the conversation model.
type modelOption struct {
	Ref   provider.Ref
	Label string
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

// rememberModel saves ref as the model conversations without one start from.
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

// loadProviderState reads the configured providers and the API keys.
func (a *App) loadProviderState() {
	providers, err := a.store.LoadProviders()
	if err != nil {
		a.loadErr = a.text.ErrLoadSettings() + err.Error()
		return
	}
	a.providers = providers
	a.loadLastModel()
	for _, cfg := range providers {
		key, err := credentials.LoadKey(cfg.ID)
		if err != nil {
			a.loadErr = a.text.ErrLoadKey() + err.Error()
			continue
		}
		if key != "" {
			a.keys[cfg.ID] = key
		}
	}
	rules, err := a.store.LoadPermissionRules()
	if err != nil {
		a.loadErr = a.text.ErrLoadSettings() + err.Error()
		return
	}
	a.ruleBook.load(rules)
}
