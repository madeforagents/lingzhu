package app

import (
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// showQuestion opens the dialog while a prompt waits and closes it otherwise.
func (a *App) showQuestion() {
	a.view.questionOpen = a.question.Current() != nil
}

// questionDialog asks the agent's questions one at a time.
func (a *App) questionDialog(c *ui.Context) {
	prompt := a.question.Current()
	var active *views.QuestionPrompt
	if prompt != nil {
		question := prompt.questions[prompt.index]
		options := make([]views.QuestionOption, len(question.Options))
		for i, option := range question.Options {
			options[i] = views.QuestionOption{Label: option.Label, Description: option.Description}
		}
		active = &views.QuestionPrompt{
			Header:   question.Header,
			Question: question.Question,
			Options:  options,
			Multiple: question.Multiple,
			Index:    prompt.index,
			Total:    len(prompt.questions),
			Selected: prompt.optionSelected,
			Custom:   &prompt.custom[prompt.index],
		}
	}
	views.QuestionDialog(c, views.QuestionProps{
		Open:   &a.view.questionOpen,
		Prompt: active,
		Text:   a.text,
		OnToggle: func(option int) {
			if prompt != nil {
				prompt.toggleOption(option)
			}
		},
		OnSubmit:  a.submitQuestion,
		OnSkip:    a.skipQuestion,
		OnDismiss: a.dismissQuestion,
	})
}
