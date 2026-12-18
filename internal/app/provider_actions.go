package app

import (
	"context"
	"time"

	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/storage/credentials"
)

// saveProviderKey stores a provider's key and keeps it in memory.
func (a *App) saveProviderKey(id, key string) bool {
	if err := credentials.SaveKey(id, key); err != nil {
		a.settingsErr = a.text.ErrSaveKey() + err.Error()
		return false
	}
	a.keys[id] = key
	return true
}

// storeProvider saves a provider configuration and replaces the one in memory.
func (a *App) storeProvider(cfg provider.Config) bool {
	if err := a.openStore(); err != nil {
		a.settingsErr = a.text.ErrSaveSettings() + err.Error()
		return false
	}
	if err := a.store.SaveProvider(cfg); err != nil {
		a.settingsErr = a.text.ErrSaveSettings() + err.Error()
		return false
	}
	a.replaceProvider(cfg)
	return true
}

// deleteProvider forgets a provider's key and configuration.
func (a *App) deleteProvider(id string) bool {
	if err := credentials.DeleteKey(id); err != nil {
		a.settingsErr = a.text.ErrDeleteKey() + err.Error()
		return false
	}
	delete(a.keys, id)
	if a.store != nil {
		if err := a.store.DeleteProvider(id); err != nil {
			a.settingsErr = a.text.ErrSaveSettings() + err.Error()
			return false
		}
	}
	a.removeProvider(id)
	a.clearProviderStatus(id)
	return true
}

// setProviderModelDisabled stores whether a provider's model appears in the model pickers.
func (a *App) setProviderModelDisabled(providerID, modelID string, disabled bool) (provider.Config, bool) {
	cfg, ok := a.providerByID(providerID)
	if !ok {
		return provider.Config{}, false
	}
	found := false
	for i := range cfg.Models {
		if cfg.Models[i].ID != modelID {
			continue
		}
		if cfg.Models[i].Disabled == disabled {
			return provider.Config{}, false
		}
		cfg.Models[i].Disabled = disabled
		found = true
		break
	}
	if !found {
		return provider.Config{}, false
	}
	if a.store != nil {
		if err := a.store.SaveProvider(cfg); err != nil {
			a.settingsErr = a.text.ErrSaveSettings() + err.Error()
			return provider.Config{}, false
		}
	}
	a.replaceProvider(cfg)
	return cfg, true
}

// refreshProvider fetches a provider's models in the background.
func (a *App) refreshProvider(id string) {
	cfg, ok := a.providerByID(id)
	if !ok {
		return
	}
	if cfg.ModelsURL() == "" {
		a.setProviderStatus(id, false, a.text.ErrNoModelList())
		return
	}
	if a.store == nil {
		a.openStore()
	}
	if a.store == nil {
		a.setProviderStatus(id, false, a.text.ErrNoDataDir())
		return
	}
	key := a.keys[id]
	a.setProviderStatus(id, true, "")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		models, err := a.lister.List(ctx, cfg, key)
		a.postEvent(providerModelsEvent{cfg: cfg, key: key, models: models, err: err})
	}()
}

// finishModels stores a model list that arrived.
func (a *App) finishModels(expected provider.Config, key string, models []provider.Model, err error) {
	if _, ok := a.providerByID(expected.ID); !ok {
		a.setProviderStatus(expected.ID, false, "")
		return
	}
	if err != nil {
		a.setProviderStatus(expected.ID, false, a.text.ErrModels()+err.Error())
		return
	}
	a.setProviderStatus(expected.ID, false, "")
	a.applyModels(expected, key, models)
}
