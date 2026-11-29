package app

import (
	"strconv"

	"lingzhu/internal/agent"
	"lingzhu/internal/components"

	"github.com/egoist/mygo/ui"
)

// sidebarWidth is how wide the conversation list is, in DIPs.
const sidebarWidth float32 = 240

// sidebar draws the conversation list: search and a new chat above, the
// conversations, and settings below.
func (a *App) sidebar(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).
		Width(sidebarWidth).
		FillHeight().
		Background(t.Surface).
		Padding(8).
		Gap(2).
		Children(func() {
			components.NavRow(c, components.NavRowProps{
				Label:   a.text.SearchChats(),
				Icon:    components.NavIconSearch,
				OnClick: a.openSearch,
			})
			components.NavRow(c, components.NavRowProps{
				Label:   a.text.NewChat(),
				Icon:    components.NavIconPlus,
				Primary: true,
				OnClick: func() { a.newChat() },
			})
			list := ui.Sidebar(c, &a.selected, func() {
				for _, conv := range a.chats {
					if !conv.Closed {
						a.conversationItem(c, conv)
					}
				}
			}).
				Background(ui.Transparent).
				Padding(0).
				Margin(10, 0, 0, 0).
				Grow(1)
			if list.Changed() {
				a.saveSelected()
			}
			if a.chatErr != "" {
				ui.Text(c, a.chatErr).
					FontSize(11).
					TextColor(t.Danger).
					LineHeight(1.4)
			}
			settings := components.NavRow(c, components.NavRowProps{
				Label: a.text.Settings(),
				Icon:  components.NavIconSliders,
			})
			settings.PopoverMenuButton(func(m *ui.Menu) {
				if m.Item(a.text.Preferences()).Chosen() {
					a.openPreferences()
				}
				if m.Item(a.text.Appearance()).Chosen() {
					a.view.appearanceOpen = true
				}
				if m.Item(a.text.Model()).Chosen() {
					a.openSettings()
				}
			}, ui.PopoverMenuButtonOptions{
				// Opens above the row, at the window's bottom edge.
				At:   ui.AnchorTopStart,
				Self: ui.AnchorBottomStart,
				Panel: func(panel ui.Element) {
					components.MenuPanel(c, panel)
				},
				Item: func(item ui.Element) {
					components.MenuItem(c, item)
				},
			})
		})
}

// conversationItem draws one conversation as OpenCode's vertical tab: a
// flat 28px row, quiet until hovered, with a faint overlay while chosen.
func (a *App) conversationItem(c *ui.Context, conv *agent.Conversation) {
	t := c.Theme()
	id := strconv.FormatUint(conv.ID, 10)
	chosen := id == a.selected
	item := ui.SidebarItem(c, id, nil, a.chatTitle(conv)).
		Height(28).
		Padding(0, 6).
		Gap(8).
		Radius(6)
	ink := t.TextMuted
	if chosen || item.Hovered() {
		ink = t.Text
	}
	item.TextColor(ink)
	if chosen {
		// The sidebar's own accent fills the chosen row while it has the
		// focus; a faint overlay keeps the list quiet either way.
		item.Background(t.Text.Alpha(0.07))
	}
	if conv.Streaming() {
		item.Children(func() {
			ui.Box(c).Size(6, 6).Background(t.Accent).Radius(3).AccessHidden(true)
		})
	}
	if item.Hovered() {
		item.Children(func() {
			ui.Spacer(c)
			remove := ui.ButtonBase(c).
				Size(18, 18).
				Radius(4).
				Label(a.text.CloseChat())
			if remove.Hovered() {
				remove.Background(t.Text.Alpha(0.08))
			}
			remove.Children(func() {
				ui.Text(c, "×").FontSize(13).TextColor(t.TextMuted)
			})
			if remove.Clicked() {
				a.closeChat(conv.ID)
			}
		})
	}
	item.ContextMenu(func(m *ui.Menu) {
		if m.Item(a.text.CloseChat()).Chosen() {
			a.closeChat(conv.ID)
		}
	})
}
