package app

import (
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// chat draws the chosen conversation, its messages, and the composer.
func (a *App) chat() {
	ui.DynamicOn(
		func() uint64 {
			a.view.rev.Get()
			if conv := a.current(); conv != nil {
				return conv.ID
			}
			return 0
		},
		func(uint64) {
			views.Chat(&chatHost{a: a}, a.current())
		},
	)
}
