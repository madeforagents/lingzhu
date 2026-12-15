package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MenuPanelStyle styles a drawn menu's panel as OpenCode's compact dropdown: a 6px card with a hairline ring and a soft floating shadow. A menu's style must be constant, so it takes the raised color as it is now.
func MenuPanelStyle() s.Attr {
	return s.Of(
		s.Background(raisedColor.Peek()),
		s.Radius(6), s.Padding(2),
		Floating(),
	)
}

// MenuPanel styles a drawn menu's panel as OpenCode's compact dropdown.
func MenuPanel(panel ui.Element) {
	panel.Style(MenuPanelStyle())
}

// MenuItemStyle styles a drawn menu's row as OpenCode's dropdown item: 28px high, 4px corners and a faint neutral overlay while highlighted, rather than the theme's accent.
func MenuItemStyle() s.Attr {
	return s.Of(
		s.MinHeight(28), s.Padding(4, 10), s.Radius(4), s.FontSize(13),
		s.Focused(s.Background(OverlayHover()), s.TextColor(s.Palette.Text)),
	)
}

// MenuItem styles a drawn menu's row as OpenCode's dropdown item.
func MenuItem(item ui.Element) {
	item.Style(MenuItemStyle())
}

// MenuRadioItem adds a single-choice menu item with a check icon at its end while selected.
func MenuRadioItem(m *ui.Menu, label, subtitle string, selected bool, onClick func()) *ui.MenuItem {
	item := m.Item(label)
	if subtitle != "" {
		item.Subtitle(subtitle)
	}
	item.Content(func(ui.MenuItemContent) {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(label).Style(s.SingleLine(true))
				if subtitle != "" {
					ui.Text(subtitle).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				}
			})
			if selected {
				Icon("check").Style(s.NoShrink(true), s.TextColor(s.Palette.Text))
			}
		})
	})
	if onClick != nil {
		item.OnClick(onClick)
	}
	return item
}
