package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
	MenuOpen    *ui.Signal[bool]
	ActionLabel string
	MenuLabel   string
	Error       string
	Busy        bool
	OnOpen      func(OpenAppOption)
}

// OpenAppButton draws the chosen app's icon beside a menu of the alternatives.
func OpenAppButton(p OpenAppProps) {
	if p.Current.Label == "" {
		return
	}
	t := ui.Current().Theme()
	parts := ui.SplitButton("")
	parts.Group.Label(p.Current.Label).Style(s.Height(28))
	parts.Group.Disabled(p.Busy)
	parts.Button.Label(p.ActionLabel).Tooltip(p.ActionLabel).Style(s.PaddingX(7))
	parts.Arrow.Label(p.MenuLabel)
	parts.Button.OnClick(func() {
		if p.OnOpen != nil {
			p.OnOpen(p.Current)
		}
	})
	parts.Button.Children(func() {
		if p.Current.Icon != nil {
			ui.Image(p.Current.Icon).Style(s.Width(18), s.Height(18)).AccessHidden(true)
		}
	})
	parts.Arrow.PopoverMenuButton(func(m *ui.Menu) {
		for _, option := range p.Options {
			m.Item(option.Label).
				ID(option.ID).
				Radio(option.ID == p.Current.ID).
				OnClick(func() {
					if p.OnOpen != nil {
						p.OnOpen(option)
					}
				})
		}
	}, ui.PopoverMenuButtonOptions{
		Placement: ui.Placement{Side: ui.SideBottom, Align: s.End},
		Open:      p.MenuOpen,
		Panel:     MenuPanelStyle(t),
		Item:      MenuItemStyle(t),
	})
}
