package components

import "github.com/egoist/mygo/ui"

// OpenAppOption is one application the chat can open its workspace in.
type OpenAppOption struct {
	ID    string
	Label string
	Icon  *ui.SVG
}

// OpenAppProps is the header's open-in-app control: the chosen app, the alternatives, and the launch state.
type OpenAppProps struct {
	Current     OpenAppOption
	Options     []OpenAppOption
	MenuOpen    *bool
	ActionLabel string
	MenuLabel   string
	Error       string
	Busy        bool
	OnOpen      func(OpenAppOption)
}

// OpenAppButton draws the chosen app's icon beside a menu of the alternatives.
func OpenAppButton(c *ui.Context, p OpenAppProps) {
	if p.Current.Label == "" {
		return
	}
	parts := ui.SplitButton(c, "")
	parts.Group.Label(p.Current.Label).Height(28)
	parts.Group.Disabled(p.Busy)
	parts.Button.Label(p.ActionLabel).Tooltip(p.ActionLabel).PaddingX(7)
	parts.Arrow.Label(p.MenuLabel)
	parts.Button.Children(func() {
		if p.Current.Icon != nil {
			ui.Image(c, p.Current.Icon).Size(18, 18).AccessHidden(true)
		}
	})
	parts.Arrow.PopoverMenuButton(func(m *ui.Menu) {
		for _, option := range p.Options {
			item := m.Item(option.Label).ID(option.ID).Radio(option.ID == p.Current.ID)
			item.Content(func(content ui.MenuItemContent) {
				ui.Row(content.Context).Gap(8).AlignItems(ui.Center).Children(func() {
					if option.Icon != nil {
						ui.Image(content.Context, option.Icon).Size(16, 16).AccessHidden(true)
					}
					ui.Text(content.Context, option.Label).
						FontSize(13).
						TextColor(content.Text).
						MaxLines(1)
				})
			})
			if item.Chosen() && p.OnOpen != nil {
				p.OnOpen(option)
			}
		}
	}, ui.PopoverMenuButtonOptions{
		At:   ui.AnchorBottomEnd,
		Self: ui.AnchorTopEnd,
		Open: p.MenuOpen,
		Panel: func(panel ui.Element) {
			MenuPanel(c, panel)
		},
		Item: func(item ui.Element) {
			MenuItem(c, item)
		},
	})
	if parts.Button.Clicked() && p.OnOpen != nil {
		p.OnOpen(p.Current)
	}
}
