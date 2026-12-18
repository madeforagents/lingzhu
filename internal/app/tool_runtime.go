package app

import (
	"context"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/workspace/skills"
	"lingzhu/internal/workspace/tool"
)

// toolRuntime offers the workspace's tools to conv.
func (a *App) toolRuntime(conv *agent.Conversation) *tool.Runtime {
	return a.toolRuntimeWith(conv, a.skillsCatalog(conv.Workspace))
}

// toolRuntimeWith offers the workspace's tools to conv, loading skills from catalog.
func (a *App) toolRuntimeWith(conv *agent.Conversation, catalog *skills.Catalog) *tool.Runtime {
	if conv.Workspace == "" {
		return nil
	}
	runtime := tool.NewRuntime(conv.Workspace, conv.SessionID, func(ctx context.Context, req permission.Request) error {
		return a.authorizeTool(ctx, conv.ID, req)
	})
	runtime.SetActiveTools(conv.ActiveTools)
	runtime.SetHiddenTools(a.hiddenToolsFor(conv)...)
	if catalog != nil && len(catalog.Skills()) > 0 {
		runtime.SetSkillLoader(func(id string) (string, bool) { return skillText(catalog, id) })
	}
	runtime.SetSubagentHandler(a.subagentHandler(conv))
	runtime.SetCancelSubagentHandler(func(id string) tool.CancelOutcome { return a.cancelSubagent(conv, id) })
	runtime.SetSessionHandler(a.sessionToolsHandler(conv))
	runtime.SetModelsHandler(a.modelsHandler(conv))
	if a.mcp != nil {
		runtime.SetMCP(a.mcp)
	}
	if a.store != nil {
		runtime.SetOutputSaver(a.store.SaveOutput)
		runtime.SetBackupHandler(a.store.SaveFileBackup)
	}
	runtime.SetJobs(a.background.manager, conv.ID)
	runtime.SetSearchProvider(a.searchProviderFor())
	runtime.SetPlanMode(conv.Mode == agent.ModePlan)
	workspace := conv.Workspace
	if a.instr != nil {
		runtime.SetNestedInstructionsWithFiles(func(path string) (string, []string) {
			return a.instr.NestedWithFiles(workspace, path)
		})
	}
	runtime.SetSecretProvider(
		func() map[string]string { return a.envSecretValues(workspace) },
		func(text string) string { return a.redactEnvSecrets(workspace, text) },
	)
	runtime.SetQuestionHandler(func(ctx context.Context, questions []tool.QuestionPrompt) ([][]string, error) {
		return a.askQuestions(ctx, conv.ID, questions)
	})
	runtime.SetRequestSecretHandler(func(ctx context.Context, req tool.SecretRequest) (tool.SecretResult, error) {
		return a.requestSecret(ctx, conv.ID, workspace, req)
	})
	return runtime
}
