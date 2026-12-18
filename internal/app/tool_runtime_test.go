package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/workspace/tool"
)

// toolRuntime offers the workspace's tools to conv for tests.
func (a *App) toolRuntime(conv *agent.Conversation) *tool.Runtime {
	return a.toolRuntimeWith(conv, a.skillsCatalog(conv.Workspace))
}
