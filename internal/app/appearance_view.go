package app

import (
	"lingzhu/internal/ui/views"
)

// appearanceDialog shows the appearance settings over the window.
func (a *App) appearanceDialog() {
	views.AppearanceDialog(views.AppearanceProps{
		Open:        a.view.appearanceOpen,
		Title:       a.text.Appearance(),
		Placeholder: a.text.AppearancePlaceholder(),
		CloseLabel:  a.text.Close(),
		OnClose:     func() { a.view.appearanceOpen.Set(false) },
	})
}
