package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/workspace/tool"
)

// subagentHandler runs a task in a fresh read-only conversation under parent and returns its concluding text.
func (a *App) subagentHandler(parent *agent.Conversation) func(context.Context, string) (string, error) {
	return func(ctx context.Context, task string) (string, error) {
		return a.runSubagent(ctx, parent, task)
	}
}

// runSubagent sends one task to a child conversation that can only read, and waits for its last reply.
func (a *App) runSubagent(parentCtx context.Context, parent *agent.Conversation, task string) (string, error) {
	child := agent.NewConversation(0)
	child.Workspace = parent.Workspace
	ref := a.modelRef(parent)
	child.ModelProvider = ref.Provider
	child.ModelID = ref.Model
	child.ReasoningEffort = a.reasoningEffort(parent)
	child.Mode = agent.ModePlan
	model := a.modelFor(child)
	if model == nil {
		return "", fmt.Errorf("no model is configured for the subagent")
	}
	runtime := tool.NewRuntime(child.Workspace, child.SessionID, func(ctx context.Context, req permission.Request) error {
		return a.authorizeTool(ctx, 0, req)
	})
	runtime.SetPlanMode(true)
	runtime.SetSearchProvider(a.searchProviderFor())
	if a.store != nil {
		runtime.SetOutputSaver(a.store.SaveOutput)
	}
	if a.instr != nil {
		workspace := child.Workspace
		runtime.SetNestedInstructions(func(path string) string {
			return a.instr.Nested(workspace, path)
		})
	}
	runtime.SetSkillLoader(func(id string) (string, bool) {
		return skillText(a.skillsCatalog(child.Workspace), id)
	})
	runtime.SetQuestionHandler(func(context.Context, []tool.QuestionPrompt) ([][]string, error) {
		return nil, fmt.Errorf("subagents cannot ask questions")
	})
	contextWindow, maxOutput := a.modelLimits(child)
	done := make(chan struct{})
	options := agent.SendOptions{
		Post:               a.postFor(),
		Model:              model,
		Tools:              runtime,
		Request:            agent.MessageRequest{Provider: ref.Provider, Model: ref.Model, ReasoningEffort: child.ReasoningEffort},
		ContextWindow:      contextWindow,
		MaxOutput:          maxOutput,
		Skills:             a.skillsCatalog(child.Workspace).PromptList(),
		Price:              func(tokens *agent.TokenUsage) float64 { return a.costOf(ref, tokens) },
		FormatError:        a.modelError,
		Instructions:       func() agent.InstructionSnapshot { return a.instructionSnapshot(child) },
		InstructionsNotice: func(change agent.InstructionChange) string { return a.instructionNotice(child.Workspace, change) },
		OnFinish:           func() { close(done) },
	}
	ctx, cancel := context.WithTimeout(parentCtx, 15*time.Minute)
	defer cancel()
	if !child.Send(task, options) {
		return "", fmt.Errorf("the subagent refused the task")
	}
	stopped := false
	select {
	case <-done:
	case <-ctx.Done():
		child.Stop()
		stopped = true
		<-done
	}
	for _, m := range slices.Backward(child.Messages) {
		if m.Role != agent.RoleAssistant {
			continue
		}
		if stopped {
			return "", ctx.Err()
		}
		if m.Err != "" {
			return "", fmt.Errorf("the subagent failed: %s", m.Err)
		}
		if text := strings.TrimSpace(m.Text); text != "" {
			return text, nil
		}
		return "", fmt.Errorf("the subagent returned no text")
	}
	return "", fmt.Errorf("the subagent returned no text")
}
