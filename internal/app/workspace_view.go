package app

import (
	"lingzhu/internal/agent"
	"lingzhu/internal/components"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// draftWorkspace lets a draft choose its folder between the welcome and the
// composer.
func (a *App) draftWorkspace(c *ui.Context, conv *agent.Conversation) {
	label := a.text.NoWorkspace()
	if conv.Workspace != "" {
		label = workspaceName(conv.Workspace)
	}
	t := c.Theme()
	ui.Row(c).Justify(ui.Center).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, a.text.WorkspaceFrom()).FontSize(12).TextColor(t.TextMuted)
		chip := components.Chip(c, components.ChipProps{
			Label:         label,
			LabelMaxWidth: 320,
			Chevron:       true,
			AccessLabel:   a.text.ChooseWorkspace(),
		})
		chip.PopoverMenuButton(a.workspaceMenu(conv))
		if start := a.text.WorkspaceStart(); start != "" {
			ui.Text(c, start).FontSize(12).TextColor(t.TextMuted)
		}
	})
}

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
