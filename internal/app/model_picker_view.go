package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// modelPickerView is the model picker's state: whether it is open, which conversation it edits, and its choice.
type modelPickerView struct {
	open bool
	conv uint64
	ref  provider.Ref
}

// openModelPicker shows the conversation's model choices.
func (a *App) openModelPicker(conv *agent.Conversation) {
	a.view.modelPicker.open = true
	a.view.modelPicker.conv = conv.ID
	a.view.modelPicker.ref = a.modelRef(conv)
}

// chooseModel applies the model picker's choice to its conversation.
func (a *App) chooseModel(ref provider.Ref) {
	conv := a.conversation(a.view.modelPicker.conv)
	if conv == nil {
		a.view.modelPicker.open = false
		return
	}
	conv.ModelProvider = ref.Provider
	conv.ModelID = ref.Model
	a.dropUnsupportedReasoning(conv)
	a.saveChats()
	a.rememberModel(ref)
	a.view.modelPicker.open = false
}

// modelPickerDialog chooses the model for one conversation, or opens provider settings when none exist.
func (a *App) modelPickerDialog(c *ui.Context) {
	options := a.modelOptions()
	if len(options) > 0 {
		ref := a.view.modelPicker.ref
		if ref.Provider != "" {
			found := false
			for _, opt := range options {
				if opt.Ref == ref {
					found = true
					break
				}
			}
			if !found {
				if _, ok := a.providerByID(ref.Provider); ok {
					options = append([]modelOption{{Ref: ref, Label: a.modelName(ref)}}, options...)
				}
			}
		}
	}
	viewOptions := make([]views.ModelOption, len(options))
	for i, option := range options {
		viewOptions[i] = views.ModelOption{Ref: option.Ref, Label: option.Label}
	}
	views.ModelPickerDialog(c, views.ModelPickerProps{
		Open:    &a.view.modelPicker.open,
		Text:    a.text,
		Options: viewOptions,
		Ref:     &a.view.modelPicker.ref,
		Label:   a.modelPickerLabel(),
		OnManage: func() {
			a.view.modelPicker.open = false
			a.openSettings()
		},
		OnChoose: a.chooseModel,
	})
}

// modelPickerLabel names the picker's current choice.
func (a *App) modelPickerLabel() string {
	if a.view.modelPicker.ref.Provider == "" || a.view.modelPicker.ref.Model == "" {
		return a.text.NoModelsHint()
	}
	return a.modelName(a.view.modelPicker.ref)
}
