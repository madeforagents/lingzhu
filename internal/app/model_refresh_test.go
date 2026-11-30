package app

import (
	"testing"

	"lingzhu/internal/provider"
)

// RefreshModels replaces the cached catalog and keeps the models the user
// hid.
func TestRefreshModels(t *testing.T) {
	a := newTestApp(t)
	a.providers[0].ModelsPath = "/models"
	a.providers[0].Models[0].Disabled = true
	lister := &fakeLister{
		models: []provider.Model{
			{ID: "test", Name: "Test", Tools: true, ReasoningEfforts: []string{"low", "high", "max"}},
			{ID: "other", Name: "Other", Tools: true},
		},
		called: make(chan struct{}),
	}
	a.lister = lister
	a.RefreshModels()
	if cfg, _ := a.providerByID("test"); len(cfg.Models) != 2 {
		t.Fatalf("models %+v", cfg.Models)
	} else if cfg.Models[0].ID != "test" || !cfg.Models[0].Disabled ||
		len(cfg.Models[0].ReasoningEfforts) != 3 || cfg.Models[1].ID != "other" {
		t.Errorf("refreshed models %+v", cfg.Models)
	}
}

// A model list fetched from a provider that has since changed is dropped.
func TestApplyModelsDropsStaleConfig(t *testing.T) {
	a := newTestApp(t)
	stale := a.providers[0]
	a.providers[0].BaseURL = "http://127.0.0.1:1/v1"
	a.applyModels(stale, "", []provider.Model{{ID: "old", Name: "Old", Tools: true}})
	cfg, _ := a.providerByID("test")
	if len(cfg.Models) != 1 || cfg.Models[0].ID != "test" {
		t.Errorf("models after a stale refresh: %+v", cfg.Models)
	}
}

// An empty catalog leaves the cached models in place.
func TestRefreshModelsKeepsCache(t *testing.T) {
	a := newTestApp(t)
	a.providers[0].ModelsPath = "/models"
	a.lister = &fakeLister{called: make(chan struct{})}
	a.RefreshModels()
	if cfg, _ := a.providerByID("test"); len(cfg.Models) != 1 || cfg.Models[0].ID != "test" {
		t.Errorf("models after an empty refresh: %+v", cfg.Models)
	}
}
