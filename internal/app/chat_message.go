package app

import (
	"fmt"
	"strings"
	"time"

	"lingzhu/internal/agent"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// message builds one turn: the user's in a quiet bubble on the right, the
// assistant's as Markdown, streaming while it comes.
func (a *App) message(c *ui.Context, conv *agent.Conversation, m *agent.Message) {
	t := c.Theme()
	if m.Role == agent.RoleNotice {
		ui.Column(c).FillWidth().MaxWidth(760).AlignSelf(ui.Center).Children(func() {
			ui.Text(c, m.Text).FontSize(12).TextColor(t.TextMuted).Selectable()
		})
		return
	}
	if m.Role == agent.RoleUser {
		ui.Column(c).FillWidth().MaxWidth(760).AlignSelf(ui.Center).Children(func() {
			ui.Row(c).FillWidth().Children(func() {
				ui.Spacer(c)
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
	ui.Column(c).FillWidth().MaxWidth(760).AlignSelf(ui.Center).Gap(chatRowGap).Children(func() {
		if m.Role == agent.RoleAssistant && messagePartsVisible(m) {
			a.messageParts(c, conv, m)
		} else {
			if m.Text == "" && !m.Done {
				a.waitingRow(c, conv, m)
			}
			if m.Done {
				markdown.View(c, m.Text, &a.view.md)
			} else {
				markdown.Stream(c, m.Text, &a.view.md)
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

// messagePart draws one text part as a row of its own, so text between calls
// breaks the run around it rather than joining it.
func (a *App) messagePart(c *ui.Context, part partRef) {
	ui.Column(c).FillWidth().MaxWidth(760).AlignSelf(ui.Center).Children(func() {
		if part.part.Status == agent.PartStreaming {
			markdown.Stream(c, part.part.Text, &a.view.md)
			return
		}
		markdown.View(c, part.part.Text, &a.view.md)
	})
}

// messageParts draws an assistant turn's text and tool calls in order.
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
				a.reasoningRow(c, conv, m, part, i)
			}
			i++
		case agent.PartTool:
			// A run of calls between text reads as one activity line, as
			// opencode's timeline does, a lone call included. Empty text parts
			// do not split it, since they draw nothing.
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

// waitingRow says the next model step has not produced anything yet, and
// how long it has waited.
func (a *App) waitingRow(c *ui.Context, conv *agent.Conversation, m *agent.Message) {
	t := c.Theme()
	seconds := a.waitedSeconds(c, conv, m)
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, a.text.WaitingModel()).FontSize(12).TextColor(t.TextMuted)
		if seconds > 0 {
			ui.Text(c, a.text.ElapsedSeconds(seconds)).FontSize(11).TextColor(t.TextMuted)
		}
	})
	c.After(time.Second)
}

// waitedSeconds returns how long a streaming message has waited, starting
// its clock the first time it shows.
func (a *App) waitedSeconds(c *ui.Context, conv *agent.Conversation, m *agent.Message) int {
	key := fmt.Sprintf("%d:%d", conv.ID, m.ID)
	start := a.view.waitStart(key, c.Now())
	seconds := int(c.Now().Sub(start).Seconds())
	if seconds < 0 {
		return 0
	}
	return seconds
}

// reasoningRow draws a step's thinking as a row, open to its text.
func (a *App) reasoningRow(c *ui.Context, conv *agent.Conversation, m *agent.Message, part *agent.Part, index int) {
	if !reasoningVisible(*part) {
		return
	}
	t := c.Theme()
	key := fmt.Sprintf("%d:%d:r%d", conv.ID, m.ID, index)
	open := a.view.openPart(key)
	thinking := part.Status == agent.PartRunning || part.Status == agent.PartStreaming
	label := a.text.ReasoningDone()
	if thinking {
		label = a.text.ReasoningThinking()
	}

	ui.Column(c).Key(key).FillWidth().Shrink(0).Gap(0).Children(func() {
		disclosure := ui.CollapsibleBase(c, open)
		row := disclosure.Trigger.
			FillWidth().
			MinHeight(28).
			Padding(0, 6).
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
			if thinking {
				if seconds := a.waitedSeconds(c, conv, m); seconds > 0 {
					ui.Text(c, a.text.ElapsedSeconds(seconds)).FontSize(11).TextColor(t.TextMuted).Shrink(0)
				}
				c.After(time.Second)
			}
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

// reasoningGroup draws thoughts one after another as one row, opening to each
// of them, as opencode's timeline reads a run of thoughts as one.
func (a *App) reasoningGroup(c *ui.Context, conv *agent.Conversation, parts []partRef) {
	if len(parts) == 0 {
		return
	}
	t := c.Theme()
	first := parts[0]
	key := fmt.Sprintf("%d:t%d:%d", conv.ID, first.message.ID, first.index)
	open := a.view.openPart(key)
	thinking := false
	var waiting *agent.Message
	for _, part := range parts {
		if part.part.Status == agent.PartRunning || part.part.Status == agent.PartStreaming {
			thinking = true
			if waiting == nil {
				waiting = part.message
			}
		}
	}
	label := a.text.ReasoningDone()
	if thinking {
		label = a.text.ReasoningThinking()
	}

	ui.Column(c).Key(key).FillWidth().Shrink(0).Gap(0).Children(func() {
		disclosure := ui.CollapsibleBase(c, open)
		row := disclosure.Trigger.
			FillWidth().
			MinHeight(28).
			Padding(0, 6).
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
			if thinking {
				if waiting != nil {
					if seconds := a.waitedSeconds(c, conv, waiting); seconds > 0 {
						ui.Text(c, a.text.ElapsedSeconds(seconds)).FontSize(11).TextColor(t.TextMuted).Shrink(0)
					}
				}
				c.After(time.Second)
			}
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
