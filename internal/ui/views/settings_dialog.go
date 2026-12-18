package views

import (
	"lingzhu/internal/ui/components"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsDialogFrame draws a settings dialog with a list on the left and details on the right.
func settingsDialogFrame(rev *ui.Signal[uint64], open *ui.Signal[bool], title, closeLabel string, list, detail func(), message func() string) {
	ui.Dialog(open, func(panel ui.Element) {
		components.Dialog(panel, 680, true)
		panel.Style(s.Height(520))
		ui.Dynamic(func() {
			rev.Get()
			components.DialogHeader(title, closeLabel, func() {
				open.Set(false)
			})
			ui.Row().Style(s.Grow(1), s.Gap(16), s.Align(s.Stretch)).Children(func() {
				list()
				ui.ScrollView().Style(s.Grow(1), s.PaddingEnd(18)).Children(detail)
			})
			if msg := message(); msg != "" {
				ui.Text(msg).Style(s.FontSize(13), s.TextColor(s.Palette.Danger), s.LineHeight(1.5))
			}
		})
	})
}

// settingsList draws a scrollable selection list with an add button and an optional trailing notice.
func settingsList[T any](entries func() []T, key func(T) string, row func(T), addLabel string, onAdd func(), extra func()) {
	ui.Column().Style(s.Width(190)).Children(func() {
		ui.ScrollView().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.For(entries, key, row)
			ui.Row().Style(s.Margin(6, 0, 0, 0)).Children(func() {
				components.NeutralButton(addLabel, func() {
					if onAdd != nil {
						onAdd()
					}
				})
			})
			if extra != nil {
				extra()
			}
		})
	})
}

// settingsListRow draws one selectable row with a connection dot and its name.
func settingsListRow(id, name string, connected bool, selected func() bool, onSelect func(string)) {
	row := ui.ButtonBase().
		Style(
			s.Width(s.Fill), s.Height(30), s.Padding(0, 8), s.Gap(8), s.Radius(6),
			s.Hover(s.Background(components.OverlayHover())),
			s.Dynamic(func() s.Attr {
				if selected() {
					return s.Background(components.OverlayPressed())
				}
				return s.Attr{}
			}),
		).
		Label(name)
	row.OnClick(func() {
		if onSelect != nil {
			onSelect(id)
		}
	})
	row.Children(func() {
		dot := s.Palette.Text.Alpha(0.25)
		if connected {
			dot = s.Palette.Success
		}
		ui.Box().Style(s.Width(6), s.Height(6), s.Background(dot), s.Radius(3)).AccessHidden(true)
		ui.Text(name).Style(s.FontSize(13), s.TextColor(s.Palette.Text), s.MaxLines(1), s.Grow(1))
	})
}
