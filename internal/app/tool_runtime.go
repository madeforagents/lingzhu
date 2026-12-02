package app

import (
	"context"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/workspace/tool"
)

// toolRuntime offers the workspace's tools to conv.
func (a *App) toolRuntime(conv *agent.Conversation) agent.ToolExecutor {
	if conv.Workspace == "" {
		return nil
	}
	runtime := tool.NewRuntime(conv.Workspace, conv.SessionID, a.authorizeTool)
	if a.store != nil {
		runtime.SetOutputSaver(a.store.SaveOutput)
	}
	runtime.SetJobs(a.jobs, conv.ID)
	runtime.SetQuestionHandler(func(ctx context.Context, questions []tool.QuestionPrompt) ([][]string, error) {
		return a.askQuestions(ctx, questions)
	})
	return runtime
}
