package views

import (
	"fmt"
	"strings"

	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// message builds one turn: the user's in a quiet bubble on the right, the assistant's as Markdown, streaming while it comes.
func message(host ChatHost, convID uint64, m *viewmodel.Message, copyable, footer bool, list *ui.ListElement[viewmodel.Row, any]) {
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
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center)).Children(func() {
			hovered := ui.NewSignal(false)
			row := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).OnHover(hovered.Set)
			row.Children(func() {
				ui.Spacer()
				ui.Show(hovered, func() {
					components.CopyButton(host.Copier(fmt.Sprintf("%d:%d:user", convID, m.ID), m.Text))
					components.IconButton(components.IconButtonProps{
						Icon:    "git-fork",
						Label:   host.Text().ForkFromHere(),
						Size:    22,
						OnClick: func() { host.ForkMessage(convID, m.ID) },
					})
				})
				ui.Text(m.Text).
					Selectable().
					Style(s.Padding(8, 12), s.Radius(10), s.Background(s.Palette.Surface), s.MaxWidth(s.Percent(82)))
				for _, part := range m.Parts {
					if part.Type == viewmodel.PartImage {
						ui.Text("["+host.Text().ImageLabel()+"] "+part.Input).
							Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
					}
				}
			})
		})
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center), s.Gap(chatGapInline)).Children(func() {
		rev := host.MessageRevision(convID, m.ID)
		var body *markdown.ViewElement
		if m.Done {
			body = markdown.View(func() string { rev.Get(); return m.Text }, host.Markdown())
		} else {
			body = markdown.Stream(
				func() string { rev.Get(); return m.Text },
				func() bool { rev.Get(); return m.Done },
				host.Markdown(),
			)
		}
		if footer {
			copyFooter(host, fmt.Sprintf("%d:%d:text", convID, m.ID), func() string { return m.Text }, func() bool {
				return copyable && m.Done && body.Revealed().Get()
			}, m.CostLabel)
		}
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
func messagePart(host ChatHost, convID uint64, part viewmodel.PartRef, copyable, footer bool) {
	key := fmt.Sprintf("%d:%d:%d", convID, part.Message.ID, part.Index)
	rev := host.MessageRevision(convID, part.Message.ID)
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center)).Children(func() {
		var body *markdown.ViewElement
		if part.Part.Status == viewmodel.PartStreaming {
			body = markdown.Stream(
				func() string { rev.Get(); return part.Part.Text },
				func() bool { rev.Get(); return part.Part.Status != viewmodel.PartStreaming },
				host.Markdown(),
			)
		} else {
			body = markdown.View(func() string { rev.Get(); return part.Part.Text }, host.Markdown())
		}
		if footer {
			copyFooter(host, key, func() string { return part.Part.Text }, func() bool {
				return copyable && part.Part.Status != viewmodel.PartStreaming && body.Revealed().Get()
			}, part.Message.CostLabel)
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
			Style(
				s.Radius(6), s.Align(s.Center), s.Gap(8),
				s.Hover(s.Background(components.OverlayHover())),
			).
			OnHover(hovered.Set)
		row.Label(label)
		row.Children(func() {
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.Grow(1))
			toolArrow(open, hovered)
		})
		disclosure.Panel(func(panel ui.Element) {
			panel.Style(s.Width(s.Fill))
			reasoningDetails(host, convID, m.ID, part, nested)
		})
	})
}

// reasoningDetails shows a step's thinking along the rail.
func reasoningDetails(host ChatHost, convID, messageID uint64, part *viewmodel.Part, nested bool) {
	rev := host.MessageRevision(convID, messageID)
	ui.Column().Style(s.Width(s.Fill), s.Padding(detailsTopPadding(nested), 0, 6, 0)).Children(func() {
		railColumn(func() {
			ui.ScrollView().Style(s.MaxHeight(320)).Children(func() {
				ui.Text(func() string { rev.Get(); return part.Text }).Style(s.FontSize(13), s.LineHeight(1.55), s.TextColor(s.Palette.TextMuted)).Selectable()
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
			Style(
				s.Radius(6), s.Align(s.Center), s.Gap(8),
				s.Hover(s.Background(components.OverlayHover())),
			).
			OnHover(hovered.Set)
		row.Label(label)
		row.Children(func() {
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.Grow(1))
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
					ui.Text(func() string { rev.Get(); return part.Part.Text }).Style(s.FontSize(13), s.LineHeight(1.55), s.TextColor(s.Palette.TextMuted)).Selectable()
				})
			}
		})
	})
}
