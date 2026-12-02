package app

import (
	"context"
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/workspace/tool"

	"github.com/egoist/mygo/ui"
)

// The question dialog collects choices and custom text, one question at a time.
func TestQuestionDialogAnswers(t *testing.T) {
	a := New()
	a.current().Messages = []*agent.Message{{ID: 1, Role: agent.RoleUser, Text: "go", Done: true}}
	prompt := newQuestionPrompt([]tool.QuestionPrompt{
		{Question: "Pick one", Options: []tool.QuestionOption{{Label: "Fast"}, {Label: "Safe"}}},
		{Question: "Anything else?"},
	})
	a.question.Enqueue(prompt)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("Pick one") || !tt.HasText("问题 1/2") {
		t.Fatalf("no first question in %q", tt.Texts())
	}
	if err := tt.Click("Fast"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !prompt.optionSelected(0) {
		t.Fatal("option was not selected")
	}
	if err := tt.Click("下一步"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Anything else?") {
		t.Fatalf("no second question in %q", tt.Texts())
	}
	tt.Type("a note")
	tt.Frame()
	if prompt.custom[1] != "a note" {
		t.Fatalf("custom answer %q, want a note", prompt.custom[1])
	}
	if err := tt.Click("提交"); err != nil {
		t.Fatal(err)
	}
	result := <-prompt.reply
	if result.err != nil {
		t.Fatal(result.err)
	}
	if len(result.answers) != 2 || len(result.answers[0]) != 1 || result.answers[0][0] != "Fast" ||
		len(result.answers[1]) != 1 || result.answers[1][0] != "a note" {
		t.Errorf("answers %+v", result.answers)
	}
	if a.question.Current() != nil {
		t.Error("dialog stayed open")
	}
}

// Multiple choice toggles, single choice replaces, and custom text joins the selected labels.
func TestQuestionChoices(t *testing.T) {
	questions := []tool.QuestionPrompt{{
		Question: "Pick",
		Options:  []tool.QuestionOption{{Label: "Fast"}, {Label: "Safe"}},
		Multiple: true,
	}}
	prompt := newQuestionPrompt(questions)
	prompt.toggleOption(0)
	prompt.toggleOption(1)
	prompt.toggleOption(0)
	if prompt.optionSelected(0) || !prompt.optionSelected(1) {
		t.Fatalf("multiple selection %+v", prompt.selected)
	}
	prompt.custom[0] = "Or both"
	answers := prompt.answers()
	if len(answers[0]) != 2 || answers[0][0] != "Safe" || answers[0][1] != "Or both" {
		t.Errorf("answers %+v", answers)
	}
	prompt.questions[0].Multiple = false
	prompt.toggleOption(0)
	if !prompt.optionSelected(0) || prompt.optionSelected(1) {
		t.Errorf("single selection %+v", prompt.selected)
	}
}

// The question tool reaches the app's answer hook through the runtime.
func TestToolRuntimeQuestion(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Workspace = t.TempDir()
	a.questionAnswer = func(questions []tool.QuestionPrompt) ([][]string, error) {
		if len(questions) != 1 || questions[0].Question != "Continue?" {
			return nil, errQuestionDismissed
		}
		return [][]string{{"Yes"}}, nil
	}
	runtime := a.toolRuntime(conv)
	result, err := runtime.Execute(context.Background(), agent.ToolCall{
		ID:        "call_1",
		Name:      "question",
		Arguments: `{"questions":[{"question":"Continue?"}]}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, `"Continue?"="Yes"`) {
		t.Errorf("output %q", result.Output)
	}
}
