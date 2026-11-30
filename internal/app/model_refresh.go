package app

import (
	"context"
	"reflect"
	"time"

	"lingzhu/internal/provider"
)

// modelRefreshInterval is how often a running app checks the providers'
// model catalogs, as OpenCode refreshes its provider lists.
const modelRefreshInterval = 10 * time.Minute

// StartModelRefresh fetches the model lists now and keeps refreshing them
// while the app runs, so metadata such as reasoning efforts stays current
// without reconnecting a provider.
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

// RefreshModels fetches every configured provider's model list in the
// background. A failed or empty fetch keeps the cached list.
func (a *App) RefreshModels() {
	if a.closed {
		return
	}
	for _, cfg := range a.providers {
		if cfg.ModelsURL() == "" || cfg.KeyRequired && a.keys[cfg.ID] == "" {
			continue
		}
		a.refreshModels(cfg.ID)
	}
}

// refreshModels fetches one provider's models, applying them on the UI
// thread. Without a window, as in tests, it fetches at once.
func (a *App) refreshModels(id string) {
	cfg, ok := a.providerByID(id)
	if !ok || cfg.ModelsURL() == "" {
		return
	}
	key := a.keys[id]
	fetch := func() ([]provider.Model, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return a.lister.List(ctx, cfg, key)
	}
	if a.Win == nil {
		if models, err := fetch(); err == nil && len(models) > 0 {
			a.applyModels(id, models)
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
			a.applyModels(id, models)
		})
	}()
}

// applyModels replaces a provider's cached models, keeping the ones the
// user hid and the open settings form in step.
func (a *App) applyModels(id string, models []provider.Model) {
	cfg, ok := a.providerByID(id)
	if !ok {
		return
	}
	merged := keepDisabled(cfg.Models, models)
	merged = a.catalog.Enrich(id, merged)
	if reflect.DeepEqual(cfg.Models, merged) {
		return
	}
	cfg.Models = merged
	if a.store != nil {
		if err := a.store.SaveProvider(cfg); err != nil {
			if a.view.form.id == id {
				a.view.form.err = a.text.ErrSaveSettings() + err.Error()
			}
			return
		}
	}
	a.replaceProvider(cfg)
	if a.view.form.id == id {
		a.view.form.models = append([]provider.Model(nil), cfg.Models...)
		a.view.form.err = ""
	}
}

// keepDisabled carries the models the user hid from the cached list to the
// fetched one.
func keepDisabled(cached, fetched []provider.Model) []provider.Model {
	disabled := map[string]bool{}
	for _, model := range cached {
		if model.Disabled {
			disabled[model.ID] = true
		}
	}
	for i := range fetched {
		if disabled[fetched[i].ID] {
			fetched[i].Disabled = true
		}
	}
	return fetched
}
