package views

import (
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo/ui"
)

// SearchProps is the conversation search dialog's state, data and actions.
type SearchProps struct {
	Open     *bool
	Query    *string
	Seen     *string
	Index    *int
	Moved    *bool
	List     *ui.ListState
	Chats    []*agent.Conversation
	Text     locales.Messages
	OnClose  func()
	OnChoose func(*agent.Conversation)
}

// SearchDialog draws the conversation search as OpenCode's command palette: a field over the matches.
func SearchDialog(c *ui.Context, props SearchProps) {
	if !*props.Open {
		return
	}
	close := func() {
		*props.Open = false
		if props.OnClose != nil {
			props.OnClose()
		}
	}
	results := func() []*agent.Conversation {
		return viewmodel.SearchResults(props.Chats, *props.Query, props.Text)
	}
	t := c.Theme()
	w, h := c.Size()
	panelWidth := min(float32(680), w-32)
	panelHeight := min(h-96, 600)
	listHeight := min(panelHeight-49, 520)
	top := max((h-600)/2, 48)
	key := func(k ui.TextKey) bool {
		found := results()
		switch k.Key {
		case ui.KeyDown:
			if len(found) > 0 {
				*props.Index = min(*props.Index+1, len(found)-1)
				*props.Moved = true
			}
			return true
		case ui.KeyUp:
			if len(found) > 0 {
				*props.Index = max(*props.Index-1, 0)
				*props.Moved = true
			}
			return true
		case ui.KeyEnter:
			if *props.Index >= 0 && *props.Index < len(found) && props.OnChoose != nil {
				props.OnChoose(found[*props.Index])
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
						Label(props.Text.SearchChats())
					panel.Children(func() {
						ui.Column(c).
							FillWidth().
							Padding(6, 6, 2, 6).
							Children(func() {
								components.SearchField(c, components.SearchFieldProps{
									Text:        props.Query,
									Placeholder: props.Text.SearchChats(),
									Label:       props.Text.SearchChats(),
									CloseLabel:  props.Text.CloseSearch(),
									Height:      28,
									OnKey:       key,
									OnClose:     close,
								})
							})
						ui.Box(c).FillWidth().Height(1).Background(t.Border)
						ui.Column(c).
							FillWidth().
							Padding(6).
							Children(func() {
								if *props.Query != *props.Seen {
									*props.Seen = *props.Query
									*props.Index = 0
									*props.Moved = false
									*props.List = ui.ListState{}
								}
								found := results()
								if len(found) == 0 {
									*props.Index = -1
								} else if *props.Index < 0 {
									*props.Index = 0
								} else if *props.Index >= len(found) {
									*props.Index = len(found) - 1
								}
								if *props.Moved && *props.Index >= 0 {
									props.List.ScrollTo(*props.Index, ui.Start)
									*props.Moved = false
								}
								if len(found) == 0 {
									ui.Column(c).FillWidth().Height(120).Center().Children(func() {
										ui.Text(c, props.Text.NoMatchingChats()).
											FontSize(13).
											TextColor(t.TextMuted)
									})
								} else {
									props.List.Key = func(i int) any { return found[i].ID }
									ui.List(c, props.List, len(found), func(i int) {
										searchResultRow(c, props, found[i], i)
									}).
										FillWidth().
										MaxHeight(listHeight).
										Gap(2)
								}
							})
					})
					if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
						close()
					}
				})
		})
	})
}

// searchResultRow draws one match as OpenCode's compact row: its title and when it last changed.
func searchResultRow(c *ui.Context, props SearchProps, conv *agent.Conversation, i int) {
	t := c.Theme()
	title := viewmodel.ChatTitle(conv, props.Text)
	row := ui.ButtonBase(c).
		FillWidth().
		Height(32).
		KeepFocus().
		Justify(ui.Start).
		Padding(0, 8).
		Radius(6).
		Label(title)
	overlay := float32(0.06)
	if t.Dark {
		overlay = 0.10
	}
	if i == *props.Index {
		row.Background(t.Text.Alpha(overlay))
	} else if row.Hovered() {
		row.Background(t.Text.Alpha(overlay / 2))
	}
	row.Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).
				FontSize(13).
				FontWeight(500).
				TextColor(t.Text).
				MaxLines(1).
				Grow(1)
			if conv.Closed {
				ui.Text(c, props.Text.ClosedChat()).
					FontSize(10).
					TextColor(t.TextMuted)
			}
			if meta := viewmodel.RelativeTime(conv.UpdatedAt, time.Now(), props.Text); meta != "" {
				ui.Text(c, meta).
					FontSize(11).
					TextColor(t.TextMuted)
			}
		})
	})
	if row.Clicked() && props.OnChoose != nil {
		props.OnChoose(conv)
	}
}
