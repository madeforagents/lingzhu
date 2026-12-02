package app

import (
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// questionDialog asks the agent's questions one at a time.
func (a *App) questionDialog(c *ui.Context) {
	prompt := a.question.Current()
	open := prompt != nil
	var active *views.QuestionPrompt
	custom := ""
	if prompt != nil {
		custom = prompt.custom[prompt.index]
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
			Custom:   &custom,
		}
	}
	views.QuestionDialog(c, views.QuestionProps{
		Open:   &open,
		Prompt: active,
		Text:   a.text,
		OnToggle: func(option int) {
			if prompt != nil {
				a.toggleQuestionOption(prompt, option)
			}
		},
		OnCustom: func(text string) {
			if prompt != nil {
				a.setQuestionCustom(prompt, text)
			}
		},
		OnSubmit:  a.submitQuestion,
		OnSkip:    a.skipQuestion,
		OnDismiss: a.dismissQuestion,
	})
}
