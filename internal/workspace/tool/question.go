package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

const (
	maxQuestions = 10
	maxOptions   = 10
)

// QuestionPrompt is one question the agent asks the user.
type QuestionPrompt struct {
	Question string           `json:"question"`
	Header   string           `json:"header,omitempty"`
	Options  []QuestionOption `json:"options,omitempty"`
	Multiple bool             `json:"multiple,omitempty"`
}

// QuestionOption is one choice of a question.
type QuestionOption struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

// Ask asks the user questions while a reply runs. A question with no options takes a free-form answer.
type Ask struct{}

type askInput struct {
	Questions []QuestionPrompt `json:"questions"`
}

func (Ask) Name() string { return "question" }

func (Ask) Definition() agent.ToolDef {
	return definition("question",
		"Ask the user questions when a choice would change the work and the answer cannot be inferred from the code or the request. Use it to gather preferences, clarify ambiguous instructions or decide between approaches. A free-form answer is always offered; do not add an option only for that. Set multiple to true to allow more than one choice. If you recommend an option, put it first and add \"(Recommended)\" to its label.",
		`{"type":"object","properties":{"questions":{"type":"array","description":"Questions to ask, in order","items":{"type":"object","properties":{"question":{"type":"string","description":"The question to ask"},"header":{"type":"string","description":"A short label for the question"},"options":{"type":"array","description":"Choices the user can pick","items":{"type":"object","properties":{"label":{"type":"string","description":"Choice text"},"description":{"type":"string","description":"What the choice means"}},"required":["label"]}},"multiple":{"type":"boolean","description":"Whether more than one choice may be selected"}},"required":["question"]}}},"required":["questions"]}`)
}

func (Ask) Requests(json.RawMessage, Env) ([]permission.Request, error) {
	return nil, nil
}

func (Ask) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in askInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	questions, err := normalizeQuestions(in.Questions)
	if err != nil {
		return agent.ToolResult{}, err
	}
	if env.Ask == nil {
		return agent.ToolResult{}, fmt.Errorf("questions are unavailable in this window")
	}
	answers, err := env.Ask(ctx, questions)
	if err != nil {
		return agent.ToolResult{}, err
	}
	return agent.ToolResult{Output: questionAnswerText(questions, answers)}, nil
}

// normalizeQuestions checks what the model asked before it reaches the user.
func normalizeQuestions(questions []QuestionPrompt) ([]QuestionPrompt, error) {
	if len(questions) == 0 {
		return nil, fmt.Errorf("ask at least one question")
	}
	if len(questions) > maxQuestions {
		return nil, fmt.Errorf("%d questions asked; at most %d are allowed", len(questions), maxQuestions)
	}
	out := make([]QuestionPrompt, 0, len(questions))
	for i, question := range questions {
		text := strings.TrimSpace(question.Question)
		if text == "" {
			return nil, fmt.Errorf("question %d has no text", i+1)
		}
		if len(question.Options) > maxOptions {
			return nil, fmt.Errorf("question %d has %d options; at most %d are allowed", i+1, len(question.Options), maxOptions)
		}
		options := make([]QuestionOption, 0, len(question.Options))
		for j, option := range question.Options {
			label := strings.TrimSpace(option.Label)
			if label == "" {
				return nil, fmt.Errorf("question %d option %d has no label", i+1, j+1)
			}
			options = append(options, QuestionOption{
				Label:       label,
				Description: strings.TrimSpace(option.Description),
			})
		}
		out = append(out, QuestionPrompt{
			Question: text,
			Header:   strings.TrimSpace(question.Header),
			Options:  options,
			Multiple: question.Multiple,
		})
	}
	return out, nil
}

// questionAnswerText is what the model reads after the user answers.
func questionAnswerText(questions []QuestionPrompt, answers [][]string) string {
	parts := make([]string, 0, len(questions))
	for i, question := range questions {
		answer := "Unanswered"
		if i < len(answers) {
			var kept []string
			for _, value := range answers[i] {
				if value = strings.TrimSpace(value); value != "" {
					kept = append(kept, value)
				}
			}
			if len(kept) > 0 {
				answer = strings.Join(kept, ", ")
			}
		}
		parts = append(parts, fmt.Sprintf("%q=%q", question.Question, answer))
	}
	return "User has answered your questions: " + strings.Join(parts, ", ") + ". You can now continue with the user's answers in mind."
}
