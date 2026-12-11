package views

import (
	"fmt"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// message builds one turn: the user's in a quiet bubble on the right, the assistant's as Markdown, streaming while it comes.
func message(host ChatHost, conv *agent.Conversation, m *agent.Message, copyable, footer bool, list *ui.ListElement[viewmodel.Row, any]) {
	if m.Role == agent.RoleNotice {
		if part := m.NoticePart(); part != nil {
			noticeLine(host, conv, m, part, list)
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center)).Children(func() {
			ui.Text(m.Text).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Selectable()
		})
		return
	}
	if m.Role == agent.RoleUser {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center)).Children(func() {
			hovered := ui.NewSignal(false)
			row := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).OnHover(hovered.Set)
			row.Children(func() {
				ui.Spacer()
				ui.Show(hovered, func() {
					components.CopyButton(host.Copier(fmt.Sprintf("%d:%d:user", conv.ID, m.ID), m.Text))
					fork := ui.ButtonBase().
						Style(s.Height(24), s.Padding(0, 7), s.Radius(6), s.Hover(s.Background(s.Palette.SurfaceHover))).
						Label(host.Text().ForkFromHere()).
						Tooltip(host.Text().ForkFromHere())
					fork.OnClick(func() { host.ForkMessage(conv, m.ID) })
					fork.Children(func() {
						ui.Text(host.Text().ForkFromHere()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					})
				})
				ui.Text(m.Text).
					Selectable().
					Style(s.Padding(8, 12), s.Radius(10), s.Background(s.Palette.Surface), s.MaxWidth(s.Percent(82)))
				for _, part := range m.Parts {
					if part.Type == agent.PartImage {
						ui.Text("["+host.Text().ImageLabel()+"] "+part.Input).
							Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
					}
				}
			})
		})
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center), s.Gap(chatGapInline)).Children(func() {
		var body *markdown.ViewElement
		if m.Done {
			body = markdown.View(func() string { host.Revision().Get(); return m.Text }, host.Markdown())
		} else {
			body = markdown.Stream(
				func() string { host.Revision().Get(); return m.Text },
				func() bool { host.Revision().Get(); return m.Done },
				host.Markdown(),
			)
		}
		if footer {
			copyFooter(host, fmt.Sprintf("%d:%d:text", conv.ID, m.ID), func() string { return m.Text }, func() bool {
				return copyable && m.Done && body.Revealed().Get()
			}, viewmodel.MessageCostLabel(m))
		}
	})
}

// messageError draws the stable error row that follows a failed reply's content.
func messageError(host ChatHost, m *agent.Message) {
	if m == nil || m.Err == "" {
		return
	}
	text := m.Err
	if text == agent.ErrToolLimit {
		text = host.Text().ToolLimit()
	}
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center)).Children(func() {
		ui.Text(text).Style(s.FontSize(12), s.TextColor(s.Palette.Danger)).Selectable()
	})
}

// messagePart draws one text part as a row of its own, so text between calls breaks the run around it rather than joining it.
func messagePart(host ChatHost, conv *agent.Conversation, part viewmodel.PartRef, copyable, footer bool) {
	key := fmt.Sprintf("%d:%d:%d", conv.ID, part.Message.ID, part.Index)
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center)).Children(func() {
		var body *markdown.ViewElement
		if part.Part.Status == agent.PartStreaming {
			body = markdown.Stream(
				func() string { host.Revision().Get(); return part.Part.Text },
				func() bool { host.Revision().Get(); return part.Part.Status != agent.PartStreaming },
				host.Markdown(),
			)
		} else {
			body = markdown.View(func() string { host.Revision().Get(); return part.Part.Text }, host.Markdown())
		}
		if footer {
			copyFooter(host, key, func() string { return part.Part.Text }, func() bool {
				return copyable && part.Part.Status != agent.PartStreaming && body.Revealed().Get()
			}, viewmodel.MessageCostLabel(part.Message))
		}
	})
}

// copyFooter is the quiet copy control under a block of text, which keeps its space while the text streams or the turn goes on. It also names what the block's model calls cost, when that is known.
func copyFooter(host ChatHost, key string, text func() string, ready func() bool, cost string) {
	ui.Row().Style(s.Width(s.Fill), s.Height(22), s.Margin(chatCopyGap, 0, 0, 0), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Show(ready, func() {
			components.CopyButton(host.CopierFunc(key, text))
		})
		if cost != "" {
			ui.Text(cost).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		}
	})
}

// reasoningRow draws a step's thinking as a row, open to its text.
func reasoningRow(host ChatHost, conv *agent.Conversation, m *agent.Message, part *agent.Part, index int, nested bool) {
	if !viewmodel.ReasoningVisible(*part) {
		return
	}

	key := fmt.Sprintf("%d:%d:r%d", conv.ID, m.ID, index)
	open := host.OpenPart(key)
	label := host.Text().ReasoningDone()

	ui.Column().Key(key).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(0)).Children(func() {
		disclosure := ui.CollapsibleBase(open)
		row := activityRow(disclosure.Trigger, nested).
			Style(
				s.Radius(6), s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
			)
		row.Label(label)
		row.Children(func() {
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(440), s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.Grow(1))
			toolArrow(open)
		})
		disclosure.Panel(func(panel ui.Element) {
			panel.Style(s.Width(s.Fill))
			reasoningDetails(part, nested)
		})
	})
}

// reasoningDetails shows a step's thinking.
func reasoningDetails(part *agent.Part, nested bool) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(detailsTopPadding(nested), 0, 6, 0)).Children(func() {
		ui.Column().
			Style(
				s.Width(s.Fill), s.Margin(0, 0, 0, 6), s.Padding(0, 0, 0, 10),
				s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 0, 1),
			).
			Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Background(s.Palette.Surface), s.Radius(6), s.Padding(6, 8)).Children(func() {
					ui.ScrollView().Style(s.MaxHeight(320)).Children(func() {
						ui.Text(part.Text).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Selectable()
					})
				})
			})
	})
}

// reasoningGroup draws thoughts one after another as one row, opening to each of them.
func reasoningGroup(host ChatHost, conv *agent.Conversation, parts []viewmodel.PartRef) {
	if len(parts) == 0 {
		return
	}

	first := parts[0]
	key := fmt.Sprintf("%d:t%d:%d", conv.ID, first.Message.ID, first.Index)
	open := host.OpenPart(key)
	label := host.Text().ReasoningDone()

	ui.Column().Key(key).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(0)).Children(func() {
		disclosure := ui.CollapsibleBase(open)
		row := activityRow(disclosure.Trigger, false).
			Style(
				s.Radius(6), s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
			)
		row.Label(label)
		row.Children(func() {
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(440), s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.Grow(1))
			toolArrow(open)
		})
		disclosure.Panel(func(panel ui.Element) {
			panel.Style(s.Width(s.Fill))
			reasoningGroupDetails(parts)
		})
	})
}

// reasoningGroupDetails shows each thought of a run, a paragraph apart.
func reasoningGroupDetails(parts []viewmodel.PartRef) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(detailsTopPadding(false), 0, 6, 0)).Children(func() {
		ui.Column().
			Style(
				s.Width(s.Fill), s.Margin(0, 0, 0, 6), s.Padding(0, 0, 0, 10),
				s.BorderColor(s.Palette.Border), s.Gap(6), s.BorderWidth(0, 0, 0, 1),
			).
			Children(func() {
				for _, part := range parts {
					if strings.TrimSpace(part.Part.Text) == "" {
						continue
					}
					ui.Column().Style(s.Width(s.Fill), s.Background(s.Palette.Surface), s.Radius(6), s.Padding(6, 8)).Children(func() {
						ui.ScrollView().Style(s.MaxHeight(320)).Children(func() {
							ui.Text(part.Part.Text).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Selectable()
						})
					})
				}
			})
	})
}
