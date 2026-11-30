package tool

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestQuestionAsksAndFormats(t *testing.T) {
	env := testEnv(t)
	var asked []QuestionPrompt
	env.Ask = func(_ context.Context, questions []QuestionPrompt) ([][]string, error) {
		asked = questions
		return [][]string{{"Fast", "Safe"}, nil, {"custom"}}, nil
	}
	result := runTool(t, Ask{}, env, askInput{Questions: []QuestionPrompt{
		{Question: "Which?", Options: []QuestionOption{{Label: "Fast"}, {Label: "Safe"}}, Multiple: true},
		{Question: "Anything?"},
		{Question: "Name?"},
	}})
	if len(asked) != 3 || asked[0].Question != "Which?" {
		t.Fatalf("asked %+v", asked)
	}
	for _, want := range []string{`"Which?"="Fast, Safe"`, `"Anything?"="Unanswered"`, `"Name?"="custom"`} {
		if !strings.Contains(result.Output, want) {
			t.Errorf("output %q lacks %q", result.Output, want)
		}
	}
}

func TestQuestionRejectsBadInput(t *testing.T) {
	env := testEnv(t)
	cases := []string{
		`{"questions":[]}`,
		`{"questions":[{"question":"  "}]}`,
		`{"questions":[{"question":"x","options":[{"label":""}]}]}`,
	}
	for _, input := range cases {
		if _, err := (Ask{}).Run(context.Background(), json.RawMessage(input), env); err == nil {
			t.Errorf("accepted %s", input)
		}
	}
	if _, err := (Ask{}).Run(context.Background(), json.RawMessage(`{"questions":[{"question":"x"}]}`), env); err == nil {
		t.Error("asked without a handler")
	}
}
