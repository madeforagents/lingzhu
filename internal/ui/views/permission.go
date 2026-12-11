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
		components.Dialog(panel, 480, false)
		ui.Dynamic(func() {
			prompt := props.Prompt()
			if prompt == nil {
				return
			}
			components.DialogHeader(props.Text.PermissionTitle(), "", nil)
			ui.Text(viewmodel.PermissionAction(prompt.Action, props.Text)).
				Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.5))
			if len(prompt.Resources) > 0 {
				ui.Column().
					Style(
						s.Width(s.Fill), s.Padding(10, 12), s.Radius(6), s.Gap(2),
						s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					).
					Children(func() {
						for _, resource := range prompt.Resources {
							ui.Text(resource).
								Style(s.Font("monospace"), s.FontSize(13), s.TextColor(s.Palette.Text), s.MaxLines(6)).
								Selectable()
						}
					})
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				components.NeutralButton(props.Text.PermissionDeny(), func() {
					props.OnDecision(permission.DenyOnce)
				})
				ui.Spacer()
				if prompt.CanRemember {
					components.NeutralButton(props.Text.PermissionAlways(), func() {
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
