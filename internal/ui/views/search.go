package views

import (
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SearchProps is the conversation search dialog's state, data and actions.
type SearchProps struct {
	Rev      *ui.Signal[uint64]
	Open     *ui.Signal[bool]
	Query    *ui.Signal[string]
	Index    *ui.Signal[int]
	Chats    func() []*agent.Conversation
	Text     locales.Messages
	OnClose  func()
	OnChoose func(*agent.Conversation)
}

// SearchDialog draws the conversation search as OpenCode's command palette: a field over the matches.
func SearchDialog(props SearchProps) {
	close := func() { props.Open.Set(false) }
	ui.Watch(props.Open.Get, func(open, prev bool) {
		if prev && !open && props.OnClose != nil {
			props.OnClose()
		}
	})
	ui.Watch(props.Query.Get, func(_, _ string) {
		props.Index.Set(0)
	})
	ui.Dialog(props.Open, func(panel ui.Element) {
		c := ui.Current()
		panel.Style(
			s.Width(func() s.Length {
				return s.Px(min(float32(680), c.Size().Get().Width-32))
			}),
			s.MaxHeight(func() s.Length {
				return s.Px(min(c.Size().Get().Height-96, 600))
			}),
			s.Radius(12),
			s.Background(s.Palette.Background),
			s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 32, Color: s.RGBA(0, 0, 0, 0.22)}),
		).Role(ui.RoleDialog).Label(props.Text.SearchChats())
		ui.Column().Style(s.Width(s.Fill), s.Padding(6, 6, 2, 6)).Children(func() {
			components.SearchField(components.SearchFieldProps{
				Text:        props.Query,
				Placeholder: props.Text.SearchChats(),
				Label:       props.Text.SearchChats(),
				CloseLabel:  props.Text.CloseSearch(),
				Height:      28,
				OnKey: func(k ui.TextKey) bool {
					found := searchResults(props)
					switch k.Key {
					case ui.KeyDown:
						if len(found) > 0 {
							props.Index.Set(min(props.Index.Peek()+1, len(found)-1))
						}
						return true
					case ui.KeyUp:
						if len(found) > 0 {
							props.Index.Set(max(props.Index.Peek()-1, 0))
						}
						return true
					case ui.KeyEnter:
						if i := props.Index.Peek(); i >= 0 && i < len(found) && props.OnChoose != nil {
							props.OnChoose(found[i])
						}
						return true
					}
					return false
				},
				OnClose: close,
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		ui.Column().Style(s.Width(s.Fill), s.Padding(6)).Children(func() {
			ui.Show(
				func() bool { return len(searchResults(props)) == 0 },
				func() {
					ui.Column().Style(s.Width(s.Fill), s.Height(120), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(props.Text.NoMatchingChats()).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
					})
				},
			)
			list := ui.List(
				func() []*agent.Conversation { return searchResults(props) },
				func(conv *agent.Conversation) uint64 { return conv.ID },
				func(conv *agent.Conversation, _ ui.ListRow) {
					searchResultRow(props, conv)
				},
			).Style(
				s.Width(s.Fill),
				s.MaxHeight(func() s.Length {
					return s.Px(min(c.Size().Get().Height-96, 600) - 49)
				}),
				s.Gap(2),
			)
			ui.Watch(props.Index.Get, func(i, _ int) {
				if i >= 0 {
					list.ScrollTo(i, s.Start)
				}
			})
		})
	})
}

// searchResults filters the conversations by the query.
func searchResults(props SearchProps) []*agent.Conversation {
	props.Rev.Get()
	return viewmodel.SearchResults(props.Chats(), props.Query.Get(), props.Text)
}

// searchResultRow draws one match as OpenCode's compact row: its title and when it last changed.
func searchResultRow(props SearchProps, conv *agent.Conversation) {
	title := viewmodel.ChatTitle(conv, props.Text)
	row := ui.ButtonBase().
		Style(
			s.Width(s.Fill), s.Height(32), s.Justify(s.Start), s.Padding(0, 8), s.Radius(6),
			s.Dynamic(func() s.Attr {
				if conv.ID == currentSearchID(props) {
					return s.Background(s.Palette.Text.Alpha(0.08))
				}
				return s.Attr{}
			}),
			s.Hover(s.Background(s.Palette.Text.Alpha(0.05))),
		).
		KeepFocus().
		Label(title)
	row.OnClick(func() {
		if props.OnChoose != nil {
			props.OnChoose(conv)
		}
	})
	row.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(s.Palette.Text), s.MaxLines(1), s.Grow(1))
			if conv.Closed {
				ui.Text(props.Text.ClosedChat()).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			}
			if meta := viewmodel.RelativeTime(conv.UpdatedAt, time.Now(), props.Text); meta != "" {
				ui.Text(meta).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}

// currentSearchID returns the conversation at the chosen index.
func currentSearchID(props SearchProps) uint64 {
	found := searchResults(props)
	i := props.Index.Get()
	if i >= 0 && i < len(found) {
		return found[i].ID
	}
	return 0
}
