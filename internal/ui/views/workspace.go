package views

import (
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// WorkspaceProps is the draft workspace chip's text and menu.
type WorkspaceProps struct {
	Text        locales.Messages
	Label       func() string
	AccessLabel string
	Menu        func(*ui.Menu)
}

// DraftWorkspace lets a draft choose its folder between the welcome and the composer.
func DraftWorkspace(props WorkspaceProps) {
	ui.Row().Style(s.Justify(s.Center), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Text(props.Text.WorkspaceFrom()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Dynamic(func() {
			chip := components.Chip(components.ChipProps{
				Label:         props.Label(),
				LabelMaxWidth: 320,
				Chevron:       true,
				AccessLabel:   props.AccessLabel,
			})
			chip.PopoverMenuButton(props.Menu, ui.PopoverMenuButtonOptions{
				Panel: components.MenuPanelStyle(),
				Item:  components.MenuItemStyle(),
			})
		})
		if start := props.Text.WorkspaceStart(); start != "" {
			ui.Text(start).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}
	})
}
