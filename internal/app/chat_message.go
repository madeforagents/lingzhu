package app

import (
	"fmt"
	"strings"

	"lingzhu/internal/agent"
	"lingzhu/internal/components"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// message builds one turn: the user's in a quiet bubble on the right, the assistant's as Markdown, streaming while it comes.
func (a *App) message(c *ui.Context, conv *agent.Conversation, m *agent.Message, copyable bool) {
	t := c.Theme()
	if m.Role == agent.RoleNotice {
		if part := m.NoticePart(); part != nil {
			a.noticeLine(c, conv, m, part)
			return
		}
		ui.Column(c).FillWidth().MaxWidth(chatColumnWidth).AlignSelf(ui.Center).Children(func() {
			ui.Text(c, m.Text).FontSize(12).TextColor(t.TextMuted).Selectable()
		})
		return
	}
	if m.Role == agent.RoleUser {
		ui.Column(c).FillWidth().MaxWidth(chatColumnWidth).AlignSelf(ui.Center).Children(func() {
			row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8)
			row.Children(func() {
				ui.Spacer(c)
				if row.Hovered() {
					components.CopyButton(c, a.copier(fmt.Sprintf("%d:%d:user", conv.ID, m.ID), m.Text))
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
	ui.Column(c).FillWidth().MaxWidth(chatColumnWidth).AlignSelf(ui.Center).Gap(chatGapInline).Children(func() {
		if m.Role == agent.RoleAssistant && messagePartsVisible(m) {
			a.messageParts(c, conv, m)
		} else {
			if m.Done {
				markdown.View(c, m.Text, &a.view.md)
			} else {
				markdown.Stream(c, m.Text, &a.view.md)
			}
			if copyable {
				a.copyFooter(c, fmt.Sprintf("%d:%d:text", conv.ID, m.ID), m.Text, !m.Done)
			}
		}
		if m.Err != "" {
			text := m.Err
			if text == agent.ErrToolLimit {
				text = a.text.ToolLimit()
			}
			ui.Text(c, text).
				FontSize(12).
				TextColor(t.Danger).
				Selectable()
		}
	})
}

// messagePart draws one text part as a row of its own, so text between calls breaks the run around it rather than joining it.
func (a *App) messagePart(c *ui.Context, conv *agent.Conversation, part partRef, copyable bool) {
	key := fmt.Sprintf("%d:%d:%d", conv.ID, part.message.ID, part.index)
	ui.Column(c).FillWidth().MaxWidth(chatColumnWidth).AlignSelf(ui.Center).Children(func() {
		if part.part.Status == agent.PartStreaming {
			markdown.Stream(c, part.part.Text, &a.view.md)
			if copyable {
				a.copyFooter(c, key, part.part.Text, true)
			}
			return
		}
		markdown.View(c, part.part.Text, &a.view.md)
		if copyable {
			a.copyFooter(c, key, part.part.Text, false)
		}
	})
}

// copyFooter is the quiet copy control under a block of text, which copies that block. It keeps its space while the text streams or the turn goes on, so the control coming in moves nothing.
func (a *App) copyFooter(c *ui.Context, key, text string, waiting bool) {
	ui.Row(c).FillWidth().Height(22).Margin(chatCopyGap, 0, 0, 0).Children(func() {
		if !waiting {
			components.CopyButton(c, a.copier(key, text))
		}
	})
}

// messageParts draws an assistant turn's parts in order, folding a run of calls into one activity line.
func (a *App) messageParts(c *ui.Context, conv *agent.Conversation, m *agent.Message) {
	for i := 0; i < len(m.Parts); {
		part := &m.Parts[i]
		switch part.Type {
		case agent.PartText:
			if part.Text == "" {
				i++
				continue
			}
			if part.Status == agent.PartStreaming {
				markdown.Stream(c, part.Text, &a.view.md)
			} else {
				markdown.View(c, part.Text, &a.view.md)
			}
			i++
		case agent.PartReasoning:
			if reasoningVisible(*part) {
				a.reasoningRow(c, conv, m, part, i, false)
			}
			i++
		case agent.PartTool:
			refs := make([]partRef, 0, 4)
			j := i
			for j < len(m.Parts) {
				next := &m.Parts[j]
				if next.Type == agent.PartTool {
					refs = append(refs, partRef{message: m, index: j, part: next})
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
				a.toolGroup(c, conv, refs)
			}
			i = j
		default:
			i++
		}
	}
}

// reasoningRow draws a step's thinking as a row, open to its text.
func (a *App) reasoningRow(c *ui.Context, conv *agent.Conversation, m *agent.Message, part *agent.Part, index int, nested bool) {
	if !reasoningVisible(*part) {
		return
	}
	t := c.Theme()
	key := fmt.Sprintf("%d:%d:r%d", conv.ID, m.ID, index)
	open := a.view.openPart(key)
	label := a.text.ReasoningDone()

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
		disclosure.Panel(func() { a.reasoningDetails(c, part) }).FillWidth()
	})
}

// reasoningDetails shows a step's thinking.
func (a *App) reasoningDetails(c *ui.Context, part *agent.Part) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(2, 0, 6, 0).Children(func() {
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

// reasoningGroup draws thoughts one after another as one row, opening to each of them, as opencode's timeline reads a run of thoughts as one.
func (a *App) reasoningGroup(c *ui.Context, conv *agent.Conversation, parts []partRef) {
	if len(parts) == 0 {
		return
	}
	t := c.Theme()
	first := parts[0]
	key := fmt.Sprintf("%d:t%d:%d", conv.ID, first.message.ID, first.index)
	open := a.view.openPart(key)
	label := a.text.ReasoningDone()

	ui.Column(c).Key(key).FillWidth().Shrink(0).Gap(0).Children(func() {
		disclosure := ui.CollapsibleBase(c, open)
		row := disclosure.Trigger.
			FillWidth().
			MinHeight(28).
			Padding(chatRowPad, 0).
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
		disclosure.Panel(func() { a.reasoningGroupDetails(c, parts) }).FillWidth()
	})
}

// reasoningGroupDetails shows each thought of a run, a paragraph apart.
func (a *App) reasoningGroupDetails(c *ui.Context, parts []partRef) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(2, 0, 6, 0).Children(func() {
		ui.Column(c).FillWidth().
			Margin(0, 0, 0, 6).
			Padding(0, 0, 0, 10).
			BorderWidth(0, 0, 0, 1).
			BorderColor(t.Border).
			Gap(6).
			Children(func() {
				for _, part := range parts {
					if strings.TrimSpace(part.part.Text) == "" {
						continue
					}
					ui.Column(c).FillWidth().Background(t.Surface).Radius(6).Padding(6, 8).Children(func() {
						ui.Scroll(c).MaxHeight(320).Children(func() {
							ui.Text(c, part.part.Text).FontSize(12).TextColor(t.TextMuted).Selectable()
						})
					})
				}
			})
	})
}
