package app

import (
	"lingzhu/internal/ui/views"
)

// loadThemeVariant reads the saved appearance theme.
func (a *App) loadThemeVariant() {
	if a.store == nil {
		return
	}
	variant, err := a.store.LoadThemeVariant()
	if err != nil {
		a.loadErr = a.text.ErrLoadSettings() + err.Error()
		return
	}
	a.themeVariant = variant
	a.view.theme.Set(variant)
}

// setThemeVariant applies an appearance theme and remembers it.
func (a *App) setThemeVariant(variant string) {
	a.themeVariant = variant
	a.view.theme.Set(variant)
	if a.store != nil {
		if err := a.store.SaveThemeVariant(variant); err != nil {
			a.settingsErr = a.text.ErrSaveSettings() + err.Error()
		}
	}
	a.touch()
}

// appearanceDialog shows the appearance settings over the window.
func (a *App) appearanceDialog() {
	views.AppearanceDialog(views.AppearanceProps{
		Open:       a.view.appearanceOpen,
		Text:       a.text,
		Theme:      a.view.theme,
		OnTheme:    a.setThemeVariant,
		ThemeNames: appearanceThemes,
		OnClose:    func() { a.view.appearanceOpen.Set(false) },
	})
}

// appearanceThemes are the theme names the appearance dialog offers, default first.
var appearanceThemes = []string{"", "slate", "sepia"}
