package views

import (
	"fmt"
	"strings"
	"time"

	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// message builds one turn: the user's in a quiet bubble on the right, the assistant's as Markdown, streaming while it comes.
func message(host ChatHost, convID uint64, m *viewmodel.Message, list *ui.ListElement[*ChatRow, any]) {
	if m == nil {
		return
	}
	if m.Role == viewmodel.RoleNotice {
		if m.Notice != nil {
			noticeLine(host, convID, m, m.Notice, list)
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center)).Children(func() {
			ui.Text(m.Text).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Selectable()
		})
		return
	}
	if m.Role == viewmodel.RoleUser {
		fresh := host.FreshArrival(convID, m.ID)
		flight, flying := uint64(0), false
		if host.TurnView(convID).Live {
			flight, flying = host.TakeFlight(convID, m.ID)
		}
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center)).Children(func() {
			hovered := ui.NewSignal(false)
			bubble := ui.Column().
				Style(s.Width(s.Fill), s.Margin(0, 0, -viewmodel.GapTurn, 0)).
				OnHover(hovered.Set)
			bubble.Children(func() {
				row := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center))
				row.Children(func() {
					ui.Spacer()
					ui.Column().
						Style(s.Position(s.Relative), s.MaxWidth(s.Percent(82)), s.NoShrink(true), s.Align(s.End)).
						Children(func() {
							if fresh {
								arrivalGlow(host, convID, m.ID)
							}
							style := s.Of(
								s.Padding(8, 12), s.Radius(10), s.Background(s.Palette.Surface),
								s.MaxWidth(userBubbleMax), s.FontSize(14), s.FontWeight(440), s.LineHeight(1.5),
							)
							if flying {
								style = s.Of(style, ui.Animate(&ui.Transition{
									Animation: flightAnimation,
									Match:     flightKey{convID: convID, epoch: flight},
									Fly:       true,
								}))
							}
							ui.Text(m.Text).Selectable().Style(style)
							for _, part := range m.Parts {
								if part.Type == viewmodel.PartImage {
									ui.Text("["+host.Text().ImageLabel()+"] "+part.Input).
										Style(
											s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1),
											s.Margin(4, 0, 0, 0), s.MaxWidth(userBubbleMax), s.AlignSelf(s.End),
										)
								}
							}
						})
				})
				ui.Row().
					Style(
						s.Width(s.Fill), s.Height(viewmodel.GapTurn),
						s.Align(s.Center), s.Justify(s.End), s.Gap(4),
						ui.Animate(&ui.Transition{
							Animation:    fadeAnimation,
							Opacity:      true,
							ExitDuration: 90 * time.Millisecond,
							ExitEase:     ui.EaseIn,
						}),
						s.Opacity(func() float32 {
							if hovered.Get() {
								return 1
							}
							return 0
						}),
					).
					IgnoreInput(func() bool { return !hovered.Get() }).
					AccessHidden(func() bool { return !hovered.Get() }).
					Children(func() {
						components.CopyButton(host.Copier(fmt.Sprintf("%d:%d:user", convID, m.ID), m.Text))
						components.IconButton(components.IconButtonProps{
							Icon:    "git-fork",
							Label:   host.Text().ForkFromHere(),
							Size:    20,
							Radius:  4,
							OnClick: func() { host.ForkMessage(convID, m.ID) },
						})
					})
			})
		})
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center), s.Gap(chatGapInline)).Children(func() {
		rev := host.MessageRevision(convID, m.ID)
		if m.Done {
			markdown.View(func() string { rev.Get(); return m.Text }, host.Markdown())
		} else {
			markdown.Stream(
				func() string { rev.Get(); return m.Text },
				func() bool { rev.Get(); return m.Done },
				host.Markdown(),
			)
		}
	})
}

// arrivalGlow washes a user message that just arrived in a fading ring of accent light.
func arrivalGlow(host ChatHost, convID, messageID uint64) {
	pulse := ui.Keyframes(arrivalFrames, ui.KeyframeOptions{NonMotion: true})
	ui.Watch(pulse.Settled, func(rest, _ bool) {
		if rest {
			host.ArrivalDone(convID, messageID)
		}
	})
	ui.OnCleanup(func() { host.ArrivalDone(convID, messageID) })
	ui.Show(func() bool { return !pulse.Settled() }, func() {
		ui.Box().
			Style(
				s.Position(s.Absolute), s.Left(-4), s.Right(-4), s.Top(-4), s.Bottom(-4),
				s.Radius(14), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.65)),
				s.Shadow(s.BoxShadow{Blur: 12, Spread: 1, Color: s.Palette.Accent.Alpha(0.45)}),
				ui.LiveOpacity(pulse),
			).
			IgnoreInput(true).
			AccessHidden(true)
	})
}

// messageError draws the stable error row that follows a failed reply's content.
func messageError(host ChatHost, m *viewmodel.Message) {
	if m == nil || m.Err == "" {
		return
	}
	text := m.Err
	if text == viewmodel.ErrToolLimit {
		text = host.Text().ToolLimit()
	}
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center)).Children(func() {
		ui.Text(text).Style(s.FontSize(13), s.TextColor(s.Palette.Danger)).Selectable()
	})
}

// messagePart draws one text part as a row of its own, so text between calls breaks the run around it rather than joining it.
func messagePart(host ChatHost, convID uint64, part viewmodel.PartRef) {
	rev := host.MessageRevision(convID, part.Message.ID)
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center)).Children(func() {
		if part.Part.Status == viewmodel.PartStreaming {
			markdown.Stream(
				func() string { rev.Get(); return part.Part.Text },
				func() bool { rev.Get(); return part.Part.Status != viewmodel.PartStreaming },
				host.Markdown(),
			)
		} else {
			markdown.View(func() string { rev.Get(); return part.Part.Text }, host.Markdown())
		}
	})
}

// reasoningRow draws a step's thinking as a row, open to its text.
func reasoningRow(host ChatHost, convID uint64, m *viewmodel.Message, part *viewmodel.Part, index int, nested bool) {
	if !viewmodel.ReasoningVisible(*part) {
		return
	}

	key := fmt.Sprintf("%d:%d:r%d", convID, m.ID, index)
	open := host.OpenPart(key)
	holdOnToggle(host, convID, open)
	hovered := ui.NewSignal(false)
	label := host.Text().ReasoningDone()

	ui.Column().Key(key).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(0)).Children(func() {
		disclosure := ui.CollapsibleBase(open)
		row := activityRow(disclosure.Trigger, nested).
			Style(s.Radius(6), s.Align(s.Center), s.Gap(8)).
			OnHover(hovered.Set)
		row.Label(label)
		row.Children(func() {
			ui.Show(
				func() bool {
					return part.Status == viewmodel.PartStreaming || part.Status == viewmodel.PartRunning
				},
				func() {
					components.Shimmer(components.ShimmerProps{
						Text:       label,
						Base:       s.Palette.TextMuted,
						Peak:       s.Palette.Text,
						FontSize:   13,
						FontWeight: 440,
					}).Style(s.Grow(1))
				},
				func() {
					ui.Text(label).Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.Grow(1))
				},
			)
			toolArrow(open, hovered)
		})
		disclosure.Panel(func(panel ui.Element) {
			panel.Style(s.Width(s.Fill))
			reasoningDetails(host, convID, m.ID, part, nested)
		})
	})
}

// reasoningStreaming reports whether a run of reasoning parts still streams.
func reasoningStreaming(parts []viewmodel.PartRef) bool {
	for _, part := range parts {
		if part.Part.Status == viewmodel.PartStreaming || part.Part.Status == viewmodel.PartRunning {
			return true
		}
	}
	return false
}

// reasoningText shows one thought body, revealing streamed words as they come.
func reasoningText(host ChatHost, rev *ui.Signal[uint64], text func() string, done func() bool) *markdown.ViewElement {
	if done() {
		return markdown.View(func() string { rev.Get(); return text() }, host.ReasoningMarkdown())
	}
	return markdown.Stream(
		func() string { rev.Get(); return text() },
		func() bool { rev.Get(); return done() },
		host.ReasoningMarkdown(),
	)
}

// reasoningDetails shows a step's thinking along the rail.
func reasoningDetails(host ChatHost, convID, messageID uint64, part *viewmodel.Part, nested bool) {
	rev := host.MessageRevision(convID, messageID)
	ui.Column().Style(s.Width(s.Fill), s.Padding(detailsTopPadding(nested), 0, 6, 0)).Children(func() {
		railColumn(func() {
			ui.ScrollView().Style(s.MaxHeight(320)).Children(func() {
				reasoningText(host, rev, func() string { return part.Text }, func() bool {
					return part.Status != viewmodel.PartStreaming && part.Status != viewmodel.PartRunning
				})
			})
		})
	})
}

// reasoningGroup draws thoughts one after another as one row, opening to each of them.
func reasoningGroup(host ChatHost, convID uint64, parts []viewmodel.PartRef) {
	if len(parts) == 0 {
		return
	}

	first := parts[0]
	key := fmt.Sprintf("%d:t%d:%d", convID, first.Message.ID, first.Index)
	open := host.OpenPart(key)
	holdOnToggle(host, convID, open)
	hovered := ui.NewSignal(false)
	label := host.Text().ReasoningDone()

	ui.Column().Key(key).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(0)).Children(func() {
		disclosure := ui.CollapsibleBase(open)
		row := activityRow(disclosure.Trigger, false).
			Style(s.Radius(6), s.Align(s.Center), s.Gap(8)).
			OnHover(hovered.Set)
		row.Label(label)
		row.Children(func() {
			ui.Show(
				func() bool { return reasoningStreaming(parts) },
				func() {
					components.Shimmer(components.ShimmerProps{
						Text:       label,
						Base:       s.Palette.TextMuted,
						Peak:       s.Palette.Text,
						FontSize:   13,
						FontWeight: 440,
					}).Style(s.Grow(1))
				},
				func() {
					ui.Text(label).Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.Grow(1))
				},
			)
			toolArrow(open, hovered)
		})
		disclosure.Panel(func(panel ui.Element) {
			panel.Style(s.Width(s.Fill))
			reasoningGroupDetails(host, convID, parts)
		})
	})
}

// reasoningGroupDetails shows each thought of a run along the rail, a paragraph apart.
func reasoningGroupDetails(host ChatHost, convID uint64, parts []viewmodel.PartRef) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(detailsTopPadding(false), 0, 6, 0)).Children(func() {
		railColumn(func() {
			for _, part := range parts {
				if strings.TrimSpace(part.Part.Text) == "" {
					continue
				}
				rev := host.MessageRevision(convID, part.Message.ID)
				ui.ScrollView().Style(s.MaxHeight(320)).Children(func() {
					reasoningText(host, rev, func() string { return part.Part.Text }, func() bool {
						return part.Part.Status != viewmodel.PartStreaming && part.Part.Status != viewmodel.PartRunning
					})
				})
			}
		})
	})
}
