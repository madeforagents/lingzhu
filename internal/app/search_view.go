package app

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/ui/views"

	"github.com/egoist/mygo/ui"
)

// searchView is the conversation search dialog's state.
type searchView struct {
	open  *ui.Signal[bool]
	query *ui.Signal[string]
	index *ui.Signal[int]
}

// newSearchView returns a search dialog's state.
func newSearchView() searchView {
	return searchView{
		open:  ui.NewSignal(false),
		query: ui.NewSignal(""),
		index: ui.NewSignal(0),
	}
}

// reset clears the search field and the results built for it.
func (v *searchView) reset() {
	v.query.Set("")
	v.index.Set(0)
}

// openSearch shows the conversation search dialog.
func (a *App) openSearch() {
	a.view.search.reset()
	a.view.search.open.Set(true)
}

// closeSearch closes the conversation search dialog.
func (a *App) closeSearch() {
	a.view.search.reset()
	a.view.search.open.Set(false)
	a.view.search.index.Set(-1)
}

// chooseSearchResult opens the conversation with id and closes the search.
func (a *App) chooseSearchResult(id uint64) {
	conv := a.conversation(id)
	if conv == nil {
		return
	}
	a.captureTimelinePlace()
	a.selectChat(conv)
	a.closeSearch()
}

// searchItems filters the conversations for the search dialog.
func (a *App) searchItems(query string) []viewmodel.SearchItem {
	chats := make([]*agent.Conversation, len(a.chats))
	for i, conv := range a.chats {
		chats[i] = conv.View()
	}
	found := viewmodel.SearchResults(chats, query, a.text)
	out := make([]viewmodel.SearchItem, len(found))
	for i, conv := range found {
		out[i] = viewmodel.SearchItem{
			ID:        conv.ID,
			Title:     viewmodel.ChatTitle(conv, a.text),
			Closed:    conv.Closed,
			UpdatedAt: conv.UpdatedAt,
		}
	}
	return out
}

// searchDialog draws the conversation search dialog.
func (a *App) searchDialog() {
	views.SearchDialog(views.SearchProps{
		Rev:   a.view.sidebarRev,
		Open:  a.view.search.open,
		Query: a.view.search.query,
		Index: a.view.search.index,
		Results: func(query string) []viewmodel.SearchItem {
			a.view.sidebarRev.Get()
			return a.searchItems(query)
		},
		Text:     a.text,
		OnClose:  a.closeSearch,
		OnChoose: a.chooseSearchResult,
	})
}
