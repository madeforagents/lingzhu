package components

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
	// ModeLabel names the conversation's mode, which ModeMenuButton-less chip toggles through OnMode; an empty label hides the chip. ModeActive marks plan mode with a dot.
	ModeLabel  func() string
	ModeActive func() bool
	OnMode     func()
	// MentionItems lists file suggestions for a trailing @token in the draft; MentionIndex picks one. OnMentionKey takes up, down, tab and enter while suggestions show, and OnMentionPick accepts one by mouse.
	MentionItems  func() []string
	MentionIndex  func() int
	OnMentionKey  func(key ui.Key) bool
	OnMentionPick func(index int)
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

// Composer draws the floating message card: a borderless field, and below it the model chip and the contrast send or stop button. It fills the column its caller gives it.
func Composer(p ComposerProps) {
	shadow := s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(0, 0, 0, 0.35))
	empty := func() bool {
		return p.Text == nil || strings.TrimSpace(p.Text.Get()) == ""
	}
	ui.Column().Style(s.Padding(8, 0, 16, 0)).Children(func() {
		card := ui.Column().
			Style(
				s.Width(s.Fill), s.Padding(8), s.Gap(6), s.Radius(10),
				s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 18, Color: shadow}),
			)
		if p.OnDropFiles != nil {
			card.OnFileDrop(func(files []string) { p.OnDropFiles(files) })
		}
		card.Children(func() {
			if p.Attachments != nil {
				attachmentRow(p)
			}
			in := ui.TextArea(p.Text).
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
			in.Style(s.Width(s.Fill), s.MinHeight(0), s.Padding(6, 6))
			if p.MentionItems != nil {
				mentionPopup(p)
			}
			ui.Dynamic(func() {
				ui.Row().Style(s.Height(28), s.Align(s.Center), s.Gap(8), s.Padding(0, 2)).Children(func() {
					if p.ModeLabel != nil {
						if label := p.ModeLabel(); label != "" {
							modeDot := s.Transparent
							if p.ModeActive != nil && p.ModeActive() {
								modeDot = s.Palette.Accent
							}
							Chip(ChipProps{
								Label:       label,
								Dot:         modeDot,
								AccessLabel: label,
								OnClick:     p.OnMode,
							})
						}
					}
					if p.OnAttach != nil {
						Chip(ChipProps{
							Label:       p.AttachLabel,
							AccessLabel: p.AttachLabel,
							OnClick:     p.OnAttach,
						})
					}
					dot := s.Transparent
					if p.ModelLive != nil && p.ModelLive() {
						dot = s.Palette.Success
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
							Chevron:     true,
							AccessLabel: p.ReasoningAccessLabel,
						})
						chip.PopoverMenuButton(p.ReasoningMenu)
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
	})
}

// busyButtons draws the pair that stops the streaming reply and queues the draft.
func busyButtons(p ComposerProps, empty func() bool) {
	ui.Row().Style(s.Gap(4)).Children(func() {
		queueButton(p, empty)
		stopButton(p)
	})
}

// sendButton draws the contrast button that sends the draft.
func sendButton(p ComposerProps, empty func() bool) {
	button := ui.ButtonBase().
		Style(
			s.Width(28), s.Height(28), s.Radius(6),
			s.Background(func() s.Color {
				if empty() {
					return s.Palette.Surface
				}
				return s.Palette.Text
			}),
			s.Hover(s.Opacity(0.9)), s.Pressed(s.Opacity(0.78)),
		).
		Label(p.SendLabel).
		Disabled(empty).
		DimDisabled(false)
	button.Draw(func(painter *ui.Painter, r ui.Rect) {
		ink := s.Palette.Background
		if p.Text == nil || strings.TrimSpace(p.Text.Peek()) == "" {
			ink = s.Palette.TextMuted
		}
		drawSendGlyph(painter, r, ink)
	})
	button.OnClick(func() {
		if p.OnSend != nil && p.Text != nil {
			if p.OnSend(p.Text.Peek()) {
				p.Text.Set("")
			}
		}
	})
}

// queueButton sends the draft once the streaming reply ends.
func queueButton(p ComposerProps, empty func() bool) {
	button := ui.ButtonBase().
		Style(
			s.Width(28), s.Height(28), s.Radius(6),
			s.Background(func() s.Color {
				if empty() {
					return s.Palette.Surface
				}
				return s.Palette.Text
			}),
			s.Hover(s.Opacity(0.9)), s.Pressed(s.Opacity(0.78)),
		).
		Label(p.QueueLabel).
		Disabled(empty).
		DimDisabled(false)
	button.Draw(func(painter *ui.Painter, r ui.Rect) {
		ink := s.Palette.Background
		if p.Text == nil || strings.TrimSpace(p.Text.Peek()) == "" {
			ink = s.Palette.TextMuted
		}
		drawSendGlyph(painter, r, ink)
	})
	button.OnClick(func() {
		if p.OnQueue != nil && p.Text != nil {
			if p.OnQueue(p.Text.Peek()) {
				p.Text.Set("")
			}
		}
	})
}

// stopButton ends the streaming reply; its queue stays for the user.
func stopButton(p ComposerProps) {
	button := ui.ButtonBase().
		Style(
			s.Width(28), s.Height(28), s.Radius(6),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
		).
		Label(p.StopLabel)
	button.Draw(func(painter *ui.Painter, r ui.Rect) {
		drawStopGlyph(painter, r, s.Palette.Text)
	})
	button.OnClick(func() {
		if p.OnStop != nil {
			p.OnStop()
		}
	})
}

// attachmentRow lists the pictures waiting to ride on the next send, each removable by click.
func attachmentRow(p ComposerProps) {
	ui.Show(
		func() bool { return len(p.Attachments()) > 0 },
		func() {
			ui.Dynamic(func() {
				names := p.Attachments()
				ui.Column().Style(s.Gap(4), s.Padding(6, 6, 0, 6)).Children(func() {
					for i, name := range names {
						at := i
						chip := ui.ButtonBase().
							Style(s.Height(24), s.Padding(0, 8), s.Radius(12), s.Background(s.Palette.Surface), s.Hover(s.Background(s.Palette.SurfaceHover))).
							Label(name)
						chip.OnClick(func() {
							if p.OnRemoveAttachment != nil {
								p.OnRemoveAttachment(at)
							}
						})
						chip.Children(func() {
							ui.Text(name+" ×").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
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
							Style(s.Width(s.Fill), s.Height(26), s.Padding(0, 8), s.Radius(6), s.Align(s.Center)).
							Label(path)
						if i == index {
							row.Style(s.Background(s.Palette.SurfacePressed))
						} else {
							row.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
						}
						at := i
						row.OnClick(func() {
							if p.OnMentionPick != nil {
								p.OnMentionPick(at)
							}
						})
						row.Children(func() {
							ui.Text(path).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.MaxLines(1))
						})
					}
				})
			})
		},
	)
}

// drawSendGlyph draws an arrow pointing up.
func drawSendGlyph(p *ui.Painter, r ui.Rect, ink s.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.StrokePolyline([][2]float32{{cx, cy + 4}, {cx, cy - 4}}, 1.5, ink)
	p.StrokePolyline([][2]float32{{cx - 4, cy - 1}, {cx, cy - 5}, {cx + 4, cy - 1}}, 1.5, ink)
}

// drawStopGlyph draws a small filled square.
func drawStopGlyph(p *ui.Painter, r ui.Rect, ink s.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.Fill(ui.Rect{X: cx - 3.5, Y: cy - 3.5, W: 7, H: 7}, ink, 1.5)
}
