package app

import (
	"strings"

	"lingzhu/internal/locales"

	"github.com/egoist/mygo"
)

// useLanguage shows the interface in tag, source for empty, and marks the preference the language dialog shows.
func (a *App) useLanguage(tag string) {
	a.text = locales.In(tag)
	a.language = preferredLanguage(tag)
}

// setLanguage shows the interface in tag and remembers it for the next launches.
func (a *App) setLanguage(tag string) {
	a.useLanguage(tag)
	if a.Win != nil {
		mygo.App.SetLocale(tag)
	}
}

// preferredLanguage is the language of the two the app ships that tag reads best.
func preferredLanguage(tag string) string {
	if strings.HasPrefix(tag, "zh") || tag == "" {
		return "zh-Hans"
	}
	return "en"
}
