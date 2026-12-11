package app

import (
	"testing"

	"lingzhu/internal/workspace/tool"
)

// Auto falls back to whichever key exists, a named choice needs its own key, and no key means the keyless reader.
func TestSearchProviderFor(t *testing.T) {
	a := New()
	if _, ok := a.searchProviderFor().(tool.BingSearch); !ok {
		t.Fatal("auto without keys is not keyless")
	}
	a.keys[searchTavilyKeyID] = "tv"
	if _, ok := a.searchProviderFor().(tool.TavilySearch); !ok {
		t.Fatal("auto with a tavily key is not tavily")
	}
	a.keys[searchExaKeyID] = "ex"
	if _, ok := a.searchProviderFor().(tool.ExaSearch); !ok {
		t.Fatal("auto prefers exa")
	}
	a.searchProviderName = searchTavily
	if _, ok := a.searchProviderFor().(tool.TavilySearch); !ok {
		t.Fatal("named tavily ignored")
	}
	a.searchProviderName = searchExa
	delete(a.keys, searchExaKeyID)
	if _, ok := a.searchProviderFor().(tool.BingSearch); !ok {
		t.Fatal("named exa without a key is not keyless")
	}
	if got := a.searchKeyFor(searchAuto); got != "tv" {
		t.Errorf("auto key %q", got)
	}
}
