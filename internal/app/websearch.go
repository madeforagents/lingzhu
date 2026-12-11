package app

import (
	"net/http"
	"strings"
	"time"

	"lingzhu/internal/storage/credentials"
	"lingzhu/internal/workspace/tool"
)

// Web search provider choices.
const (
	searchAuto   = "auto"
	searchExa    = "exa"
	searchTavily = "tavily"
)

// Web search credential ids, under the provider key naming.
const (
	searchExaKeyID    = "websearch-exa"
	searchTavilyKeyID = "websearch-tavily"
)

// loadSearchProvider reads the web search choice and its keys.
func (a *App) loadSearchProvider() {
	if a.store != nil {
		name, err := a.store.LoadWebSearchProvider()
		if err != nil {
			a.loadErr = a.text.ErrLoadSettings() + err.Error()
		} else if name != "" {
			a.searchProviderName = name
		}
	}
	for _, id := range []string{searchExaKeyID, searchTavilyKeyID} {
		key, err := credentials.LoadKey(id)
		if err != nil {
			a.loadErr = a.text.ErrLoadKey() + err.Error()
			continue
		}
		if key != "" {
			a.keys[id] = key
		}
	}
}

// setSearchProvider remembers the web search choice.
func (a *App) setSearchProvider(name string) {
	a.searchProviderName = name
	if a.store != nil {
		if err := a.store.SaveWebSearchProvider(name); err != nil {
			a.settingsErr = a.text.ErrSaveSettings() + err.Error()
		}
	}
}

// searchKeyID maps a provider choice to its credential id, empty for auto.
func searchKeyID(name string) string {
	switch name {
	case searchExa:
		return searchExaKeyID
	case searchTavily:
		return searchTavilyKeyID
	default:
		return ""
	}
}

// searchKeyFor returns the stored key the choice would use: the named provider's, or for auto whichever key exists.
func (a *App) searchKeyFor(name string) string {
	if id := searchKeyID(name); id != "" {
		return a.keys[id]
	}
	if key := a.keys[searchExaKeyID]; key != "" {
		return key
	}
	return a.keys[searchTavilyKeyID]
}

// saveSearchKey stores a web search key for the named provider, or forgets it when blank.
func (a *App) saveSearchKey(name, key string) {
	id := searchKeyID(name)
	if id == "" {
		return
	}
	key = strings.TrimSpace(key)
	if key == "" {
		delete(a.keys, id)
		_ = credentials.DeleteKey(id)
		return
	}
	a.keys[id] = key
	if err := credentials.SaveKey(id, key); err != nil {
		a.settingsErr = a.text.ErrSaveKey() + err.Error()
	}
}

// searchProviderFor picks the provider the next websearch uses: the named API when its key is set, else the keyless reader.
func (a *App) searchProviderFor() tool.SearchProvider {
	client := &http.Client{Timeout: 20 * time.Second}
	switch a.searchProviderName {
	case searchExa:
		if key := a.keys[searchExaKeyID]; key != "" {
			return tool.ExaSearch{APIKey: key, HTTP: client}
		}
	case searchTavily:
		if key := a.keys[searchTavilyKeyID]; key != "" {
			return tool.TavilySearch{APIKey: key, HTTP: client}
		}
	default:
		if key := a.keys[searchExaKeyID]; key != "" {
			return tool.ExaSearch{APIKey: key, HTTP: client}
		}
		if key := a.keys[searchTavilyKeyID]; key != "" {
			return tool.TavilySearch{APIKey: key, HTTP: client}
		}
	}
	return tool.BingSearch{HTTP: client}
}
