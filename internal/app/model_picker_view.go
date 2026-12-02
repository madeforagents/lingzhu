package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// modelPickerView is the model picker's state: whether it is open, which conversation it edits, and its search.
type modelPickerView struct {
	open  bool
	conv  uint64
	ref   provider.Ref
	query string
	seen  string
	index int
	moved bool
	list  ui.ListState
}

// openModelPicker shows the conversation's model choices.
func (a *App) openModelPicker(conv *agent.Conversation) {
	a.view.modelPicker.open = true
	a.view.modelPicker.conv = conv.ID
	a.view.modelPicker.ref = a.modelRef(conv)
	a.view.modelPicker.query = ""
	a.view.modelPicker.seen = ""
	a.view.modelPicker.index = 0
	a.view.modelPicker.moved = true
	a.view.modelPicker.list = ui.ListState{}
	for i, option := range a.modelPickerOptions() {
		if option.Ref == a.view.modelPicker.ref {
			a.view.modelPicker.index = i
			break
		}
	}
}

// chooseModel applies the model picker's choice and closes the dialog.
func (a *App) chooseModel(ref provider.Ref) {
	a.setConversationModel(a.view.modelPicker.conv, ref)
	a.view.modelPicker.open = false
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
func (a *App) modelPickerDialog(c *ui.Context) {
	options := a.modelPickerOptions()
	viewOptions := make([]views.ModelOption, len(options))
	for i, option := range options {
		viewOptions[i] = views.ModelOption{Ref: option.Ref, Label: option.Label}
	}
	views.ModelPickerDialog(c, views.ModelPickerProps{
		Open:    &a.view.modelPicker.open,
		Query:   &a.view.modelPicker.query,
		Seen:    &a.view.modelPicker.seen,
		Index:   &a.view.modelPicker.index,
		Moved:   &a.view.modelPicker.moved,
		List:    &a.view.modelPicker.list,
		Text:    a.text,
		Options: viewOptions,
		Ref:     &a.view.modelPicker.ref,
		OnManage: func() {
			a.view.modelPicker.open = false
			a.openSettings()
		},
		OnChoose: a.chooseModel,
	})
}
