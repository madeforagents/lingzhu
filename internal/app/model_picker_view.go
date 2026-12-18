package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// modelPickerView is the model picker's state: whether it is open, which conversation it edits, and its search.
type modelPickerView struct {
	open  *ui.Signal[bool]
	conv  uint64
	ref   provider.Ref
	query *ui.Signal[string]
	index *ui.Signal[int]
}

// newModelPickerView returns a model picker's state.
func newModelPickerView() modelPickerView {
	return modelPickerView{
		open:  ui.NewSignal(false),
		query: ui.NewSignal(""),
		index: ui.NewSignal(0),
	}
}

// openModelPicker shows the conversation's model choices.
func (a *App) openModelPicker(conv *agent.Conversation) {
	a.view.modelPicker.open.Set(true)
	a.view.modelPicker.conv = conv.ID
	a.view.modelPicker.ref = a.modelRef(conv)
	a.view.modelPicker.query.Set("")
	a.view.modelPicker.index.Set(0)
	for i, option := range a.modelPickerOptions() {
		if option.Ref == a.view.modelPicker.ref {
			a.view.modelPicker.index.Set(i)
			break
		}
	}
}

// chooseModel applies the model picker's choice and closes the dialog.
func (a *App) chooseModel(ref provider.Ref) {
	a.setConversationModel(a.view.modelPicker.conv, ref)
	a.view.modelPicker.open.Set(false)
}

// modelPickerOptions lists the picker's choices, keeping a saved model whose provider no longer lists it.
func (a *App) modelPickerOptions() []modelOption {
	options := a.modelOptions()
	ref := a.view.modelPicker.ref
	if ref.Provider == "" || ref.Model == "" {
		return options
	}
	for _, option := range options {
		if option.Ref == ref {
			return options
		}
	}
	if _, ok := a.providerByID(ref.Provider); ok {
		return append([]modelOption{{Ref: ref, Label: a.modelName(ref)}}, options...)
	}
	return options
}

// modelPickerDialog chooses the model for one conversation, or opens provider settings when none exist.
func (a *App) modelPickerDialog() {
	views.ModelPickerDialog(views.ModelPickerProps{
		Rev:   a.view.settingsRev,
		Open:  a.view.modelPicker.open,
		Query: a.view.modelPicker.query,
		Index: a.view.modelPicker.index,
		Text:  a.text,
		Options: func() []views.ModelOption {
			a.view.settingsRev.Get()
			options := a.modelPickerOptions()
			out := make([]views.ModelOption, len(options))
			for i, option := range options {
				out[i] = views.ModelOption{
					Ref:   viewmodel.ModelRef{Provider: option.Ref.Provider, Model: option.Ref.Model},
					Label: option.Label,
				}
			}
			return out
		},
		Ref: func() viewmodel.ModelRef {
			ref := a.view.modelPicker.ref
			return viewmodel.ModelRef{Provider: ref.Provider, Model: ref.Model}
		},
		OnManage: func() {
			a.view.modelPicker.open.Set(false)
			a.openSettings()
		},
		OnChoose: func(ref viewmodel.ModelRef) {
			a.chooseModel(provider.Ref{Provider: ref.Provider, Model: ref.Model})
		},
	})
}
