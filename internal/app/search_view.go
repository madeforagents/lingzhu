package app

import (
	"lingzhu/internal/assistant/agent"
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

// chooseSearchResult opens conv and closes the search.
func (a *App) chooseSearchResult(conv *agent.Conversation) {
	if live := a.conversation(conv.ID); live != nil {
		conv = live
	}
	a.selectChat(conv)
	a.closeSearch()
}

// searchDialog draws the conversation search dialog.
func (a *App) searchDialog() {
	views.SearchDialog(views.SearchProps{
		Rev:   a.view.rev,
		Open:  a.view.search.open,
		Query: a.view.search.query,
		Index: a.view.search.index,
		Chats: func() []*agent.Conversation {
			out := make([]*agent.Conversation, len(a.chats))
			for i, conv := range a.chats {
				out[i] = conv.View()
			}
			return out
		},
		Text:     a.text,
		OnClose:  a.closeSearch,
		OnChoose: a.chooseSearchResult,
	})
}
