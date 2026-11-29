package app

import (
	"sort"
	"strings"
	"time"

	"lingzhu/internal/agent"
	"lingzhu/internal/components"

	"github.com/egoist/mygo/ui"
)

// openSearch shows the conversation search dialog.
func (a *App) openSearch() {
	a.view.searchOpen = true
	a.view.searchQuery = ""
	a.view.searchSeen = ""
	a.view.searchIndex = 0
	a.view.searchMoved = false
	a.view.searchList = ui.ListState{}
}

// closeSearch closes the conversation search dialog.
func (a *App) closeSearch() {
	a.view.searchOpen = false
	a.view.searchQuery = ""
	a.view.searchSeen = ""
	a.view.searchIndex = -1
	a.view.searchMoved = false
}

// chooseSearchResult opens conv and closes the search.
func (a *App) chooseSearchResult(conv *agent.Conversation) {
	a.selectChat(conv)
	a.closeSearch()
}

// searchResults are the conversations whose title or messages hold the
// query, all of them while it is empty.
func (a *App) searchResults() []*agent.Conversation {
	query := strings.ToLower(strings.TrimSpace(a.view.searchQuery))
	out := make([]*agent.Conversation, 0, len(a.chats))
	for _, conv := range a.chats {
		if query == "" ||
			strings.Contains(strings.ToLower(a.chatTitle(conv)), query) ||
			a.messageHolds(conv, query) {
			out = append(out, conv)
		}
	}
	// OpenCode lists the latest sessions first.
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out
}

// messageHolds reports whether one of conv's messages holds the lower-case
// query.
func (a *App) messageHolds(conv *agent.Conversation, query string) bool {
	for _, m := range conv.Messages {
		if strings.Contains(strings.ToLower(m.Text), query) {
			return true
		}
	}
	return false
}

// relativeTime says how long ago t was, as OpenCode's session rows do.
func (a *App) relativeTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	elapsed := time.Since(t)
	switch {
	case elapsed < time.Minute:
		return a.text.TimeJustNow()
	case elapsed < time.Hour:
		return a.text.TimeMinutesAgo(int(elapsed / time.Minute))
	case elapsed < 24*time.Hour:
		return a.text.TimeHoursAgo(int(elapsed / time.Hour))
	case elapsed < 7*24*time.Hour:
		return a.text.TimeDaysAgo(int(elapsed / (24 * time.Hour)))
	}
	return t.Format("2006-01-02")
}

// searchDialog draws the conversation search over the window, as OpenCode's
// compact command palette: a field over a hairline, the matches beneath. The
// field keeps its place near the window's top as the results come and go.
func (a *App) searchDialog(c *ui.Context) {
	if !a.view.searchOpen {
		return
	}
	t := c.Theme()
	w, h := c.Size()
	panelWidth := min(float32(680), w-32)
	panelHeight := min(h-96, 600)
	listHeight := min(panelHeight-49, 520)
	top := max((h-600)/2, 48)
	key := func(k ui.TextKey) bool {
		results := a.searchResults()
		switch k.Key {
		case ui.KeyDown:
			if len(results) > 0 {
				a.view.searchIndex = min(a.view.searchIndex+1, len(results)-1)
				a.view.searchMoved = true
			}
			return true
		case ui.KeyUp:
			if len(results) > 0 {
				a.view.searchIndex = max(a.view.searchIndex-1, 0)
				a.view.searchMoved = true
			}
			return true
		case ui.KeyEnter:
			if a.view.searchIndex >= 0 && a.view.searchIndex < len(results) {
				a.chooseSearchResult(results[a.view.searchIndex])
			}
			return true
		}
		return false
	}
	ui.Overlay(c, func() {
		back := ui.Box(c).
			Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Background(ui.RGBA(0, 0, 0, 0.4)).
			Modal()
		back.Children(func() {
			ui.Column(c).
				FillWidth().
				Height(h).
				Padding(top, 0, 0, 0).
				AlignItems(ui.Center).
				Children(func() {
					panel := ui.Column(c).
						Width(panelWidth).
						MaxHeight(panelHeight).
						Radius(12).
						Background(t.Background).
						Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.22)).
						Role(ui.RoleDialog).
						Label(a.text.SearchChats())
					panel.Children(func() {
						ui.Column(c).
							FillWidth().
							Padding(6, 6, 2, 6).
							Children(func() {
								components.SearchField(c, components.SearchFieldProps{
									Text:        &a.view.searchQuery,
									Placeholder: a.text.SearchChats(),
									Label:       a.text.SearchChats(),
									CloseLabel:  a.text.CloseSearch(),
									Height:      28,
									OnKey:       key,
									OnClose:     a.closeSearch,
								})
							})
						ui.Box(c).FillWidth().Height(1).Background(t.Border)
						ui.Column(c).
							FillWidth().
							Padding(6).
							Children(func() {
								if a.view.searchQuery != a.view.searchSeen {
									a.view.searchSeen = a.view.searchQuery
									a.view.searchIndex = 0
									a.view.searchMoved = false
									a.view.searchList = ui.ListState{}
								}
								results := a.searchResults()
								if len(results) == 0 {
									a.view.searchIndex = -1
								} else if a.view.searchIndex < 0 {
									a.view.searchIndex = 0
								} else if a.view.searchIndex >= len(results) {
									a.view.searchIndex = len(results) - 1
								}
								if a.view.searchMoved && a.view.searchIndex >= 0 {
									a.view.searchList.ScrollTo(a.view.searchIndex, ui.Start)
									a.view.searchMoved = false
								}
								if len(results) == 0 {
									ui.Column(c).FillWidth().Height(120).Center().Children(func() {
										ui.Text(c, a.text.NoMatchingChats()).
											FontSize(13).
											TextColor(t.TextMuted)
									})
								} else {
									a.view.searchList.Key = func(i int) any { return results[i].ID }
									ui.List(c, &a.view.searchList, len(results), func(i int) {
										a.searchResultRow(c, results[i], i)
									}).
										FillWidth().
										MaxHeight(listHeight).
										Gap(2)
								}
							})
					})
					if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
						a.closeSearch()
					}
				})
		})
	})
}

// searchResultRow draws one match as OpenCode's compact row: its title and
// when it last changed.
func (a *App) searchResultRow(c *ui.Context, conv *agent.Conversation, i int) {
	t := c.Theme()
	row := ui.ButtonBase(c).
		FillWidth().
		Height(32).
		KeepFocus().
		Justify(ui.Start).
		Padding(0, 8).
		Radius(6).
		Label(a.chatTitle(conv))
	overlay := float32(0.06)
	if t.Dark {
		overlay = 0.10
	}
	if i == a.view.searchIndex {
		row.Background(t.Text.Alpha(overlay))
	} else if row.Hovered() {
		row.Background(t.Text.Alpha(overlay / 2))
	}
	row.Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.chatTitle(conv)).
				FontSize(13).
				FontWeight(500).
				TextColor(t.Text).
				MaxLines(1).
				Grow(1)
			if conv.Closed {
				ui.Text(c, a.text.ClosedChat()).
					FontSize(10).
					TextColor(t.TextMuted)
			}
			if meta := a.relativeTime(conv.UpdatedAt); meta != "" {
				ui.Text(c, meta).
					FontSize(11).
					TextColor(t.TextMuted)
			}
		})
	})
	if row.Clicked() {
		a.chooseSearchResult(conv)
	}
}
