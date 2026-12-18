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
	// ModelLabel names what answers, ModelProvider names where it comes from, and ModelLive shows it as configured.
	ModelLabel    func() string
	ModelProvider func() string
	ModelLive     func() bool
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
	// OnQueueFirst holds the text ahead of prompts already queued while a reply streams.
	OnQueueFirst func(text string) bool
	OnStop       func()
	// OnChange reports the draft after the user edits it, so the app can keep it for the next launch.
	OnChange func(text string)
	// OnModel opens the model settings.
	OnModel func()
	// SendLabel, QueueLabel, StopLabel and ModelAccessLabel name the submit buttons and the model control for assistive technology.
	SendLabel        string
	QueueLabel       string
	StopLabel        string
	ModelAccessLabel string
	// QueuePlaceholder replaces the field's placeholder while a reply streams, so queuing is discoverable.
	QueuePlaceholder string
	// ModeLabel names the conversation's mode, which ModeMenu lists; an empty label hides the control.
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
	ImageLabel         string
	AttachLabel        string
	OnAttach           func()
	OnRemoveAttachment func(int)
	// OnDropFiles takes files dropped on the composer; OnPaste takes a clipboard picture on Ctrl/Cmd+V.
	OnDropFiles func([]string)
	OnPaste     func() bool
	// SourceFlight tags the draft field as the source a sent message flies from.
	SourceFlight func() *ui.Transition
}

// Composer draws the floating message card: attachments, a borderless field, and below it the quiet controls and the contrast send or stop button. It fills the column its caller gives it.
func Composer(p ComposerProps) {
	empty := func() bool {
		return p.Text == nil || strings.TrimSpace(p.Text.Get()) == ""
	}
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		suggestionPopup(p)
		card := ui.Column().
			Style(
				s.Width(s.Fill), s.Gap(0), s.Radius(12),
				s.Background(dockColor.Get), s.Overflow(s.Clip), Raised(),
			)
		if p.OnDropFiles != nil {
			card.OnFileDrop(func(files []string) { p.OnDropFiles(files) })
		}
		card.Children(func() {
			if p.Attachments != nil {
				attachmentRow(p)
			}
			composerEditor(p)
			composerToolbar(p, empty)
		})
	})
}

// composerEditor draws the borderless field that grows with the draft.
func composerEditor(p ComposerProps) {
	editor := func() {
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
			if k.Key == ui.KeyEnter && k.Mods == ui.Alt {
				if p.Busy != nil && p.Busy() && p.OnQueueFirst != nil && p.OnQueueFirst(k.Text()) {
					k.SetText("")
				}
				return true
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
			s.Width(s.Fill), s.MinHeight(0), s.MaxHeight(180), s.Padding(16, 16, 8, 16),
			s.FontSize(13), s.FontWeight(440), s.LineHeight(1.55),
			s.PlaceholderColor(s.Palette.Text.Alpha(0.45)),
		)
	}
	if p.SourceFlight == nil {
		editor()
		return
	}
	ui.Column().
		Style(
			s.Width(s.Fill),
			s.Dynamic(func() s.Attr {
				if tr := p.SourceFlight(); tr != nil {
					return ui.Animate(tr)
				}
				return s.Attr{}
			}),
		).
		Children(editor)
}

// composerToolbar draws the add button, the model controls and the submit actions under the field.
func composerToolbar(p ComposerProps, empty func() bool) {
	ui.Dynamic(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(44), s.Padding(0, 8), s.Align(s.Center), s.Gap(2)).Children(func() {
			if p.OnAttach != nil {
				attachButton(p)
			}
			ui.Row().
				Style(
					s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Align(s.Center), s.Gap(2),
					s.Padding(0, 0, 0, 4), s.Overflow(s.ScrollX),
				).
				Scrollbars(false).
				Children(func() {
					modeSelect(p)
					modelSelect(p)
					reasoningSelect(p)
				})
			ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Show(
					func() bool { return p.Busy != nil && p.Busy() },
					func() { busyButtons(p, empty) },
					func() { sendButton(p, empty) },
				)
			})
		})
	})
}

// attachButton draws the quiet add button that picks pictures.
func attachButton(p ComposerProps) {
	button := ui.ButtonBase().
		Style(
			s.Width(28), s.Height(28), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Transparent),
			s.Hover(s.Background(OverlayHover())), s.Pressed(s.Background(OverlayPressed())),
		).
		Label(p.AttachLabel).
		FocusRingOffset(-2)
	if p.AttachLabel != "" {
		button.Tooltip(p.AttachLabel)
	}
	button.OnClick(func() {
		if p.OnAttach != nil {
			p.OnAttach()
		}
	})
	button.Children(func() {
		Icon("plus").Style(s.TextColor(s.Palette.TextMuted))
	})
}

// ghostSelect draws a quiet text control with a disclosure chevron.
func ghostSelect(accessLabel string, children func()) ui.Element {
	button := ui.ButtonBase().
		Style(
			s.Height(28), s.Padding(0, 10), s.Gap(6), s.Radius(6),
			s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.TextMuted),
			s.Background(s.Transparent),
			s.Hover(s.Background(OverlayHover())), s.Pressed(s.Background(OverlayPressed())),
		).
		Label(accessLabel).
		FocusRingOffset(-2)
	button.Children(children)
	return button
}

// selectLabel draws a control's label and chevron, cutting it at maxWidth.
func selectLabel(label string, maxWidth float32) {
	text := ui.Text(label).Style(s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
	if maxWidth > 0 {
		text.Style(s.MaxWidth(maxWidth))
	}
	SmallIcon("chevron-down").Style(s.TextColor(s.Palette.TextMuted))
}

// modeSelect draws the mode control when a mode is shown.
func modeSelect(p ComposerProps) {
	if p.ModeLabel == nil || p.ModeMenu == nil {
		return
	}
	label := p.ModeLabel()
	if label == "" {
		return
	}
	access := p.ModeAccessLabel
	if access == "" {
		access = label
	}
	button := ghostSelect(access, func() { selectLabel(label, 0) })
	button.PopoverMenuButton(p.ModeMenu, ui.PopoverMenuButtonOptions{
		Panel: MenuPanelStyle(),
		Item:  MenuItemStyle(),
	})
}

// modelSelect draws the quiet provider and model control.
func modelSelect(p ComposerProps) {
	if p.ModelLabel == nil {
		return
	}
	label := p.ModelLabel()
	provider := ""
	if p.ModelProvider != nil {
		provider = p.ModelProvider()
	}
	if label == "" && provider == "" {
		return
	}
	access := p.ModelAccessLabel
	if access == "" {
		access = label
	}
	button := ghostSelect(access, func() {
		if p.ModelLive != nil && !p.ModelLive() {
			ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Warning)).AccessHidden(true)
		}
		if provider != "" {
			ui.Text(provider).Style(s.TextColor(s.Palette.TextMuted.Alpha(0.62)), s.MaxLines(1), s.MaxWidth(120))
			ui.Text("/").Style(s.TextColor(s.Palette.TextMuted.Alpha(0.40)))
		}
		if label != "" {
			ui.Text(label).Style(s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.MaxWidth(220))
		}
		SmallIcon("chevron-down").Style(s.TextColor(s.Palette.TextMuted))
	})
	button.OnClick(func() {
		if p.OnModel != nil {
			p.OnModel()
		}
	})
}

// reasoningSelect draws the quiet reasoning-level control when the model offers levels.
func reasoningSelect(p ComposerProps) {
	if p.ReasoningLabel == nil || p.ReasoningMenu == nil {
		return
	}
	label := p.ReasoningLabel()
	if label == "" {
		return
	}
	access := p.ReasoningAccessLabel
	if access == "" {
		access = label
	}
	button := ghostSelect(access, func() { selectLabel(label, 220) })
	button.PopoverMenuButton(p.ReasoningMenu, ui.PopoverMenuButtonOptions{
		Panel: MenuPanelStyle(),
		Item:  MenuItemStyle(),
	})
}

// busyButtons draws the queue action beside the contrast stop button.
func busyButtons(p ComposerProps, empty func() bool) {
	ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
		if p.OnQueue != nil && p.QueueLabel != "" {
			ui.Show(func() bool { return !empty() }, func() { queueButton(p) })
		}
		submitButton(p.StopLabel, nil, "square", func() {
			if p.OnStop != nil {
				p.OnStop()
			}
		})
	})
}

// queueButton holds the draft until the streaming reply ends.
func queueButton(p ComposerProps) {
	button := ui.ButtonBase().
		Style(
			s.Height(28), s.Padding(0, 8), s.Radius(6), s.Align(s.Center),
			s.Background(s.Transparent),
			s.Hover(s.Background(OverlayHover())), s.Pressed(s.Background(OverlayPressed())),
		).
		Label(p.QueueLabel).
		FocusRingOffset(-2)
	button.OnClick(func() {
		if p.OnQueue != nil && p.Text != nil && p.OnQueue(p.Text.Peek()) {
			p.Text.Set("")
		}
	})
	button.Children(func() {
		ui.Text(p.QueueLabel).Style(s.FontSize(13), s.FontWeight(530), s.TextColor(s.Palette.TextMuted.Alpha(0.78)), s.MaxLines(1))
	})
}

// sendButton draws the contrast button that sends the draft.
func sendButton(p ComposerProps, empty func() bool) {
	submitButton(p.SendLabel, empty, "arrow-up", func() {
		if p.OnSend != nil && p.Text != nil && p.OnSend(p.Text.Peek()) {
			p.Text.Set("")
		}
	})
}

// submitButton draws the contrast action that sends, queues or stops.
func submitButton(label string, disabled func() bool, icon string, onClick func()) {
	button := ui.ButtonBase().
		Style(
			s.Width(28), s.Height(28), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Palette.Text),
			s.Hover(s.Opacity(0.90)), s.Pressed(s.Opacity(0.78)), s.Disabled(s.Opacity(0.40)),
		).
		Label(label)
	if disabled != nil {
		button.Disabled(disabled)
	}
	if label != "" {
		button.Tooltip(label)
	}
	button.OnClick(onClick)
	button.Children(func() {
		Icon(icon).Style(s.TextColor(s.Palette.Background))
	})
}

// attachmentRow lists the pictures waiting to ride on the next send in a horizontal strip.
func attachmentRow(p ComposerProps) {
	ui.Show(
		func() bool { return len(p.Attachments()) > 0 },
		func() {
			ui.Dynamic(func() {
				names := p.Attachments()
				ui.Row().
					Style(
						s.Width(s.Fill), s.Padding(8, 8, 4, 8), s.Gap(8), s.Align(s.Start),
						s.Overflow(s.ScrollX),
					).
					Scrollbars(false).
					Children(func() {
						for i, name := range names {
							attachmentCard(p, name, i)
						}
					})
			})
		},
	)
}

// attachmentCard draws one picture card, removed by a click.
func attachmentCard(p ComposerProps, name string, index int) {
	card := ui.ButtonBase().
		Style(
			s.Width(160), s.Padding(8), s.Gap(6), s.Radius(6),
			s.Direction(s.Vertical), s.Align(s.Start), s.Justify(s.Start),
			s.Background(OverlayHover()),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Hover(s.Background(OverlayPressed())),
		).
		Label(name).
		Group()
	if name != "" {
		card.Tooltip(name)
	}
	card.OnClick(func() {
		if p.OnRemoveAttachment != nil {
			p.OnRemoveAttachment(index)
		}
	})
	card.Children(func() {
		ui.Text(name).Style(s.FontSize(11), s.FontWeight(530), s.TextColor(s.Palette.Text), s.MaxLines(1), s.MaxWidth(144))
		ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			iconOf("image", 12).Style(s.TextColor(s.Palette.TextMuted))
			if p.ImageLabel != "" {
				ui.Text(p.ImageLabel).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
			}
		})
		ui.Box().
			Style(
				s.Position(s.Absolute), s.Top(-4), s.Right(-4),
				s.Width(16), s.Height(16), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Palette.TextMuted), s.BorderWidth(1), s.BorderColor(dockColor.Get),
				s.Opacity(0), s.GroupHover(s.Opacity(1)),
			).
			Children(func() {
				iconOf("x", 10).Style(s.TextColor(panelColor.Get))
			})
	})
}

// suggestionPopup floats the slash and mention lists above the composer card.
func suggestionPopup(p ComposerProps) {
	ui.Show(
		func() bool { return suggestionCount(p) > 0 },
		func() {
			ui.Column().
				Style(
					s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(s.Percent(100)),
					s.ZIndex(20), s.Padding(0, 0, 8, 0),
				).
				Children(func() {
					ui.Column().
						Style(
							s.Width(s.Fill), s.Padding(6), s.Radius(12),
							s.Background(raisedColor.Get), Floating(),
						).
						Children(func() {
							ui.Dynamic(func() {
								if p.CommandItems != nil {
									if items := p.CommandItems(); len(items) > 0 {
										commandList(p, items)
										return
									}
								}
								if p.MentionItems != nil {
									if items := p.MentionItems(); len(items) > 0 {
										mentionList(p, items)
									}
								}
							})
						})
				})
		},
	)
}

// suggestionCount reports whether any suggestion list has items.
func suggestionCount(p ComposerProps) int {
	count := 0
	if p.CommandItems != nil {
		count += len(p.CommandItems())
	}
	if p.MentionItems != nil {
		count += len(p.MentionItems())
	}
	return count
}

// suggestionList frames the suggestion rows in a compact scrolling panel.
func suggestionList(children func()) {
	ui.Column().
		Style(s.Width(s.Fill), s.MaxHeight(220), s.Overflow(s.Scroll), s.Gap(2)).
		Scrollbars(false).
		Children(children)
}

// suggestionRow draws one quiet suggestion row, highlighted while chosen.
func suggestionRow(label string, active bool, onClick func()) ui.Element {
	row := ui.ButtonBase().
		Style(
			s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Gap(8), s.Radius(6),
			s.Justify(s.Start), s.FontSize(13), s.TextColor(s.Palette.Text),
		).
		Label(label)
	if active {
		row.Style(s.Background(OverlayHover()))
	} else {
		row.Style(s.Hover(s.Background(OverlayHover())))
	}
	row.OnClick(func() {
		if onClick != nil {
			onClick()
		}
	})
	return row
}

// commandList lists the slash commands matching a draft that starts with /name.
func commandList(p ComposerProps, items []CommandSuggestion) {
	index := 0
	if p.CommandIndex != nil {
		index = p.CommandIndex()
	}
	suggestionList(func() {
		for i, item := range items {
			label := "/" + item.Name
			access := label
			if item.Description != "" {
				access += " " + item.Description
			}
			row := suggestionRow(access, i == index, func() {
				if p.OnCommandPick != nil {
					p.OnCommandPick(i)
				}
			})
			row.Children(func() {
				SmallIcon("terminal").Style(s.TextColor(s.Palette.TextMuted))
				ui.Text(label).Style(s.Font("monospace"), s.FontSize(13), s.TextColor(s.Palette.Text), s.NoShrink(true))
				if item.Description != "" {
					ui.Text(item.Description).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.Grow(1))
				}
			})
		}
	})
}

// mentionList lists the file suggestions for a trailing @token while the draft ends with one.
func mentionList(p ComposerProps, items []string) {
	index := 0
	if p.MentionIndex != nil {
		index = p.MentionIndex()
	}
	suggestionList(func() {
		for i, path := range items {
			row := suggestionRow(path, i == index, func() {
				if p.OnMentionPick != nil {
					p.OnMentionPick(i)
				}
			})
			row.Children(func() {
				SmallIcon("file-text").Style(s.TextColor(s.Palette.TextMuted))
				ui.Text(path).Style(s.FontSize(13), s.TextColor(s.Palette.Text), s.MaxLines(1), s.Grow(1))
			})
		}
	})
}
