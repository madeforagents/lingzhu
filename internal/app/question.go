package app

import (
	"context"
	"errors"
	"strings"

	"lingzhu/internal/agent"
	"lingzhu/internal/components"
	"lingzhu/internal/tool"

	"github.com/egoist/mygo/ui"
)

// errQuestionDismissed is what a tool call hears when the user closes the
// question dialog.
var errQuestionDismissed = agent.ErrDismissed

// questionPrompt is one question tool call waiting for the user. selected
// and custom hold an answer per question.
type questionPrompt struct {
	questions []tool.QuestionPrompt
	index     int
	selected  [][]int
	custom    []string
	reply     chan questionResult
}

// questionResult is the answer a question tool call waits on.
type questionResult struct {
	answers [][]string
	err     error
}

func newQuestionPrompt(questions []tool.QuestionPrompt) *questionPrompt {
	return &questionPrompt{
		questions: questions,
		selected:  make([][]int, len(questions)),
		custom:    make([]string, len(questions)),
		reply:     make(chan questionResult, 1),
	}
}

// askQuestions shows the question tool's prompts and waits for the answers.
func (a *App) askQuestions(ctx context.Context, questions []tool.QuestionPrompt) ([][]string, error) {
	if a.questionAnswer != nil {
		return a.questionAnswer(questions)
	}
	prompt := newQuestionPrompt(questions)
	if !a.enqueueQuestion(prompt) {
		return nil, errors.New("no window for a question")
	}
	select {
	case result := <-prompt.reply:
		return result.answers, result.err
	case <-ctx.Done():
		a.removeQuestion(prompt)
		return nil, ctx.Err()
	}
}

// enqueueQuestion adds a prompt to the question queue and shows it when no
// other prompt holds the dialog.
func (a *App) enqueueQuestion(prompt *questionPrompt) bool {
	if a.Win == nil {
		return false
	}
	a.update(func() {
		a.view.questionQueue = append(a.view.questionQueue, prompt)
		a.showNextQuestion()
	})
	return true
}

// removeQuestion drops a prompt whose reply was stopped.
func (a *App) removeQuestion(prompt *questionPrompt) {
	a.update(func() {
		if a.view.question == prompt {
			a.view.question = nil
			a.view.questionOpen = false
			a.showNextQuestion()
			return
		}
		for i, queued := range a.view.questionQueue {
			if queued == prompt {
				a.view.questionQueue = append(a.view.questionQueue[:i], a.view.questionQueue[i+1:]...)
				return
			}
		}
	})
}

// showNextQuestion opens the next prompt, if one waits.
func (a *App) showNextQuestion() {
	if a.view.question != nil {
		return
	}
	for len(a.view.questionQueue) > 0 {
		next := a.view.questionQueue[0]
		a.view.questionQueue = a.view.questionQueue[1:]
		a.view.question = next
		a.view.questionOpen = true
		return
	}
	a.view.questionOpen = false
}

// submitQuestion answers the current question and moves to the next one, or
// returns the whole answer set after the last.
func (a *App) submitQuestion() {
	prompt := a.view.question
	if prompt == nil {
		return
	}
	if prompt.index < len(prompt.questions)-1 {
		prompt.index++
		return
	}
	a.finishQuestion(prompt.answers())
}

// skipQuestion leaves the current question unanswered.
func (a *App) skipQuestion() {
	prompt := a.view.question
	if prompt == nil {
		return
	}
	prompt.selected[prompt.index] = nil
	prompt.custom[prompt.index] = ""
	a.submitQuestion()
}

// finishQuestion answers the waiting tool call and opens the next prompt.
func (a *App) finishQuestion(answers [][]string) {
	prompt := a.view.question
	if prompt == nil {
		return
	}
	a.view.question = nil
	a.view.questionOpen = false
	prompt.reply <- questionResult{answers: answers}
	a.showNextQuestion()
}

// dismissQuestion tells the waiting tool call that the user closed the
// dialog.
func (a *App) dismissQuestion() {
	prompt := a.view.question
	if prompt == nil {
		return
	}
	a.view.question = nil
	a.view.questionOpen = false
	prompt.reply <- questionResult{err: errQuestionDismissed}
	a.showNextQuestion()
}

// toggleOption selects or clears one choice of the current question.
func (p *questionPrompt) toggleOption(option int) {
	question := p.questions[p.index]
	if !question.Multiple {
		p.selected[p.index] = []int{option}
		return
	}
	for i, current := range p.selected[p.index] {
		if current == option {
			p.selected[p.index] = append(p.selected[p.index][:i], p.selected[p.index][i+1:]...)
			return
		}
	}
	p.selected[p.index] = append(p.selected[p.index], option)
}

func (p *questionPrompt) optionSelected(option int) bool {
	for _, current := range p.selected[p.index] {
		if current == option {
			return true
		}
	}
	return false
}

// answers collects what the user chose and typed for every question.
func (p *questionPrompt) answers() [][]string {
	out := make([][]string, len(p.questions))
	for i, question := range p.questions {
		seen := map[string]bool{}
		var values []string
		add := func(value string) {
			value = strings.TrimSpace(value)
			if value == "" || seen[value] {
				return
			}
			seen[value] = true
			values = append(values, value)
		}
		chosen := map[int]bool{}
		for _, option := range p.selected[i] {
			chosen[option] = true
		}
		for option, choice := range question.Options {
			if chosen[option] {
				add(choice.Label)
			}
		}
		add(p.custom[i])
		out[i] = values
	}
	return out
}

// questionDialog asks the agent's questions one at a time.
func (a *App) questionDialog(c *ui.Context) {
	modal := ui.Modal(c, &a.view.questionOpen, func() {
		prompt := a.view.question
		if prompt == nil {
			return
		}
		question := prompt.questions[prompt.index]
		t := c.Theme()
		ui.Column(c).Width(480).Gap(12).Children(func() {
			ui.Text(c, a.text.QuestionTitle()).FontSize(18).Bold()
			if len(prompt.questions) > 1 {
				ui.Text(c, a.text.QuestionProgress(prompt.index+1, len(prompt.questions))).
					FontSize(11).
					TextColor(t.TextMuted)
			}
			if question.Header != "" {
				ui.Text(c, question.Header).
					FontSize(12).
					TextColor(t.TextMuted)
			}
			ui.Text(c, question.Question).
				FontSize(15).
				FontWeight(560).
				LineHeight(1.45)
			if len(question.Options) > 0 {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					for i := range question.Options {
						a.questionOption(c, prompt, i)
					}
				})
			}
			in := components.QuietTextInput(c.Key(prompt.index), &prompt.custom[prompt.index]).
				AutoFocus().
				Placeholder(a.text.QuestionOther()).
				Label(a.text.QuestionOther())
			in.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEnter && k.Mods == 0 {
					a.submitQuestion()
					return true
				}
				return false
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.Button(c, a.text.QuestionSkip()).Clicked() {
					a.skipQuestion()
				}
				ui.Spacer(c)
				label := a.text.QuestionNext()
				if prompt.index == len(prompt.questions)-1 {
					label = a.text.QuestionSubmit()
				}
				components.ContrastButton(c, label, a.submitQuestion)
			})
		})
	})
	if modal.Dismissed() && a.view.question != nil {
		a.dismissQuestion()
	}
}

// questionOption draws one choice, marked while selected.
func (a *App) questionOption(c *ui.Context, prompt *questionPrompt, option int) {
	t := c.Theme()
	choice := prompt.questions[prompt.index].Options[option]
	selected := prompt.optionSelected(option)
	row := ui.ButtonBase(c).
		FillWidth().
		Justify(ui.Start).
		Padding(8, 10).
		Radius(7).
		Background(t.Surface).
		Label(choice.Label)
	if selected {
		row.Background(t.Text.Alpha(0.10))
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(9).Children(func() {
			glyph, color := "○", t.TextMuted
			if selected {
				glyph, color = "●", t.Text
			} else if prompt.questions[prompt.index].Multiple {
				glyph = "□"
			}
			ui.Text(c, glyph).FontSize(12).TextColor(color).Width(14)
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, choice.Label).FontSize(13).TextColor(t.Text)
				if choice.Description != "" {
					ui.Text(c, choice.Description).
						FontSize(11).
						TextColor(t.TextMuted).
						LineHeight(1.4)
				}
			})
		})
	})
	if row.Clicked() {
		prompt.toggleOption(option)
	}
}
