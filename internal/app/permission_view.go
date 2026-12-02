package app

import (
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// showPermission opens the dialog while a request waits and closes it otherwise.
func (a *App) showPermission() {
	a.view.permissionOpen = a.permission.Current() != nil
}

// permissionDialog asks the user to allow or refuse the open request.
func (a *App) permissionDialog(c *ui.Context) {
	prompt := a.permission.Current()
	var active *views.PermissionPrompt
	if prompt != nil {
		active = &views.PermissionPrompt{
			Action:      prompt.action,
			Resources:   prompt.resources,
			CanRemember: len(prompt.save) > 0,
		}
	}
	views.PermissionDialog(c, views.PermissionProps{
		Open:       &a.view.permissionOpen,
		Prompt:     active,
		Text:       a.text,
		OnDecision: a.decidePermission,
	})
}
