package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/components"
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
			a.postEvent(workspacePickedEvent{conv: conv, err: err})
			return
		}
		if len(paths) == 0 {
			return
		}
		a.postEvent(workspacePickedEvent{conv: conv, path: paths[0]})
	}()
}

// applyWorkspacePicked applies the folder chosen in the system picker on the UI thread.
func (a *App) applyWorkspacePicked(conv *agent.Conversation, path string, err error) {
	if err != nil {
		a.chatErr = a.text.ErrWorkspace() + err.Error()
		return
	}
	a.chatErr = ""
	a.chooseWorkspace(conv, path)
}

// workspaceMenu lists the folders the user worked in, newest first, and opens the system's picker for another.
func (a *App) workspaceMenu(conv *agent.Conversation) func(*ui.Menu) {
	return func(m *ui.Menu) {
		m.MaxWidth(360)
		for _, path := range a.recentWorkspaces {
			components.MenuRadioItem(m, viewmodel.WorkspaceName(path), path, samePath(conv.Workspace, path), func() {
				a.chooseWorkspace(conv, path)
			}).ID(path)
		}
		if len(a.recentWorkspaces) > 0 {
			m.Separator()
		}
		m.Item(a.text.AddWorkspace()).OnClick(func() { a.pickWorkspace(conv) })
	}
}
