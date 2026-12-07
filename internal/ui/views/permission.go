package views

import (
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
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
	Open       *ui.Signal[bool]
	Prompt     func() *PermissionPrompt
	Text       locales.Messages
	OnDecision func(permission.Decision)
}

// PermissionDialog asks the user to allow or refuse the open request and ignores dismissals.
func PermissionDialog(props PermissionProps) {
	ui.Watch(props.Open.Get, func(open, prev bool) {
		if prev && !open && props.Prompt() != nil {
			props.Open.Set(true)
		}
	})
	ui.Dialog(props.Open, func(panel ui.Element) {
		panel.Style(s.Width(460), s.Gap(12))
		ui.Dynamic(func() {
			prompt := props.Prompt()
			if prompt == nil {
				return
			}
			ui.Text(props.Text.PermissionTitle()).Style(s.FontSize(18), s.FontWeight(s.Bold))
			ui.Text(viewmodel.PermissionAction(prompt.Action, props.Text)).Style(s.FontSize(13))
			if len(prompt.Resources) > 0 {
				ui.Column().
					Style(s.Width(s.Fill), s.Padding(8, 10), s.Radius(7), s.Background(s.Palette.Surface), s.Gap(2)).
					Children(func() {
						for _, resource := range prompt.Resources {
							ui.Text(resource).
								Style(s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(6))
						}
					})
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Button(props.Text.PermissionDeny()).OnClick(func() {
					props.OnDecision(permission.DenyOnce)
				})
				ui.Spacer()
				if prompt.CanRemember {
					ui.Button(props.Text.PermissionAlways()).OnClick(func() {
						props.OnDecision(permission.AllowAlways)
					})
				}
				components.ContrastButton(props.Text.PermissionOnce(), func() {
					props.OnDecision(permission.AllowOnce)
				})
			})
		})
	})
}
