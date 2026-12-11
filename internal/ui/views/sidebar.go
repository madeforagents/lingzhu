package views

import (
	"strconv"

	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sidebarWidth is how wide the conversation list is, in DIPs.
const sidebarWidth float32 = 240

// SidebarChat is one conversation as the sidebar lists it.
type SidebarChat struct {
	ID    uint64
	Title string
	Busy  bool
}

// SidebarProps is the conversation list's data and actions.
type SidebarProps struct {
	Rev           *ui.Signal[uint64]
	Text          locales.Messages
	Chats         func() []SidebarChat
	Selected      *ui.Signal[string]
	Error         func() string
	OnSelected    func(string)
	OnSearch      func()
	OnNewChat     func()
	OnPreferences func()
	OnAppearance  func()
	OnSettings    func()
	OnCloseChat   func(uint64)
	OnRenameChat  func(uint64)
	OnForkChat    func(uint64)
	OnExportChat  func(uint64, string)
	OnDeleteChat  func(uint64)
}

// Sidebar draws the conversation list: search and a new chat above, the conversations, and settings below.
func Sidebar(props SidebarProps) {
	ui.Watch(props.Selected.Get, func(id, prev string) {
		if id != "" && id != prev && props.OnSelected != nil {
			props.OnSelected(id)
		}
	})
	ui.Column().
		Style(s.Width(sidebarWidth), s.Height(s.Fill), s.Background(s.Palette.Surface), s.Padding(8), s.Gap(2)).
		Children(func() {
			components.NavRow(components.NavRowProps{
				Label:   props.Text.ChatHistory(),
				Icon:    components.NavIconSearch,
				OnClick: props.OnSearch,
			})
			components.NavRow(components.NavRowProps{
				Label:   props.Text.NewChat(),
				Icon:    components.NavIconNewChat,
				Primary: true,
				OnClick: props.OnNewChat,
			})
			ui.Sidebar(props.Selected, func() {
				ui.For(props.Chats, func(chat SidebarChat) uint64 { return chat.ID }, func(chat SidebarChat) {
					conversationItem(props, chat)
				})
			}).Style(s.Background(s.Transparent), s.Padding(0), s.Margin(10, 0, 0, 0), s.Grow(1))
			ui.Show(
				func() bool { return props.Error() != "" },
				func() {
					ui.Text(func() string { return props.Error() }).
						Style(s.FontSize(11), s.TextColor(s.Palette.Danger), s.LineHeight(1.4))
				},
			)
			settings := components.NavRow(components.NavRowProps{
				Label: props.Text.Settings(),
				Icon:  components.NavIconSliders,
			})
			settings.PopoverMenuButton(func(m *ui.Menu) {
				m.Item(props.Text.Preferences()).OnClick(func() {
					if props.OnPreferences != nil {
						props.OnPreferences()
					}
				})
				m.Item(props.Text.Appearance()).OnClick(func() {
					if props.OnAppearance != nil {
						props.OnAppearance()
					}
				})
				m.Item(props.Text.Model()).OnClick(func() {
					if props.OnSettings != nil {
						props.OnSettings()
					}
				})
			}, ui.PopoverMenuButtonOptions{
				Placement: ui.Placement{Side: ui.SideTop, Align: s.Start},
				Panel:     components.MenuPanelStyle(),
				Item:      components.MenuItemStyle(),
			})
		})
}

// conversationItem draws one conversation as OpenCode's vertical tab: a flat 28px row, quiet until hovered.
func conversationItem(props SidebarProps, chat SidebarChat) {
	id := strconv.FormatUint(chat.ID, 10)
	hovered := ui.NewSignal(false)
	item := ui.SidebarItem(id, nil, chat.Title).
		Style(
			s.Height(28), s.Padding(0, 6), s.Gap(8), s.Radius(6),
			s.Hover(s.Background(s.Palette.Text.Alpha(0.04))),
		).
		OnHover(hovered.Set)
	item.Children(func() {
		if chat.Busy {
			ui.Box().Style(s.Width(6), s.Height(6), s.Background(s.Palette.Accent), s.Radius(3)).AccessHidden(true)
		}
		ui.Show(hovered, func() {
			remove := ui.ButtonBase().
				Style(
					s.Position(s.Absolute), s.InsetEnd(6), s.Top(6), s.Radius(4),
					s.Width(16), s.Height(16), s.Background(s.Palette.SurfaceHover),
					s.Hover(s.Background(s.Palette.SurfacePressed)),
				).
				Label(props.Text.CloseChat()).
				Tooltip(props.Text.CloseChat())
			remove.OnClick(func() {
				if props.OnCloseChat != nil {
					props.OnCloseChat(chat.ID)
				}
			})
			remove.Children(func() {
				ui.Text("×").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			})
		})
	})
	item.ContextMenu(func(m *ui.Menu) {
		m.Item(props.Text.RenameChat()).OnClick(func() {
			if props.OnRenameChat != nil {
				props.OnRenameChat(chat.ID)
			}
		})
		m.Item(props.Text.ForkChat()).OnClick(func() {
			if props.OnForkChat != nil {
				props.OnForkChat(chat.ID)
			}
		})
		m.Item(props.Text.ExportMarkdown()).OnClick(func() {
			if props.OnExportChat != nil {
				props.OnExportChat(chat.ID, "md")
			}
		})
		m.Item(props.Text.ExportJSON()).OnClick(func() {
			if props.OnExportChat != nil {
				props.OnExportChat(chat.ID, "json")
			}
		})
		m.Item(props.Text.CloseChat()).OnClick(func() {
			if props.OnCloseChat != nil {
				props.OnCloseChat(chat.ID)
			}
		})
		m.Item(props.Text.DeleteChatForever()).OnClick(func() {
			if props.OnDeleteChat != nil {
				props.OnDeleteChat(chat.ID)
			}
		})
	})
}
