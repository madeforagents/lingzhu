package app

import "lingzhu/internal/assistant/provider"

// settingsView is the provider settings dialog's open state and draft.
type settingsView struct {
	open     bool
	form     settingsForm
	advanced bool
}

// settingsForm is the provider settings dialog's draft and confirmation state.
type settingsForm struct {
	providerForm
	confirmDelete bool
}

// openSettings shows the provider dialog on the current model's provider.
func (a *App) openSettings() {
	a.settingsErr = ""
	id := a.view.settings.form.id
	if id == "" {
		id = a.modelRef(a.current()).Provider
	}
	if _, ok := a.providerByID(id); id != "" && !ok {
		id = ""
	}
	if _, ok := provider.PresetByID(provider.PresetID(id)); id != "" && !ok {
		id = ""
	}
	if id == "" {
		id = a.firstProviderID()
	}
	if id == "" {
		id = string(provider.OpenAI)
	}
	a.selectProvider(id)
	a.view.settings.open = true
}

// selectProvider fills the dialog with one provider's values.
func (a *App) selectProvider(id string) {
	a.view.settings.form = settingsForm{providerForm: a.providerFormFor(id)}
	a.view.settings.advanced = false
	a.settingsErr = ""
	a.clearProviderStatus(id)
}

// beginAddProvider starts an empty custom provider form.
func (a *App) beginAddProvider() {
	a.view.settings.form = settingsForm{providerForm: providerForm{
		preset:     provider.Custom,
		chatPath:   "/chat/completions",
		modelsPath: "/models",
		isNew:      true,
	}}
	a.view.settings.advanced = false
	a.settingsErr = ""
}

// saveProvider validates and stores the current form, reporting whether it was saved.
func (a *App) saveProvider() bool {
	form, ok := a.saveProviderForm(a.view.settings.form.providerForm)
	a.view.settings.form.providerForm = form
	if ok {
		a.view.settings.form.confirmDelete = false
	}
	return ok
}

// connectProvider saves the form and refreshes its models.
func (a *App) connectProvider() {
	form, _ := a.connectProviderForm(a.view.settings.form.providerForm)
	a.view.settings.form.providerForm = form
}

// disconnectProvider forgets a built-in provider's key and configuration.
func (a *App) disconnectProvider() {
	id := a.view.settings.form.id
	if id == "" {
		return
	}
	if form, ok := a.disconnectProviderForm(id); ok {
		a.view.settings.form = settingsForm{providerForm: form}
	}
}

// deleteCustomProvider removes a custom provider after the user confirms.
func (a *App) deleteCustomProvider() {
	form := &a.view.settings.form
	if form.preset != provider.Custom || form.id == "" {
		return
	}
	if !form.confirmDelete {
		form.confirmDelete = true
		return
	}
	if !a.deleteProvider(form.id) {
		return
	}
	a.beginAddProvider()
}

// setModelDisabled stores whether a provider's model appears in the model pickers.
func (a *App) setModelDisabled(id string, disabled bool) {
	cfg, ok := a.setProviderModelDisabled(a.view.settings.form.id, id, disabled)
	if !ok {
		return
	}
	a.view.settings.form.models = append([]provider.Model(nil), cfg.Models...)
	a.settingsErr = ""
}
