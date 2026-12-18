package app

import (
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// questionDialog asks the agent's questions one at a time.
func (a *App) questionDialog() {
	ui.Watch(a.view.questionRev.Get, func(_, _ uint64) {
		prompt := a.question.Current()
		a.view.questionOpen.Set(prompt != nil)
		if prompt != nil && prompt.index >= 0 && prompt.index < len(prompt.custom) {
			a.view.questionCustom.Set(prompt.custom[prompt.index])
		}
	})
	views.QuestionDialog(views.QuestionProps{
		Open: a.view.questionOpen,
		Prompt: func() *views.QuestionPrompt {
			a.view.questionRev.Get()
			prompt := a.question.Current()
			if prompt == nil {
				return nil
			}
			question := prompt.questions[prompt.index]
			options := make([]views.QuestionOption, len(question.Options))
			for i, option := range question.Options {
				options[i] = views.QuestionOption{Label: option.Label, Description: option.Description}
			}
			return &views.QuestionPrompt{
				Header:   question.Header,
				Question: question.Question,
				Options:  options,
				Multiple: question.Multiple,
				Index:    prompt.index,
				Total:    len(prompt.questions),
				Selected: prompt.optionSelected,
			}
		},
		Custom: a.view.questionCustom,
		Text:   a.text,
		OnToggle: func(option int) {
			a.toggleQuestionOption(a.question.Current(), option)
		},
		OnCustom: func(text string) {
			a.setQuestionCustom(a.question.Current(), text)
		},
		OnSubmit:  a.submitQuestion,
		OnSkip:    a.skipQuestion,
		OnDismiss: a.dismissQuestion,
	})
}
