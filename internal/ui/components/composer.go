package components

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// CommandSuggestion is one slash command the composer offers.
type CommandSuggestion struct {
	Name        string
	Description string
}

// ComposerProps is the message composer: the draft it edits, what it says about the model, and what sending, stopping and choosing a model do.
type ComposerProps struct {
	// Text is the draft the field edits.
	Text        *ui.Signal[string]
	Placeholder string
	// ModelLabel names what answers; ModelLive shows it as configured.
	ModelLabel func() string
	ModelLive  func() bool
	// ReasoningLabel names the chosen reasoning level, which ReasoningMenu lists; an empty label hides the chip.
	ReasoningLabel       func() string
	ReasoningAccessLabel string
	ReasoningMenu        func(*ui.Menu)
	// Busy shows the stop button and queues a typed prompt while a reply streams.
	Busy func() bool
	// OnSend sends the text and reports whether it went; the field clears only when it did.
	OnSend func(text string) bool
	// OnQueue holds the text until the streaming reply ends.
	OnQueue func(text string) bool
	OnStop  func()
	// OnChange reports the draft after the user edits it, so the app can keep it for the next launch.
	OnChange func(text string)
	// OnModel opens the model settings.
	OnModel func()
	// SendLabel, QueueLabel, StopLabel and ModelAccessLabel name the submit buttons and the model chip for assistive technology.
	SendLabel        string
	QueueLabel       string
	StopLabel        string
	ModelAccessLabel string
	// QueuePlaceholder replaces the field's placeholder while a reply streams, so queuing is discoverable.
	QueuePlaceholder string
	// ModeLabel names the conversation's mode, which ModeMenu lists; an empty label hides the chip.
	ModeLabel       func() string
	ModeAccessLabel string
	ModeMenu        func(*ui.Menu)
	// MentionItems lists file suggestions for a trailing @token in the draft; MentionIndex picks one. OnMentionKey takes up, down, tab and enter while suggestions show, and OnMentionPick accepts one by mouse.
	MentionItems  func() []string
	MentionIndex  func() int
	OnMentionKey  func(key ui.Key) bool
	OnMentionPick func(index int)
	// CommandItems lists slash commands for a draft that starts with /name; CommandIndex picks one. OnCommandKey takes up, down, tab and enter while suggestions show, and OnCommandPick accepts one by mouse.
	CommandItems  func() []CommandSuggestion
	CommandIndex  func() int
	OnCommandKey  func(key ui.Key) bool
	OnCommandPick func(index int)
	// OnHistory moves through sent prompts on up and down, returning the draft to show and whether the key was taken.
	OnHistory func(up bool) (string, bool)
	// Attachments names the pictures waiting to ride on the next send; OnAttach picks more, OnRemoveAttachment drops one by index.
	Attachments        func() []string
	AttachLabel        string
	OnAttach           func()
	OnRemoveAttachment func(int)
	// OnDropFiles takes files dropped on the composer; OnPaste takes a clipboard picture on Ctrl/Cmd+V.
	OnDropFiles func([]string)
	OnPaste     func() bool
}

// Composer draws the floating message card: a borderless field, and below it the quiet controls and the contrast send or stop button. It fills the column its caller gives it.
func Composer(p ComposerProps) {
	empty := func() bool {
		return p.Text == nil || strings.TrimSpace(p.Text.Get()) == ""
	}
	card := ui.Column().
		Style(
			s.Width(s.Fill), s.Padding(10, 10, 8, 10), s.Gap(4), s.Radius(12),
			s.Background(dockColor.Get),
			Raised(),
		)
	if p.OnDropFiles != nil {
		card.OnFileDrop(func(files []string) { p.OnDropFiles(files) })
	}
	card.Children(func() {
		if p.Attachments != nil {
			attachmentRow(p)
		}
		in := ui.TextAreaBase(p.Text).
			Lines(1, 8).
			Placeholder(func() string {
				if p.Busy != nil && p.Busy() && p.QueuePlaceholder != "" {
					return p.QueuePlaceholder
				}
				return p.Placeholder
			})
		in.AutoFocus()
		in.OnTextKey(func(k ui.TextKey) bool {
			if p.OnPaste != nil && k.Key == ui.KeyV && k.Mods&(ui.Ctrl|ui.Cmd) != 0 && p.OnPaste() {
				return true
			}
			if p.OnMentionKey != nil && (k.Key == ui.KeyUp || k.Key == ui.KeyDown || k.Key == ui.KeyTab || k.Key == ui.KeyEnter) && p.OnMentionKey(k.Key) {
				return true
			}
			if p.OnCommandKey != nil && (k.Key == ui.KeyUp || k.Key == ui.KeyDown || k.Key == ui.KeyTab || k.Key == ui.KeyEnter) && p.OnCommandKey(k.Key) {
				return true
			}
			if p.OnHistory != nil && (k.Key == ui.KeyUp || k.Key == ui.KeyDown) {
				if text, ok := p.OnHistory(k.Key == ui.KeyUp); ok {
					k.SetText(text)
					return true
				}
			}
			if k.Key != ui.KeyEnter || k.Mods != 0 {
				return false
			}
			if p.Busy != nil && p.Busy() {
				if p.OnQueue != nil && p.OnQueue(k.Text()) {
					k.SetText("")
				}
				return true
			}
			if p.OnSend != nil && p.OnSend(k.Text()) {
				k.SetText("")
			}
			return true
		})
		in.OnChange(func() {
			if p.OnChange != nil && p.Text != nil {
				p.OnChange(p.Text.Peek())
			}
		})
		in.FocusRing(false)
		in.Style(
			s.Width(s.Fill), s.MinHeight(0), s.Padding(6, 6), s.FontSize(13),
			s.PlaceholderColor(s.Palette.Text.Alpha(0.45)),
		)
		if p.MentionItems != nil {
			mentionPopup(p)
		}
		if p.CommandItems != nil {
			commandPopup(p)
		}
		ui.Dynamic(func() {
			ui.Row().Style(s.Height(32), s.Align(s.Center), s.Gap(2)).Children(func() {
				if p.ModeLabel != nil {
					if label := p.ModeLabel(); label != "" && p.ModeMenu != nil {
						chip := Chip(ChipProps{
							Label:       label,
							Chevron:     true,
							AccessLabel: p.ModeAccessLabel,
						})
						chip.PopoverMenuButton(p.ModeMenu, ui.PopoverMenuButtonOptions{
							Panel: MenuPanelStyle(),
							Item:  MenuItemStyle(),
						})
					}
				}
				if p.OnAttach != nil {
					Chip(ChipProps{
						Label:       p.AttachLabel,
						Icon:        "paperclip",
						AccessLabel: p.AttachLabel,
						OnClick:     p.OnAttach,
					})
				}
				dot := s.Transparent
				if p.ModelLive != nil && !p.ModelLive() {
					dot = s.Palette.Warning
				}
				label := ""
				if p.ModelLabel != nil {
					label = p.ModelLabel()
				}
				Chip(ChipProps{
					Label:       label,
					Dot:         dot,
					Chevron:     true,
					AccessLabel: p.ModelAccessLabel,
					OnClick:     p.OnModel,
				})
				reasoning := ""
				if p.ReasoningLabel != nil {
					reasoning = p.ReasoningLabel()
				}
				if reasoning != "" && p.ReasoningMenu != nil {
					chip := Chip(ChipProps{
						Label:       reasoning,
						Icon:        "brain",
						Chevron:     true,
						AccessLabel: p.ReasoningAccessLabel,
					})
					chip.PopoverMenuButton(p.ReasoningMenu, ui.PopoverMenuButtonOptions{
						Panel: MenuPanelStyle(),
						Item:  MenuItemStyle(),
					})
				}
				ui.Spacer()
				ui.Show(
					func() bool { return p.Busy != nil && p.Busy() },
					func() { busyButtons(p, empty) },
					func() { sendButton(p, empty) },
				)
			})
		})
	})
}

// busyButtons draws the pair that stops the streaming reply and queues the draft.
func busyButtons(p ComposerProps, empty func() bool) {
	ui.Row().Style(s.Gap(4)).Children(func() {
		submitButton(p.QueueLabel, empty, func() {
			if p.OnQueue != nil && p.Text != nil {
				if p.OnQueue(p.Text.Peek()) {
					p.Text.Set("")
				}
			}
		})
		stopButton(p)
	})
}

// sendButton draws the contrast button that sends the draft.
func sendButton(p ComposerProps, empty func() bool) {
	submitButton(p.SendLabel, empty, func() {
		if p.OnSend != nil && p.Text != nil {
			if p.OnSend(p.Text.Peek()) {
				p.Text.Set("")
			}
		}
	})
}

// submitButton draws the arrow that sends or queues the draft, filled while there is something to send.
func submitButton(label string, empty func() bool, onClick func()) {
	button := ui.ButtonBase().
		Style(
			s.Width(28), s.Height(28), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
			s.Background(func() s.Color {
				if empty() {
					return s.Palette.Text.Alpha(0.10)
				}
				return s.Palette.Text
			}),
			s.Hover(s.Opacity(0.9)), s.Pressed(s.Opacity(0.78)),
		).
		Label(label).
		Disabled(empty).
		DimDisabled(false)
	button.OnClick(onClick)
	button.Children(func() {
		Icon("arrow-up").Style(s.TextColor(func() s.Color {
			if empty() {
				return s.Palette.TextMuted
			}
			return s.Palette.Background
		}))
	})
}

// stopButton ends the streaming reply; its queue stays for the user.
func stopButton(p ComposerProps) {
	button := ui.ButtonBase().
		Style(
			s.Width(28), s.Height(28), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Palette.Text.Alpha(0.08)),
			s.Hover(s.Background(s.Palette.Text.Alpha(0.12))),
			s.Pressed(s.Background(s.Palette.Text.Alpha(0.16))),
		).
		Label(p.StopLabel)
	button.OnClick(func() {
		if p.OnStop != nil {
			p.OnStop()
		}
	})
	button.Children(func() {
		Icon("square").Style(s.TextColor(s.Palette.Text))
	})
}

// attachmentRow lists the pictures waiting to ride on the next send, each removable by click.
func attachmentRow(p ComposerProps) {
	ui.Show(
		func() bool { return len(p.Attachments()) > 0 },
		func() {
			ui.Dynamic(func() {
				names := p.Attachments()
				ui.Column().Style(s.Gap(4), s.Padding(4, 6, 6, 6)).Children(func() {
					for i, name := range names {
						at := i
						chip := ui.ButtonBase().
							Style(
								s.Height(26), s.Padding(0, 8), s.Gap(6), s.Radius(6), s.Align(s.Center),
								s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
								s.Hover(s.Background(s.Palette.SurfaceHover)),
							).
							Label(name).
							Tooltip(name)
						chip.OnClick(func() {
							if p.OnRemoveAttachment != nil {
								p.OnRemoveAttachment(at)
							}
						})
						chip.Children(func() {
							SmallIcon("image").Style(s.TextColor(s.Palette.TextMuted))
							ui.Text(name).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.MaxLines(1), s.MaxWidth(240))
							SmallIcon("x").Style(s.TextColor(s.Palette.TextMuted))
						})
					}
				})
			})
		},
	)
}

// commandPopup lists the slash commands matching a draft that starts with /name.
func commandPopup(p ComposerProps) {
	ui.Show(
		func() bool { return len(p.CommandItems()) > 0 },
		func() {
			ui.Dynamic(func() {
				items := p.CommandItems()
				index := 0
				if p.CommandIndex != nil {
					index = p.CommandIndex()
				}
				ui.Column().Style(s.Gap(2), s.Padding(6, 0, 2, 0)).Children(func() {
					for i, item := range items {
						row := ui.ButtonBase().
							Style(s.Width(s.Fill), s.Height(32), s.Padding(0, 8), s.Gap(8), s.Radius(6), s.Align(s.Center)).
							Label("/" + item.Name + " " + item.Description)
						if i == index {
							row.Style(s.Background(OverlayPressed()))
						} else {
							row.Style(s.Hover(s.Background(OverlayHover())))
						}
						at := i
						row.OnClick(func() {
							if p.OnCommandPick != nil {
								p.OnCommandPick(at)
							}
						})
						row.Children(func() {
							SmallIcon("terminal").Style(s.TextColor(s.Palette.TextMuted))
							ui.Text("/"+item.Name).
								Style(s.Font("monospace"), s.FontSize(13), s.TextColor(s.Palette.Text), s.NoShrink(true))
							if item.Description != "" {
								ui.Text(item.Description).
									Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.Grow(1))
							}
						})
					}
				})
			})
		},
	)
}

// mentionPopup lists the file suggestions for a trailing @token while the draft ends with one.
func mentionPopup(p ComposerProps) {
	ui.Show(
		func() bool { return len(p.MentionItems()) > 0 },
		func() {
			ui.Dynamic(func() {
				items := p.MentionItems()
				index := 0
				if p.MentionIndex != nil {
					index = p.MentionIndex()
				}
				ui.Column().Style(s.Gap(2), s.Padding(6, 0, 2, 0)).Children(func() {
					for i, path := range items {
						row := ui.ButtonBase().
							Style(s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Gap(8), s.Radius(6), s.Align(s.Center)).
							Label(path)
						if i == index {
							row.Style(s.Background(OverlayPressed()))
						} else {
							row.Style(s.Hover(s.Background(OverlayHover())))
						}
						at := i
						row.OnClick(func() {
							if p.OnMentionPick != nil {
								p.OnMentionPick(at)
							}
						})
						row.Children(func() {
							SmallIcon("file-text").Style(s.TextColor(s.Palette.TextMuted))
							ui.Text(path).Style(s.FontSize(13), s.TextColor(s.Palette.Text), s.MaxLines(1))
						})
					}
				})
			})
		},
	)
}
