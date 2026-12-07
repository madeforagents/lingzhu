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
}

// Composer draws the floating message card: a borderless field, and below it the model chip and the contrast send or stop button. It fills the column its caller gives it.
func Composer(p ComposerProps) {
	c := ui.Current()
	t := c.Theme()
	shadow := s.RGBA(0, 0, 0, 0.06)
	if t.Dark {
		shadow = s.RGBA(0, 0, 0, 0.35)
	}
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
		card.Children(func() {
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
			ui.Dynamic(func() {
				ui.Row().Style(s.Height(28), s.Align(s.Center), s.Gap(8), s.Padding(0, 2)).Children(func() {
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
