package app

import (
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// secretDialog asks the user to enter an environment secret in a masked field.
func (a *App) secretDialog() {
	ui.Watch(a.view.secretRev.Get, func(_, _ uint64) {
		prompt := a.secret.Current()
		a.view.secretOpen.Set(prompt != nil)
		if prompt == nil {
			a.view.secretSeen = nil
			a.view.secretValue.Set("")
			return
		}
		if a.view.secretSeen != prompt {
			a.view.secretSeen = prompt
			a.view.secretValue.Set("")
			a.view.secretReveal.Set(false)
		}
	})
	views.SecretDialog(views.SecretProps{
		Open: a.view.secretOpen,
		Prompt: func() *views.SecretPrompt {
			a.view.secretRev.Get()
			prompt := a.secret.Current()
			if prompt == nil {
				return nil
			}
			return &views.SecretPrompt{
				Name:     prompt.name,
				Reason:   prompt.reason,
				Scope:    prompt.scope,
				CanScope: prompt.projectKey != "",
				Error:    prompt.err,
			}
		},
		Value:  a.view.secretValue,
		Reveal: a.view.secretReveal,
		Text:   a.text,
		OnToggleScope: func() {
			a.toggleSecretScope()
		},
		OnToggleReveal: func() {
			a.view.secretReveal.Set(!a.view.secretReveal.Peek())
			a.touchScopes(scopeSecret)
		},
		OnSave: func() {
			a.saveSecret(a.view.secretValue.Peek())
		},
		OnDismiss: a.dismissSecret,
	})
}
