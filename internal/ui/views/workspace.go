package views

import (
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	"github.com/egoist/mygo/ui"
)

// WorkspaceProps is the draft workspace chip's text and menu.
type WorkspaceProps struct {
	Text        locales.Messages
	Label       string
	AccessLabel string
	Menu        func(*ui.Menu)
}

// DraftWorkspace lets a draft choose its folder between the welcome and the composer.
func DraftWorkspace(c *ui.Context, props WorkspaceProps) {
	t := c.Theme()
	ui.Row(c).Justify(ui.Center).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, props.Text.WorkspaceFrom()).FontSize(12).TextColor(t.TextMuted)
		chip := components.Chip(c, components.ChipProps{
			Label:         props.Label,
			LabelMaxWidth: 320,
			Chevron:       true,
			AccessLabel:   props.AccessLabel,
		})
		chip.PopoverMenuButton(props.Menu)
		if start := props.Text.WorkspaceStart(); start != "" {
			ui.Text(c, start).FontSize(12).TextColor(t.TextMuted)
		}
	})
}
