package app

import (
	"testing"

	"lingzhu/internal/llm"
	"lingzhu/internal/provider"
)

// models.dev's reasoning metadata fills a provider model that did not carry
// any, and a prefix in a custom provider's model ID finds the catalog entry.
func TestApplyCatalog(t *testing.T) {
	a := newTestApp(t)
	catalog, err := provider.ParseCatalog([]byte(`{
		"test":{"id":"test","models":{
			"test":{"id":"test","reasoning":true,"reasoning_options":[{"type":"effort","values":["low","max"]}]}
		}},
		"opencode-go":{"id":"opencode-go","models":{
			"prefixed":{"id":"prefixed","reasoning":true,"reasoning_options":[{"type":"effort","values":["high","max"]}]}
		}}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	a.providers[0].Models = append(a.providers[0].Models, provider.Model{
		ID: "opencode-go/prefixed", Name: "Prefixed", Tools: true,
	})
	a.applyCatalog(catalog)
	cfg, _ := a.providerByID("test")
	if len(cfg.Models) != 2 {
		t.Fatalf("models %+v", cfg.Models)
	}
	if !cfg.Models[0].Reasoning || len(cfg.Models[0].ReasoningEfforts) != 2 ||
		cfg.Models[0].ReasoningEfforts[1] != "max" {
		t.Errorf("catalog model %+v", cfg.Models[0])
	}
	if !cfg.Models[1].Reasoning || len(cfg.Models[1].ReasoningEfforts) != 2 ||
		cfg.Models[1].ReasoningEfforts[0] != "high" {
		t.Errorf("prefixed model %+v", cfg.Models[1])
	}
	conv := a.current()
	conv.ModelProvider = "test"
	conv.ModelID = "test"
	conv.ReasoningEffort = "max"
	client, ok := a.modelFor(conv).(*llm.Client)
	if !ok || client.ReasoningEffort != "max" {
		t.Errorf("model effort %+v", a.modelFor(conv))
	}
}
