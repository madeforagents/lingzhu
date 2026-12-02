package app

import (
	"context"
	"reflect"
	"time"

	"lingzhu/internal/assistant/provider"
)

// modelRefreshInterval is how often a running app checks the providers' model catalogs, as OpenCode refreshes its provider lists.
const modelRefreshInterval = 10 * time.Minute

// StartModelRefresh fetches the model lists now and keeps refreshing them while the app runs, so metadata such as reasoning efforts stays current without reconnecting a provider.
func (a *App) StartModelRefresh() {
	a.stopModelRefresh()
	a.RefreshModels()
	a.scheduleModelRefresh()
}

// scheduleModelRefresh runs the next refresh on the UI thread.
func (a *App) scheduleModelRefresh() {
	if a.closed || a.Win == nil {
		return
	}
	a.modelTimer = time.AfterFunc(modelRefreshInterval, func() {
		a.update(func() {
			if a.closed {
				return
			}
			a.RefreshModels()
			a.scheduleModelRefresh()
		})
	})
}

// stopModelRefresh ends the periodic refresh, as closing the app does.
func (a *App) stopModelRefresh() {
	if a.modelTimer != nil {
		a.modelTimer.Stop()
		a.modelTimer = nil
	}
}

// RefreshModels fetches every configured provider's model list in the background. A failed or empty fetch keeps the cached list.
func (a *App) RefreshModels() {
	if a.closed {
		return
	}
	for _, cfg := range a.providers {
		if cfg.ModelsURL() == "" || cfg.KeyRequired && a.keys[cfg.ID] == "" {
			continue
		}
		a.refreshModels(cfg)
	}
}

// refreshModels fetches one provider's models, applying them on the UI thread. Without a window, as in tests, it fetches at once.
func (a *App) refreshModels(cfg provider.Config) {
	key := a.keys[cfg.ID]
	fetch := func() ([]provider.Model, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return a.lister.List(ctx, cfg, key)
	}
	if a.Win == nil {
		if models, err := fetch(); err == nil && len(models) > 0 {
			a.applyModels(cfg, key, models)
		}
		return
	}
	go func() {
		models, err := fetch()
		if err != nil || len(models) == 0 {
			return
		}
		a.update(func() {
			if a.closed {
				return
			}
			a.applyModels(cfg, key, models)
		})
	}()
}

// applyModels replaces a provider's cached models, keeping the ones the user hid and the open settings form in step. A result fetched with a provider or key that has since changed is dropped.
func (a *App) applyModels(expected provider.Config, key string, models []provider.Model) {
	cfg, ok := a.providerByID(expected.ID)
	if !ok || !cfg.SameEndpoint(expected) || a.keys[cfg.ID] != key {
		return
	}
	merged := provider.KeepDisabled(cfg.Models, models)
	if reflect.DeepEqual(cfg.Models, merged) {
		a.setProviderStatus(cfg.ID, false, "")
		return
	}
	cfg.Models = merged
	if a.store != nil {
		if err := a.store.SaveProvider(cfg); err != nil {
			a.setProviderStatus(cfg.ID, false, a.text.ErrSaveSettings()+err.Error())
			return
		}
	}
	a.replaceProvider(cfg)
	a.setProviderStatus(cfg.ID, false, "")
}
