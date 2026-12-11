package provider

import "testing"

// The catalog carries a model's limits and price beside its effort levels, in both the v2 and v1 cost shapes.
func TestCatalogInfo(t *testing.T) {
	body := []byte(`{
		"openai": {"models": {
			"gpt-test": {
				"canonical_id": "gpt-test",
				"reasoning_options": ["low", "high"],
				"limit": {"context": 200000, "output": 32000},
				"cost": {"text": {"input": {"price": 1.25, "cache": {"read": 0.2}}, "output": {"price": 2.5}}}
			}
		}},
		"deepseek": {"models": {
			"ds-test": {"cost": {"input": 0.27, "output": 1.1, "cache_read": 0.07}}
		}}
	}`)
	catalog, err := ParseCatalog(body)
	if err != nil {
		t.Fatal(err)
	}
	info, ok := catalog.LookupInfo("openai", "gpt-test")
	if !ok {
		t.Fatal("no info for gpt-test")
	}
	if info.ContextWindow != 200000 || info.MaxOutput != 32000 {
		t.Errorf("limits %d/%d", info.ContextWindow, info.MaxOutput)
	}
	if info.Cost.Input != 1.25 || info.Cost.Output != 2.5 || info.Cost.CacheRead != 0.2 {
		t.Errorf("cost %+v", info.Cost)
	}
	if got := catalog.Lookup("openai", "gpt-test"); len(got) != 2 || got[0] != "low" {
		t.Errorf("efforts %v", got)
	}
	// A model with a price but no efforts is kept for LookupInfo and answers no efforts.
	ds, ok := catalog.LookupInfo("deepseek", "ds-test")
	if !ok || ds.Cost.Input != 0.27 || ds.Cost.Output != 1.1 || ds.Cost.CacheRead != 0.07 {
		t.Errorf("ds info %+v ok=%v", ds, ok)
	}
	if got := catalog.Lookup("deepseek", "ds-test"); len(got) != 0 {
		t.Errorf("ds efforts %v", got)
	}
	if _, ok := catalog.LookupInfo("openai", "missing"); ok {
		t.Error("info for a missing model")
	}
	if _, ok := catalog.LookupInfo("", ""); ok {
		t.Error("info for empty ids")
	}
}

// A refresh keeps hand-added models the fetched list does not name, and drops them once the provider lists them itself.
func TestKeepDisabledKeepsManual(t *testing.T) {
	cached := []Model{
		{ID: "mine", Manual: true},
		{ID: "gone", Manual: true},
		{ID: "hidden", Disabled: true},
	}
	fetched := []Model{{ID: "mine"}, {ID: "hidden"}, {ID: "new"}}
	out := KeepDisabled(cached, fetched)
	if len(out) != 4 {
		t.Fatalf("models %+v", out)
	}
	if !out[3].Manual || out[3].ID != "gone" {
		t.Errorf("manual carry-over %+v", out[3])
	}
	if out[0].Manual {
		t.Errorf("listed model marked manual %+v", out[0])
	}
	if !out[1].Disabled {
		t.Errorf("disabled flag lost %+v", out[1])
	}
}
