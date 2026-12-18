package app

import (
	"sort"
	"strings"

	"lingzhu/internal/assistant/provider"

	"github.com/egoist/mygo/ui"
)

// settingsView is the provider settings dialog's open state and draft.
type settingsView struct {
	open     *ui.Signal[bool]
	form     settingsForm
	advanced *ui.Signal[bool]
	name     *ui.Signal[string]
	baseURL  *ui.Signal[string]
	chatPath *ui.Signal[string]
	models   *ui.Signal[string]
	key      *ui.Signal[string]
	// manualModel is the model ID typed into the add-a-model field.
	manualModel *ui.Signal[string]
}

// settingsForm is the provider settings dialog's draft and confirmation state.
type settingsForm struct {
	providerForm
	confirmDelete bool
}

// newSettingsView returns a provider settings dialog's state.
func newSettingsView() settingsView {
	return settingsView{
		open:        ui.NewSignal(false),
		advanced:    ui.NewSignal(false),
		name:        ui.NewSignal(""),
		baseURL:     ui.NewSignal(""),
		chatPath:    ui.NewSignal(""),
		models:      ui.NewSignal(""),
		key:         ui.NewSignal(""),
		manualModel: ui.NewSignal(""),
	}
}

// setForm fills the dialog with a provider draft.
func (v *settingsView) setForm(form settingsForm) {
	v.form = form
	v.name.Set(form.name)
	v.baseURL.Set(form.baseURL)
	v.chatPath.Set(form.chatPath)
	v.models.Set(form.modelsPath)
	v.key.Set(form.key)
}

// formValues returns the draft with the fields the user edited.
func (v *settingsView) formValues() settingsForm {
	form := v.form
	form.name = v.name.Peek()
	form.baseURL = v.baseURL.Peek()
	form.chatPath = v.chatPath.Peek()
	form.modelsPath = v.models.Peek()
	form.key = v.key.Peek()
	return form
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
	a.view.settings.open.Set(true)
	a.touchScopes(scopeSettings)
}

// selectProvider fills the dialog with one provider's values.
func (a *App) selectProvider(id string) {
	a.view.settings.setForm(settingsForm{providerForm: a.providerFormFor(id)})
	a.view.settings.advanced.Set(false)
	a.settingsErr = ""
	a.clearProviderStatus(id)
	a.touchScopes(scopeSettings)
}

// beginAddProvider starts an empty custom provider form.
func (a *App) beginAddProvider() {
	a.view.settings.setForm(settingsForm{
		preset:     provider.Custom,
		chatPath:   "/chat/completions",
		modelsPath: "/models",
		isNew:      true,
	})
	a.view.settings.advanced.Set(false)
	a.settingsErr = ""
	a.touchScopes(scopeSettings)
}

// saveProvider validates and stores the current form, reporting whether it was saved.
func (a *App) saveProvider() bool {
	form, ok := a.saveProviderForm(a.view.settings.formValues().providerForm)
	a.view.settings.setForm(settingsForm{providerForm: form, confirmDelete: a.view.settings.form.confirmDelete})
	if ok {
		a.view.settings.form.confirmDelete = false
	}
	a.touchScopes(scopeSettings)
	return ok
}

// connectProvider saves the form and refreshes its models.
func (a *App) connectProvider() {
	form, _ := a.connectProviderForm(a.view.settings.formValues().providerForm)
	a.view.settings.setForm(settingsForm{providerForm: form})
	a.touchScopes(scopeSettings)
}

// disconnectProvider forgets a built-in provider's key and configuration.
func (a *App) disconnectProvider() {
	id := a.view.settings.form.id
	if id == "" {
		return
	}
	if form, ok := a.disconnectProviderForm(id); ok {
		a.view.settings.setForm(settingsForm{providerForm: form})
	}
	a.touchScopes(scopeSettings)
}

// deleteCustomProvider removes a custom provider after the user confirms.
func (a *App) deleteCustomProvider() {
	form := &a.view.settings.form
	if form.preset != provider.Custom || form.id == "" {
		return
	}
	if !form.confirmDelete {
		form.confirmDelete = true
		a.touchScopes(scopeSettings)
		return
	}
	if !a.deleteProvider(form.id) {
		a.touchScopes(scopeSettings)
		return
	}
	a.beginAddProvider()
}

// addManualModel stores a model the user typed in, for endpoints whose list cannot be fetched.
func (a *App) addManualModel() {
	providerID := a.view.settings.form.id
	modelID := strings.TrimSpace(a.view.settings.manualModel.Peek())
	cfg, ok := a.providerByID(providerID)
	if !ok || modelID == "" {
		return
	}
	if _, exists := cfg.Model(modelID); exists {
		return
	}
	model := provider.ManualModel(cfg.Preset, modelID)
	if info, found := a.catalog.LookupInfo(cfg.ID, modelID); found {
		if info.ContextWindow > 0 {
			model.ContextWindow = info.ContextWindow
		}
		if info.MaxOutput > 0 {
			model.MaxOutput = info.MaxOutput
		}
		model.ReasoningEfforts = a.catalog.Lookup(cfg.ID, modelID)
	}
	cfg.Models = append(cfg.Models, model)
	sort.Slice(cfg.Models, func(i, j int) bool {
		return strings.ToLower(cfg.Models[i].ID) < strings.ToLower(cfg.Models[j].ID)
	})
	if a.store != nil {
		if err := a.store.SaveProvider(cfg); err != nil {
			a.settingsErr = a.text.ErrSaveSettings() + err.Error()
			a.touchScopes(scopeSettings)
			return
		}
	}
	a.replaceProvider(cfg)
	a.view.settings.form.models = append([]provider.Model(nil), cfg.Models...)
	a.view.settings.manualModel.Set("")
	a.settingsErr = ""
	a.touchScopes(scopeSettings)
}

// setModelDisabled stores whether a provider's model appears in the model pickers.
func (a *App) setModelDisabled(id string, disabled bool) {
	cfg, ok := a.setProviderModelDisabled(a.view.settings.form.id, id, disabled)
	if !ok {
		return
	}
	a.view.settings.form.models = append([]provider.Model(nil), cfg.Models...)
	a.settingsErr = ""
	a.touchScopes(scopeSettings)
}
