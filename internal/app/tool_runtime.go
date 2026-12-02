package app

import (
	"context"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/workspace/tool"
)

// toolRuntime offers the workspace's tools to conv.
func (a *App) toolRuntime(conv *agent.Conversation) agent.ToolExecutor {
	if conv.Workspace == "" {
		return nil
	}
	runtime := tool.NewRuntime(conv.Workspace, conv.SessionID, func(ctx context.Context, req permission.Request) error {
		return a.authorizeTool(ctx, conv.ID, req)
	})
	if a.store != nil {
		runtime.SetOutputSaver(a.store.SaveOutput)
	}
	runtime.SetJobs(a.jobs, conv.ID)
	runtime.SetQuestionHandler(func(ctx context.Context, questions []tool.QuestionPrompt) ([][]string, error) {
		return a.askQuestions(ctx, conv.ID, questions)
	})
	return runtime
}
