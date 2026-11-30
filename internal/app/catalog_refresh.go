package app

import (
	"context"
	"reflect"
	"time"

	"lingzhu/internal/provider"
)

// catalogRefreshInterval is how often the app checks models.dev, which
// changes far less often than a provider's own model list.
const catalogRefreshInterval = 10 * time.Minute

// StartCatalogRefresh downloads models.dev now and keeps it current while
// the app runs, so providers that do not carry reasoning metadata still get
// the catalog's levels.
func (a *App) StartCatalogRefresh() {
	a.stopCatalogRefresh()
	a.RefreshCatalog()
	a.scheduleCatalogRefresh()
}

// scheduleCatalogRefresh runs the next catalog refresh on the UI thread.
func (a *App) scheduleCatalogRefresh() {
	if a.closed || a.Win == nil {
		return
	}
	a.catalogTimer = time.AfterFunc(catalogRefreshInterval, func() {
		a.update(func() {
			if a.closed {
				return
			}
			a.RefreshCatalog()
			a.scheduleCatalogRefresh()
		})
	})
}

// stopCatalogRefresh ends the periodic catalog refresh.
func (a *App) stopCatalogRefresh() {
	if a.catalogTimer != nil {
		a.catalogTimer.Stop()
		a.catalogTimer = nil
	}
}

// RefreshCatalog fetches models.dev in the background, keeping the last
// good catalog when the request fails or returns no change.
func (a *App) RefreshCatalog() {
	if a.closed {
		return
	}
	etag := a.catalogETag
	fetch := func() (*provider.Catalog, string, bool, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		return provider.FetchCatalog(ctx, nil, provider.ModelsDevURL, etag)
	}
	if a.Win == nil {
		catalog, nextETag, notModified, err := fetch()
		if err == nil && !notModified && catalog != nil {
			a.catalogETag = nextETag
			a.applyCatalog(catalog)
		}
		return
	}
	go func() {
		catalog, nextETag, notModified, err := fetch()
		if err != nil || notModified || catalog == nil {
			return
		}
		a.update(func() {
			if a.closed {
				return
			}
			a.catalogETag = nextETag
			a.applyCatalog(catalog)
		})
	}()
}

// applyCatalog merges models.dev's reasoning metadata into the providers'
// cached models that do not carry it themselves.
func (a *App) applyCatalog(catalog *provider.Catalog) {
	if catalog == nil {
		return
	}
	a.catalog = catalog
	for _, cfg := range a.providers {
		models := append([]provider.Model(nil), cfg.Models...)
		models = catalog.Enrich(cfg.ID, models)
		if reflect.DeepEqual(models, cfg.Models) {
			continue
		}
		cfg.Models = models
		if a.store != nil {
			if err := a.store.SaveProvider(cfg); err != nil {
				if a.view.form.id == cfg.ID {
					a.view.form.err = a.text.ErrSaveSettings() + err.Error()
				}
				continue
			}
		}
		a.replaceProvider(cfg)
		if a.view.form.id == cfg.ID {
			a.view.form.models = append([]provider.Model(nil), cfg.Models...)
			a.view.form.err = ""
		}
	}
}
