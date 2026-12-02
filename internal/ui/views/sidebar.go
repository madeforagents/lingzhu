package views

import (
	"strconv"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	"github.com/egoist/mygo/ui"
)

// sidebarWidth is how wide the conversation list is, in DIPs.
const sidebarWidth float32 = 240

// SidebarProps is the conversation list's data and actions.
type SidebarProps struct {
	Text          locales.Messages
	Chats         []*agent.Conversation
	Selected      *string
	Error         string
	Title         func(*agent.Conversation) string
	OnSelected    func(string)
	OnSearch      func()
	OnNewChat     func()
	OnPreferences func()
	OnAppearance  func()
	OnSettings    func()
	OnCloseChat   func(uint64)
}

// Sidebar draws the conversation list: search and a new chat above, the conversations, and settings below.
func Sidebar(c *ui.Context, props SidebarProps) {
	t := c.Theme()
	ui.Column(c).
		Width(sidebarWidth).
		FillHeight().
		Background(t.Surface).
		Padding(8).
		Gap(2).
		Children(func() {
			selected := *props.Selected
			props.Selected = &selected
			components.NavRow(c, components.NavRowProps{
				Label:   props.Text.ChatHistory(),
				Icon:    components.NavIconSearch,
				OnClick: props.OnSearch,
			})
			components.NavRow(c, components.NavRowProps{
				Label:   props.Text.NewChat(),
				Icon:    components.NavIconNewChat,
				Primary: true,
				OnClick: props.OnNewChat,
			})
			list := ui.Sidebar(c, props.Selected, func() {
				for _, conv := range props.Chats {
					if !conv.Closed {
						conversationItem(c, props, conv)
					}
				}
			}).
				Background(ui.Transparent).
				Padding(0).
				Margin(10, 0, 0, 0).
				Grow(1)
			if list.Changed() && props.OnSelected != nil {
				props.OnSelected(selected)
			}
			if props.Error != "" {
				ui.Text(c, props.Error).
					FontSize(11).
					TextColor(t.Danger).
					LineHeight(1.4)
			}
			settings := components.NavRow(c, components.NavRowProps{
				Label: props.Text.Settings(),
				Icon:  components.NavIconSliders,
			})
			settings.PopoverMenuButton(func(m *ui.Menu) {
				if m.Item(props.Text.Preferences()).Chosen() && props.OnPreferences != nil {
					props.OnPreferences()
				}
				if m.Item(props.Text.Appearance()).Chosen() && props.OnAppearance != nil {
					props.OnAppearance()
				}
				if m.Item(props.Text.Model()).Chosen() && props.OnSettings != nil {
					props.OnSettings()
				}
			}, ui.PopoverMenuButtonOptions{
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

// conversationItem draws one conversation as OpenCode's vertical tab: a flat 28px row, quiet until hovered.
func conversationItem(c *ui.Context, props SidebarProps, conv *agent.Conversation) {
	t := c.Theme()
	id := strconv.FormatUint(conv.ID, 10)
	chosen := id == *props.Selected
	item := ui.SidebarItem(c, id, nil, props.Title(conv)).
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
		item.Background(t.Text.Alpha(0.07))
	}
	if conv.Busy() {
		item.Children(func() {
			ui.Box(c).Size(6, 6).Background(t.Accent).Radius(3).AccessHidden(true)
		})
	}
	if item.Hovered() {
		item.Children(func() {
			background := t.SurfaceHover
			if chosen {
				background = t.Surface.Mix(t.Text, 0.07)
			}
			remove := ui.ButtonBase(c).
				Absolute().
				End(6).
				Top(6).
				Size(16, 16).
				Radius(4).
				Background(background).
				Label(props.Text.CloseChat()).
				Tooltip(props.Text.CloseChat())
			if remove.Hovered() {
				remove.Background(background.Mix(t.Text, 0.08))
			}
			remove.Children(func() {
				ui.Text(c, "×").FontSize(13).TextColor(t.TextMuted)
			})
			if props.OnCloseChat != nil {
				remove.OnClick(func() { props.OnCloseChat(conv.ID) })
			}
		})
	}
	item.ContextMenu(func(m *ui.Menu) {
		if m.Item(props.Text.CloseChat()).Chosen() && props.OnCloseChat != nil {
			props.OnCloseChat(conv.ID)
		}
	})
}
