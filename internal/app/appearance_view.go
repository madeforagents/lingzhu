package app

import (
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// appearanceDialog shows the appearance settings over the window.
func (a *App) appearanceDialog(c *ui.Context) {
	views.AppearanceDialog(c, views.AppearanceProps{
		Open:        &a.view.appearanceOpen,
		Title:       a.text.Appearance(),
		Placeholder: a.text.AppearancePlaceholder(),
		CloseLabel:  a.text.Close(),
		OnClose:     func() { a.view.appearanceOpen = false },
	})
}
