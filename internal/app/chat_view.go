package app

import (
	"strconv"

	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// chat draws the chosen conversation, its messages, and the composer.
func (a *App) chat() {
	ui.DynamicOn(
		func() string { return a.view.selectedSig.Get() },
		func(selected string) {
			id, _ := strconv.ParseUint(selected, 10, 64)
			views.Chat(&chatHost{a: a}, id)
		},
	)
}
