package app

import (
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// permissionDialog asks the user to allow or refuse the open request.
func (a *App) permissionDialog() {
	ui.Watch(a.view.permissionRev.Get, func(_, _ uint64) {
		a.view.permissionOpen.Set(a.permission.Current() != nil)
	})
	views.PermissionDialog(views.PermissionProps{
		Open: a.view.permissionOpen,
		Prompt: func() *views.PermissionPrompt {
			a.view.permissionRev.Get()
			prompt := a.permission.Current()
			if prompt == nil {
				return nil
			}
			return &views.PermissionPrompt{
				Action:      prompt.action,
				Resources:   prompt.resources,
				CanRemember: len(prompt.save) > 0,
			}
		},
		Text: a.text,
		OnDecision: func(decision viewmodel.PermissionDecision) {
			switch decision {
			case viewmodel.AllowOnce:
				a.decidePermission(permission.AllowOnce)
			case viewmodel.AllowAlways:
				a.decidePermission(permission.AllowAlways)
			default:
				a.decidePermission(permission.DenyOnce)
			}
		},
	})
}
