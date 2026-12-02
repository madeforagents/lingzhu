package app

import (
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// chat draws the chosen conversation, its messages, and the composer.
func (a *App) chat(c *ui.Context) {
	views.Chat(c, &chatHost{a: a}, a.current())
}
