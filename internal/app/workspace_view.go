package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// pickWorkspace asks for a folder with the system's picker.
func (a *App) pickWorkspace(conv *agent.Conversation) {
	if a.Win == nil {
		return
	}
	win := a.Win
	title := a.text.ChooseWorkspace()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      win,
			Title:       title,
			DefaultPath: conv.Workspace,
			Directory:   true,
		})
		if err != nil {
			a.update(func() {
				a.chatErr = a.text.ErrWorkspace() + err.Error()
			})
			return
		}
		if len(paths) == 0 {
			return
		}
		workspace := paths[0]
		a.update(func() {
			a.chatErr = ""
			a.chooseWorkspace(conv, workspace)
		})
	}()
}

// workspaceMenu lists the folders the user worked in, newest first, and opens the system's picker for another.
func (a *App) workspaceMenu(conv *agent.Conversation) func(*ui.Menu) {
	return func(m *ui.Menu) {
		m.MaxWidth(360)
		for _, path := range a.recentWorkspaces {
			item := m.Item(viewmodel.WorkspaceName(path)).ID(path).Subtitle(path)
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
