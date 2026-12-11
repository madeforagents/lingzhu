package views

import (
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RenameProps is the rename dialog's draft and actions.
type RenameProps struct {
	Open    *ui.Signal[bool]
	Text    locales.Messages
	Draft   *ui.Signal[string]
	OnSave  func(string)
	OnClose func()
}

// RenameDialog asks for a conversation's new title over the window.
func RenameDialog(props RenameProps) {
	save := func() {
		if props.OnSave != nil {
			props.OnSave(props.Draft.Peek())
		}
		props.Open.Set(false)
	}
	ui.Dialog(props.Open, func(panel ui.Element) {
		panel.Style(s.Width(360), s.Gap(12))
		ui.Text(props.Text.RenameChat()).Style(s.FontSize(18), s.FontWeight(s.Bold))
		in := components.QuietTextInput(props.Draft).Placeholder("")
		in.Style(s.Width(s.Fill))
		in.OnSubmit(save)
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(props.Text.Close()).OnClick(func() {
				props.Open.Set(false)
				if props.OnClose != nil {
					props.OnClose()
				}
			})
			components.ContrastButton(props.Text.Save(), save)
		})
	})
}
