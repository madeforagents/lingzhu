package views

import (
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SecretPrompt is the environment secret the dialog asks for.
type SecretPrompt struct {
	Name     string
	Reason   string
	Scope    string
	CanScope bool
	Error    string
}

// SecretProps is the secret dialog's state and actions.
type SecretProps struct {
	Open           *ui.Signal[bool]
	Prompt         func() *SecretPrompt
	Value          *ui.Signal[string]
	Reveal         *ui.Signal[bool]
	Text           locales.Messages
	OnToggleScope  func()
	OnToggleReveal func()
	OnSave         func()
	OnDismiss      func()
}

// SecretDialog asks the user to enter an environment secret in a masked field.
func SecretDialog(props SecretProps) {
	ui.Watch(props.Open.Get, func(open, prev bool) {
		if prev && !open && props.Prompt() != nil && props.OnDismiss != nil {
			props.OnDismiss()
		}
	})
	ui.Dialog(props.Open, func(panel ui.Element) {
		components.Dialog(panel, 520, false)
		ui.Dynamic(func() {
			prompt := props.Prompt()
			if prompt == nil {
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(props.Text.SecretTitle(prompt.Name)).Style(s.FontSize(15), s.FontWeight(530), s.Grow(1))
				if prompt.CanScope {
					label := props.Text.SecretScopeProject()
					if prompt.Scope == "global" {
						label = props.Text.SecretScopeGlobal()
					}
					components.NeutralButton(label, func() {
						if props.OnToggleScope != nil {
							props.OnToggleScope()
						}
					})
				}
			})
			if prompt.Reason != "" {
				ui.Text(prompt.Reason).
					Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.45), s.MaxLines(3))
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				in := components.QuietTextInput(props.Value)
				in.Password(func() bool { return !props.Reveal.Get() })
				in.Placeholder(props.Text.SecretPlaceholder())
				in.Label(prompt.Name)
				in.AutoFocus()
				in.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEnter && k.Mods == 0 {
						saveSecret(props)
						return true
					}
					return false
				})
				in.Style(s.Grow(1), s.Height(34))
				ui.Dynamic(func() {
					revealLabel := props.Text.SecretShow()
					if props.Reveal.Get() {
						revealLabel = props.Text.SecretHide()
					}
					components.NeutralButton(revealLabel, func() {
						if props.OnToggleReveal != nil {
							props.OnToggleReveal()
						}
					})
				})
			})
			if prompt.Error != "" {
				ui.Text(prompt.Error).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
			}
			ui.Row().
				Style(
					s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(12, 0, 0, 0),
					s.BorderColor(s.Palette.Border), s.BorderWidth(1, 0, 0, 0),
				).
				Children(func() {
					components.NeutralButton(props.Text.SecretCancel(), func() {
						if props.OnDismiss != nil {
							props.OnDismiss()
						}
					})
					ui.Spacer()
					components.ContrastButton(props.Text.SecretSave(), func() {
						saveSecret(props)
					})
				})
		})
	})
}

// saveSecret asks the dialog to save the typed value.
func saveSecret(props SecretProps) {
	if props.OnSave != nil {
		props.OnSave()
	}
}
