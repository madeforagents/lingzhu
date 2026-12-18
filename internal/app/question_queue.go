package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/workspace/tool"
)

// errQuestionDismissed is what a tool call hears when the user closes the question dialog.
var errQuestionDismissed = agent.ErrDismissed

// questionPrompt is one question tool call waiting for the user. selected and custom hold an answer per question.
type questionPrompt struct {
	convID    uint64
	questions []tool.QuestionPrompt
	index     int
	selected  [][]int
	custom    []string
	reply     chan questionResult
	gate      replyGate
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
func (a *App) askQuestions(ctx context.Context, convID uint64, questions []tool.QuestionPrompt) ([][]string, error) {
	if a.questionAnswer != nil {
		return a.questionAnswer(questions)
	}
	prompt := newQuestionPrompt(questions)
	prompt.convID = convID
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

// enqueueQuestion adds a prompt to the question queue and shows it when no other prompt holds the dialog.
func (a *App) enqueueQuestion(prompt *questionPrompt) bool {
	if a.Win == nil {
		return false
	}
	a.postEvent(questionEnqueuedEvent{prompt: prompt})
	return true
}

// removeQuestion drops a prompt whose reply was stopped.
func (a *App) removeQuestion(prompt *questionPrompt) {
	a.postEvent(questionRemovedEvent{prompt: prompt})
}

// submitQuestion answers the current question and moves to the next one, or returns the whole answer set after the last.
func (a *App) submitQuestion() {
	prompt := a.question.Current()
	if prompt == nil {
		return
	}
	if prompt.index < len(prompt.questions)-1 {
		prompt.index++
		a.touchScopes(scopeQuestion)
		return
	}
	a.finishQuestion(prompt.answers())
	a.touchScopes(scopeQuestion | scopeChat)
}

// skipQuestion leaves the current question unanswered.
func (a *App) skipQuestion() {
	prompt := a.question.Current()
	if prompt == nil {
		return
	}
	prompt.selected[prompt.index] = nil
	prompt.custom[prompt.index] = ""
	a.submitQuestion()
}

// finishQuestion answers the waiting tool call and opens the next prompt.
func (a *App) finishQuestion(answers [][]string) {
	prompt := a.question.Current()
	if prompt == nil {
		return
	}
	attempt, ok := prompt.gate.begin()
	if !ok {
		return
	}
	prompt.gate.finish(attempt)
	a.question.Take()
	prompt.reply <- questionResult{answers: answers}
}

// dismissQuestion tells the waiting tool call that the user closed the dialog.
func (a *App) dismissQuestion() {
	prompt := a.question.Current()
	if prompt == nil {
		return
	}
	attempt, ok := prompt.gate.begin()
	if !ok {
		return
	}
	prompt.gate.finish(attempt)
	a.question.Take()
	prompt.reply <- questionResult{err: errQuestionDismissed}
	a.touchScopes(scopeQuestion | scopeChat)
}

// toggleQuestionOption selects or clears one choice of the current question.
func (a *App) toggleQuestionOption(prompt *questionPrompt, option int) {
	if prompt == nil || prompt.index < 0 || prompt.index >= len(prompt.questions) {
		return
	}
	prompt.toggleOption(option)
	a.touchScopes(scopeQuestion)
}

// setQuestionCustom stores the current question's custom answer.
func (a *App) setQuestionCustom(prompt *questionPrompt, text string) {
	if prompt == nil || prompt.index < 0 || prompt.index >= len(prompt.custom) {
		return
	}
	prompt.custom[prompt.index] = text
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
	return slices.Contains(p.selected[p.index], option)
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
