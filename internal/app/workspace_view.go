package app

import (
	"lingzhu/internal/assistant/agent"

	"github.com/egoist/mygo/ui"
)

// workspaceMenu lists the folders the user worked in, newest first, and opens the system's picker for another.
func (a *App) workspaceMenu(conv *agent.Conversation) func(*ui.Menu) {
	return func(m *ui.Menu) {
		m.MaxWidth(360)
		for _, path := range a.recentWorkspaces {
			item := m.Item(workspaceName(path)).ID(path).Subtitle(path)
			if item.Radio(samePath(conv.Workspace, path)).Chosen() {
				a.chooseWorkspace(conv, path)
			}
		}
		if len(a.recentWorkspaces) > 0 {
			m.Separator()
		}
		if m.Item(a.text.AddWorkspace()).Chosen() {
			a.pickWorkspace(conv)
		}
	}
}
