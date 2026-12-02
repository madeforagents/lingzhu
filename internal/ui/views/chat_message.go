package views

import (
	"fmt"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// message builds one turn: the user's in a quiet bubble on the right, the assistant's as Markdown, streaming while it comes.
func message(c *ui.Context, host ChatHost, conv *agent.Conversation, m *agent.Message, copyable, footer bool) {
	t := c.Theme()
	if m.Role == agent.RoleNotice {
		if part := m.NoticePart(); part != nil {
			noticeLine(c, host, conv, m, part)
			return
		}
		ui.Column(c).FillWidth().MaxWidth(ChatColumnWidth).AlignSelf(ui.Center).Children(func() {
			ui.Text(c, m.Text).FontSize(12).TextColor(t.TextMuted).Selectable()
		})
		return
	}
	if m.Role == agent.RoleUser {
		ui.Column(c).FillWidth().MaxWidth(ChatColumnWidth).AlignSelf(ui.Center).Children(func() {
			row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8)
			row.Children(func() {
				ui.Spacer(c)
				if row.Hovered() {
					components.CopyButton(c, host.Copier(fmt.Sprintf("%d:%d:user", conv.ID, m.ID), m.Text))
				}
				ui.Text(c, m.Text).
					Selectable().
					Padding(8, 12).
					Radius(10).
					Background(t.Surface).
					MaxWidth(560).
					MaxWidthPercent(82)
			})
		})
		return
	}
	ui.Column(c).FillWidth().MaxWidth(ChatColumnWidth).AlignSelf(ui.Center).Gap(chatGapInline).Children(func() {
		if m.Role == agent.RoleAssistant && viewmodel.MessagePartsVisible(m) {
			messageParts(c, host, conv, m)
		} else {
			if m.Done {
				markdown.View(c, m.Text, host.Markdown())
			} else {
				markdown.Stream(c, m.Text, host.Markdown())
			}
			if footer {
				copyFooter(c, host, fmt.Sprintf("%d:%d:text", conv.ID, m.ID), m.Text, !copyable || !m.Done)
			}
		}
		if m.Err != "" {
			text := m.Err
			if text == agent.ErrToolLimit {
				text = host.Text().ToolLimit()
			}
			ui.Text(c, text).
				FontSize(12).
				TextColor(t.Danger).
				Selectable()
		}
	})
}

// messagePart draws one text part as a row of its own, so text between calls breaks the run around it rather than joining it.
func messagePart(c *ui.Context, host ChatHost, conv *agent.Conversation, part viewmodel.PartRef, copyable, footer bool) {
	key := fmt.Sprintf("%d:%d:%d", conv.ID, part.Message.ID, part.Index)
	ui.Column(c).FillWidth().MaxWidth(ChatColumnWidth).AlignSelf(ui.Center).Children(func() {
		if part.Part.Status == agent.PartStreaming {
			markdown.Stream(c, part.Part.Text, host.Markdown())
			if footer {
				copyFooter(c, host, key, part.Part.Text, true)
			}
			return
		}
		markdown.View(c, part.Part.Text, host.Markdown())
		if footer {
			copyFooter(c, host, key, part.Part.Text, !copyable)
		}
	})
}

// copyFooter is the quiet copy control under a block of text, which keeps its space while the text streams or the turn goes on.
func copyFooter(c *ui.Context, host ChatHost, key, text string, waiting bool) {
	ui.Row(c).FillWidth().Height(22).Margin(chatCopyGap, 0, 0, 0).Children(func() {
		if !waiting {
			components.CopyButton(c, host.Copier(key, text))
		}
	})
}

// messageParts draws an assistant turn's parts in order, folding a run of calls into one activity line.
func messageParts(c *ui.Context, host ChatHost, conv *agent.Conversation, m *agent.Message) {
	for i := 0; i < len(m.Parts); {
		part := &m.Parts[i]
		switch part.Type {
		case agent.PartText:
			if part.Text == "" {
				i++
				continue
			}
			if part.Status == agent.PartStreaming {
				markdown.Stream(c, part.Text, host.Markdown())
			} else {
				markdown.View(c, part.Text, host.Markdown())
			}
			i++
		case agent.PartReasoning:
			if viewmodel.ReasoningVisible(*part) {
				reasoningRow(c, host, conv, m, part, i, false)
			}
			i++
		case agent.PartTool:
			refs := make([]viewmodel.PartRef, 0, 4)
			j := i
			for j < len(m.Parts) {
				next := &m.Parts[j]
				if next.Type == agent.PartTool {
					refs = append(refs, viewmodel.PartRef{Message: m, Index: j, Part: next})
					j++
					continue
				}
				if next.Type == agent.PartText && next.Text == "" {
					j++
					continue
				}
				break
			}
			if len(refs) > 0 {
				toolGroup(c, host, conv, refs)
			}
			i = j
		default:
			i++
		}
	}
}

// reasoningRow draws a step's thinking as a row, open to its text.
func reasoningRow(c *ui.Context, host ChatHost, conv *agent.Conversation, m *agent.Message, part *agent.Part, index int, nested bool) {
	if !viewmodel.ReasoningVisible(*part) {
		return
	}
	t := c.Theme()
	key := fmt.Sprintf("%d:%d:r%d", conv.ID, m.ID, index)
	open := host.OpenPart(key)
	label := host.Text().ReasoningDone()

	ui.Column(c).Key(key).FillWidth().Shrink(0).Gap(0).Children(func() {
		disclosure := ui.CollapsibleBase(c, open)
		row := activityRow(disclosure.Trigger.FillWidth(), nested).
			Radius(6).
			AlignItems(ui.Center).
			Gap(8).
			Cursor(ui.CursorPointer)
		if row.Hovered() {
			row.Background(t.SurfaceHover)
		}
		row.Label(label)
		row.Children(func() {
			ui.Text(c, label).FontSize(12).FontWeight(440).TextColor(t.TextMuted).MaxLines(1).Grow(1)
			toolArrow(c, *open)
		})
		disclosure.Panel(func() { reasoningDetails(c, part, nested) }).FillWidth()
	})
}

// reasoningDetails shows a step's thinking.
func reasoningDetails(c *ui.Context, part *agent.Part, nested bool) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(detailsTopPadding(nested), 0, 6, 0).Children(func() {
		ui.Column(c).FillWidth().
			Margin(0, 0, 0, 6).
			Padding(0, 0, 0, 10).
			BorderWidth(0, 0, 0, 1).
			BorderColor(t.Border).
			Children(func() {
				ui.Column(c).FillWidth().Background(t.Surface).Radius(6).Padding(6, 8).Children(func() {
					ui.Scroll(c).MaxHeight(320).Children(func() {
						ui.Text(c, part.Text).FontSize(12).TextColor(t.TextMuted).Selectable()
					})
				})
			})
	})
}

// reasoningGroup draws thoughts one after another as one row, opening to each of them.
func reasoningGroup(c *ui.Context, host ChatHost, conv *agent.Conversation, parts []viewmodel.PartRef) {
	if len(parts) == 0 {
		return
	}
	t := c.Theme()
	first := parts[0]
	key := fmt.Sprintf("%d:t%d:%d", conv.ID, first.Message.ID, first.Index)
	open := host.OpenPart(key)
	label := host.Text().ReasoningDone()

	ui.Column(c).Key(key).FillWidth().Shrink(0).Gap(0).Children(func() {
		disclosure := ui.CollapsibleBase(c, open)
		row := disclosure.Trigger.
			FillWidth().
			MinHeight(28).
			Padding(ChatRowPad, 0).
			Margin(chatRowInset, 0).
			Radius(6).
			AlignItems(ui.Center).
			Gap(8).
			Cursor(ui.CursorPointer)
		if row.Hovered() {
			row.Background(t.SurfaceHover)
		}
		row.Label(label)
		row.Children(func() {
			ui.Text(c, label).FontSize(12).FontWeight(440).TextColor(t.TextMuted).MaxLines(1).Grow(1)
			toolArrow(c, *open)
		})
		disclosure.Panel(func() { reasoningGroupDetails(c, parts) }).FillWidth()
	})
}

// reasoningGroupDetails shows each thought of a run, a paragraph apart.
func reasoningGroupDetails(c *ui.Context, parts []viewmodel.PartRef) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(detailsTopPadding(false), 0, 6, 0).Children(func() {
		ui.Column(c).FillWidth().
			Margin(0, 0, 0, 6).
			Padding(0, 0, 0, 10).
			BorderWidth(0, 0, 0, 1).
			BorderColor(t.Border).
			Gap(6).
			Children(func() {
				for _, part := range parts {
					if strings.TrimSpace(part.Part.Text) == "" {
						continue
					}
					ui.Column(c).FillWidth().Background(t.Surface).Radius(6).Padding(6, 8).Children(func() {
						ui.Scroll(c).MaxHeight(320).Children(func() {
							ui.Text(c, part.Part.Text).FontSize(12).TextColor(t.TextMuted).Selectable()
						})
					})
				}
			})
	})
}
