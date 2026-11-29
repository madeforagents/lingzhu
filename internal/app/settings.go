package app

import (
	"net/url"
	"strings"

	"lingzhu/internal/settings"
)

// openSettings fills the dialog with the saved settings.
func (a *App) openSettings() {
	a.view.form = settingsForm{
		baseURL: a.settings.BaseURL,
		model:   a.settings.Model,
		keySet:  a.apiKey != "",
	}
	a.settingsErr = ""
	a.view.settingsOpen = true
}

// saveSettings checks the fields, stores the key and the settings, and
// configures the model.
func (a *App) saveSettings() {
	base := strings.TrimSpace(a.view.form.baseURL)
	model := strings.TrimSpace(a.view.form.model)
	switch {
	case base == "" && model == "":
		// Both empty keeps the local demo.
	case base == "" || model == "":
		a.settingsErr = a.text.ErrFillBoth()
		return
	default:
		u, err := url.Parse(base)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			a.settingsErr = a.text.ErrBaseURL()
			return
		}
	}
	if a.dataDir == "" {
		a.settingsErr = a.text.ErrNoDataDir()
		return
	}
	if key := strings.TrimSpace(a.view.form.key); key != "" {
		if err := settings.SaveKey(key); err != nil {
			a.settingsErr = a.text.ErrSaveKey() + err.Error()
			return
		}
		a.apiKey = key
		a.view.form.keySet = true
	}
	next := settings.Settings{BaseURL: strings.TrimRight(base, "/"), Model: model}
	if err := a.openStore(); err != nil {
		a.settingsErr = a.text.ErrSaveSettings() + err.Error()
		return
	}
	if err := a.store.SaveSettings(next); err != nil {
		a.settingsErr = a.text.ErrSaveSettings() + err.Error()
		return
	}
	a.settings = next
	a.view.form.key = ""
	a.settingsErr = ""
	a.loadErr = ""
	a.view.settingsOpen = false
	a.configure()
}

// clearAPIKey forgets the key in the credential store.
func (a *App) clearAPIKey() {
	if err := settings.DeleteKey(); err != nil {
		a.settingsErr = a.text.ErrDeleteKey() + err.Error()
		return
	}
	a.apiKey = ""
	a.view.form.keySet = false
	a.view.form.key = ""
	a.configure()
}

// settingsMessage is the error the dialog shows, from the last save or the
// last load.
func (a *App) settingsMessage() string {
	if a.settingsErr != "" {
		return a.settingsErr
	}
	return a.loadErr
}
