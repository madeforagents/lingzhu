package app

import (
	"lingzhu/internal/provider"
)

// providerMessage is what the settings dialog reports: the last action's
// error, then the form's own, then a load error.
func (a *App) providerMessage() string {
	if a.settingsErr != "" {
		return a.settingsErr
	}
	if a.view.form.err != "" {
		return a.view.form.err
	}
	return a.loadErr
}

// providerPreset is the built-in defaults of the selected provider.
func (a *App) providerPreset() provider.Preset {
	preset, _ := provider.PresetByID(a.view.form.preset)
	return preset
}

// providerConnected reports whether the selected provider is ready to use.
func (a *App) providerConnected() bool {
	id := a.view.form.id
	if _, ok := a.providerByID(id); !ok {
		return false
	}
	if a.providerPreset().KeyRequired {
		return a.keys[id] != ""
	}
	return true
}
