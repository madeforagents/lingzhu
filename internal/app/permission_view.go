package app

import (
	"lingzhu/internal/components"
	"lingzhu/internal/permission"

	"github.com/egoist/mygo/ui"
)

// permissionDialog asks the user to allow or refuse the open request.
func (a *App) permissionDialog(c *ui.Context) {
	modal := ui.Modal(c, &a.view.permissionOpen, func() {
		prompt := a.view.permission
		if prompt == nil {
			return
		}
		t := c.Theme()
		ui.Column(c).Width(460).Gap(12).Children(func() {
			ui.Text(c, a.text.PermissionTitle()).FontSize(18).Bold()
			ui.Text(c, a.permissionAction(prompt.action)).FontSize(13)
			if len(prompt.resources) > 0 {
				ui.Column(c).
					FillWidth().
					Padding(8, 10).
					Radius(7).
					Background(t.Surface).
					Gap(2).
					Children(func() {
						for _, resource := range prompt.resources {
							ui.Text(c, resource).
								Font("monospace").
								FontSize(11).
								TextColor(t.TextMuted).
								MaxLines(6)
						}
					})
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.Button(c, a.text.PermissionDeny()).Clicked() {
					a.decidePermission(permission.DenyOnce)
				}
				ui.Spacer(c)
				if len(prompt.save) > 0 {
					if ui.Button(c, a.text.PermissionAlways()).Clicked() {
						a.decidePermission(permission.AllowAlways)
					}
				}
				components.ContrastButton(c, a.text.PermissionOnce(), func() {
					a.decidePermission(permission.AllowOnce)
				})
			})
		})
	})
	if modal.Dismissed() && a.view.permission != nil {
		// An approval needs an explicit answer, so Escape and outside
		// clicks keep the dialog open.
		a.view.permissionOpen = true
	}
}

// permissionAction names what a request wants in the interface's language.
func (a *App) permissionAction(action string) string {
	switch action {
	case "read":
		return a.text.PermissionRead()
	case "glob":
		return a.text.PermissionGlob()
	case "grep":
		return a.text.PermissionGrep()
	case "edit":
		return a.text.PermissionEdit()
	case "shell":
		return a.text.PermissionShell()
	case "webfetch":
		return a.text.PermissionWebFetch()
	case "external_directory":
		return a.text.PermissionExternal()
	default:
		return a.text.PermissionOther()
	}
}
