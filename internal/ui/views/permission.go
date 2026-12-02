package views

import (
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo/ui"
)

// PermissionPrompt is the request the permission dialog shows.
type PermissionPrompt struct {
	Action      string
	Resources   []string
	CanRemember bool
}

// PermissionProps is the permission dialog's state and actions.
type PermissionProps struct {
	Open       *bool
	Prompt     *PermissionPrompt
	Text       locales.Messages
	OnDecision func(permission.Decision)
}

// PermissionDialog asks the user to allow or refuse the open request and ignores dismissals.
func PermissionDialog(c *ui.Context, props PermissionProps) {
	modal := ui.Modal(c, props.Open, func() {
		prompt := props.Prompt
		if prompt == nil {
			return
		}
		t := c.Theme()
		ui.Column(c).Width(460).Gap(12).Children(func() {
			ui.Text(c, props.Text.PermissionTitle()).FontSize(18).Bold()
			ui.Text(c, viewmodel.PermissionAction(prompt.Action, props.Text)).FontSize(13)
			if len(prompt.Resources) > 0 {
				ui.Column(c).
					FillWidth().
					Padding(8, 10).
					Radius(7).
					Background(t.Surface).
					Gap(2).
					Children(func() {
						for _, resource := range prompt.Resources {
							ui.Text(c, resource).
								Font("monospace").
								FontSize(11).
								TextColor(t.TextMuted).
								MaxLines(6)
						}
					})
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.Button(c, props.Text.PermissionDeny()).Clicked() {
					props.OnDecision(permission.DenyOnce)
				}
				ui.Spacer(c)
				if prompt.CanRemember {
					if ui.Button(c, props.Text.PermissionAlways()).Clicked() {
						props.OnDecision(permission.AllowAlways)
					}
				}
				components.ContrastButton(c, props.Text.PermissionOnce(), func() {
					props.OnDecision(permission.AllowOnce)
				})
			})
		})
	})
	if modal.Dismissed() && props.Prompt != nil {
		*props.Open = true
	}
}
