package app

import (
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// searchView is the conversation search dialog's state: whether it is open, what the field edits, and which result Enter opens.
type searchView struct {
	open  bool
	query string
	seen  string
	index int
	moved bool
	list  ui.ListState
}

// reset clears the search field and the results built for it.
func (v *searchView) reset() {
	v.query = ""
	v.seen = ""
	v.index = 0
	v.moved = false
	v.list = ui.ListState{}
}

// openSearch shows the conversation search dialog.
func (a *App) openSearch() {
	a.view.search.reset()
	a.view.search.open = true
}

// closeSearch closes the conversation search dialog.
func (a *App) closeSearch() {
	a.view.search.reset()
	a.view.search.open = false
	a.view.search.index = -1
}

// chooseSearchResult opens conv and closes the search.
func (a *App) chooseSearchResult(conv *agent.Conversation) {
	a.selectChat(conv)
	a.closeSearch()
}

// searchResults lists the conversations matching the search field.
func (a *App) searchResults() []*agent.Conversation {
	return viewmodel.SearchResults(a.chats, a.view.search.query, a.text)
}

// relativeTime says how long ago t was in the interface's language.
func (a *App) relativeTime(t time.Time) string {
	return viewmodel.RelativeTime(t, time.Now(), a.text)
}

// searchDialog draws the conversation search dialog.
func (a *App) searchDialog(c *ui.Context) {
	views.SearchDialog(c, views.SearchProps{
		Open:     &a.view.search.open,
		Query:    &a.view.search.query,
		Seen:     &a.view.search.seen,
		Index:    &a.view.search.index,
		Moved:    &a.view.search.moved,
		List:     &a.view.search.list,
		Chats:    a.chats,
		Text:     a.text,
		OnClose:  a.closeSearch,
		OnChoose: a.chooseSearchResult,
	})
}
