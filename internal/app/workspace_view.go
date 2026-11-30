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
	ui.Row(c).Justify(ui.Center).Children(func() {
		chip := components.Chip(c, components.ChipProps{
			Label:         label,
			LabelMaxWidth: 320,
			Chevron:       true,
			AccessLabel:   a.text.ChooseWorkspace(),
		})
		chip.PopoverMenuButton(a.workspaceMenu(conv))
	})
}

// workspaceButton shows the conversation's folder and lists the recent
// ones.
func (a *App) workspaceButton(c *ui.Context, conv *agent.Conversation) {
	t := c.Theme()
	label := a.text.NoWorkspace()
	if conv.Workspace != "" {
		label = workspaceName(conv.Workspace)
	}
	button := ui.ButtonBase(c).Height(24).Padding(0, 8).Radius(6).Label(label)
	if button.Hovered() {
		button.Background(t.Surface)
	}
	button.Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).MaxLines(1).MaxWidth(130)
		ui.Text(c, "▾").FontSize(9).TextColor(t.TextMuted)
	})
	button.PopoverMenuButton(a.workspaceMenu(conv))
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
