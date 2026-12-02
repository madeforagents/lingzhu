package app

import (
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// permissionDialog asks the user to allow or refuse the open request.
func (a *App) permissionDialog(c *ui.Context) {
	prompt := a.permission.Current()
	open := prompt != nil
	var active *views.PermissionPrompt
	if prompt != nil {
		active = &views.PermissionPrompt{
			Action:      prompt.action,
			Resources:   prompt.resources,
			CanRemember: len(prompt.save) > 0,
		}
	}
	views.PermissionDialog(c, views.PermissionProps{
		Open:       &open,
		Prompt:     active,
		Text:       a.text,
		OnDecision: a.decidePermission,
	})
}
