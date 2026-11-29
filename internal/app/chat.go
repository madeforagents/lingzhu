package app

import (
	"context"
	"encoding/json"
	"strings"

	"lingzhu/internal/agent"
	"lingzhu/internal/components"
	"lingzhu/internal/permission"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// chat draws the chosen conversation: its title, its messages, and the
// composer that sends the next one. With no conversation open, as after
// deleting the last draft, it offers a new one.
func (a *App) chat(c *ui.Context) {
	conv := a.current()
	if conv == nil {
		a.emptyChat(c)
		return
	}
	t := c.Theme()
	draft := conv.Temporary && len(conv.Messages) == 0
	ui.Column(c.Key(conv.ID)).Grow(1).FillHeight().Children(func() {
		ui.Row(c).
			Height(48).
			PaddingX(20).
			AlignItems(ui.Center).
			Gap(10).
			Children(func() {
				ui.Text(c, a.chatTitle(conv)).
					FontSize(13).
					FontWeight(530).
					MaxLines(1).
					Grow(1)
				if !draft {
					a.workspaceButton(c, conv)
					ui.Text(c, a.modelLabel(conv)).
						FontSize(11).
						TextColor(t.TextMuted)
				}
			})
		// A draft is not a session yet: the welcome, the workspace choice
		// and the composer wait together in the middle of the window, as
		// opencode's new session does, until the first message sends them
		// to the usual places.
		if draft {
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Column(c).MaxWidth(840).FillWidth().Gap(16).Children(func() {
					a.welcome(c, conv)
					a.draftWorkspace(c, conv)
					a.composer(c, conv)
				})
			})
			return
		}
		list := a.view.listFor(conv.ID)
		list.Key = func(i int) any { return conv.Messages[i].ID }
		list.FollowEnd = true
		list.FollowAnimation = &ui.Smooth
		if len(conv.Messages) == 0 {
			ui.Column(c).Grow(1).Center().Children(func() {
				a.welcome(c, conv)
			})
		} else {
			ui.List(c, list, len(conv.Messages), func(i int) {
				a.message(c, conv.Messages[i])
			}).
				Grow(1).
				Padding(18, 24).
				Gap(26).
				Justify(ui.End)
		}
		a.composer(c, conv)
	})
}

// emptyChat fills the window when no conversation is open.
func (a *App) emptyChat(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Grow(1).FillHeight().Center().Children(func() {
		ui.Column(c).MaxWidth(420).Gap(10).Children(func() {
			ui.Text(c, a.text.WelcomeTitle()).
				FontSize(22).
				FontWeight(600).
				TextAlign(ui.Center)
			ui.Text(c, a.text.NoChats()).
				TextColor(t.TextMuted).
				TextAlign(ui.Center)
			ui.Row(c).Justify(ui.Center).Children(func() {
				components.ContrastButton(c, a.text.NewChat(), func() {
					a.newChat()
				})
			})
		})
	})
}

// welcome fills an empty conversation.
func (a *App) welcome(c *ui.Context, conv *agent.Conversation) {
	t := c.Theme()
	subtitle := a.text.WelcomeDemo()
	if a.hasModel(conv) {
		subtitle = a.text.WelcomeModel(a.modelLabel(conv))
	}
	ui.Column(c).MaxWidth(400).AlignSelf(ui.Center).Gap(8).Children(func() {
		ui.Text(c, a.text.WelcomeTitle()).
			FontSize(22).
			FontWeight(600).
			TextAlign(ui.Center)
		ui.Text(c, subtitle).
			TextColor(t.TextMuted).
			LineHeight(1.5).
			TextAlign(ui.Center)
	})
}

// message builds one turn: the user's in a quiet bubble on the right, the
// assistant's as Markdown, streaming while it comes.
func (a *App) message(c *ui.Context, m *agent.Message) {
	t := c.Theme()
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
	ui.Column(c).FillWidth().MaxWidth(760).AlignSelf(ui.Center).Gap(6).Children(func() {
		if m.Role == agent.RoleAssistant && len(m.Parts) > 0 {
			a.messageParts(c, m)
		} else {
			if m.Text == "" && !m.Done {
				ui.Text(c, a.text.Typing()).FontSize(12).TextColor(t.TextMuted)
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

// messageParts draws an assistant turn's text and tool calls in order.
func (a *App) messageParts(c *ui.Context, m *agent.Message) {
	t := c.Theme()
	shownText := false
	for i := range m.Parts {
		part := &m.Parts[i]
		switch part.Type {
		case "text":
			if part.Text == "" {
				continue
			}
			shownText = true
			if part.Status == agent.PartStreaming {
				markdown.Stream(c, part.Text, &a.view.md)
			} else {
				markdown.View(c, part.Text, &a.view.md)
			}
		case "tool":
			a.toolCard(c, part)
		}
	}
	if !shownText && !m.Done && len(m.Parts) == 0 {
		ui.Text(c, a.text.Typing()).FontSize(12).TextColor(t.TextMuted)
	}
}

// toolCard draws one tool call and what it returned.
func (a *App) toolCard(c *ui.Context, part *agent.Part) {
	t := c.Theme()
	ui.Column(c).
		FillWidth().
		Border(1, t.Border).
		Radius(8).
		Padding(8, 10).
		Gap(5).
		Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, part.Tool).
					Font("monospace").
					FontSize(11).
					FontWeight(600)
				if summary := toolSummary(part.Input); summary != "" {
					ui.Text(c, summary).
						Font("monospace").
						FontSize(11).
						TextColor(t.TextMuted).
						MaxLines(1).
						Grow(1)
				} else {
					ui.Spacer(c)
				}
				switch part.Status {
				case agent.PartRunning, agent.PartStreaming:
					ui.Text(c, a.text.ToolRunning()).FontSize(11).TextColor(t.TextMuted)
				case agent.PartError:
					label := a.text.ToolFailed()
					color := t.Danger
					switch part.Error {
					case context.Canceled.Error():
						label, color = a.text.ToolCanceled(), t.TextMuted
					case permission.ErrDenied.Error():
						label, color = a.text.ToolDenied(), t.TextMuted
					}
					ui.Text(c, label).FontSize(11).TextColor(color)
				}
			})
			if part.Diff != "" {
				a.diffView(c, part.Diff)
			} else if part.Error != "" && part.Error != context.Canceled.Error() && part.Error != permission.ErrDenied.Error() {
				ui.Text(c, part.Error).
					Font("monospace").
					FontSize(11).
					TextColor(t.Danger).
					MaxLines(6)
			} else if part.Output != "" {
				output := part.Output
				if len(output) > 4000 {
					output = output[:4000] + "\n…"
				}
				ui.Text(c, output).
					Font("monospace").
					FontSize(11).
					TextColor(t.TextMuted).
					MaxLines(8).
					Selectable()
			}
		})
}

// diffView draws a unified diff with quiet colors.
func (a *App) diffView(c *ui.Context, diff string) {
	t := c.Theme()
	lines := strings.Split(strings.TrimRight(diff, "\n"), "\n")
	if len(lines) > 80 {
		lines = append(lines[:80], "…")
	}
	ui.Column(c).Gap(1).Children(func() {
		for _, line := range lines {
			color := t.TextMuted
			switch {
			case strings.HasPrefix(line, "+"):
				color = t.Success
			case strings.HasPrefix(line, "-"):
				color = t.Danger
			}
			ui.Text(c, line).
				Font("monospace").
				FontSize(11).
				TextColor(color).
				MaxLines(1)
		}
	})
}

// toolSummary is the short argument a tool card shows beside its name.
func toolSummary(input string) string {
	var values map[string]any
	if err := json.Unmarshal([]byte(input), &values); err != nil {
		return ""
	}
	for _, key := range []string{"command", "path", "pattern"} {
		value, ok := values[key].(string)
		if ok && value != "" {
			return value
		}
	}
	return ""
}

// draftWorkspace lets a draft choose its folder between the welcome and the
// composer.
func (a *App) draftWorkspace(c *ui.Context, conv *agent.Conversation) {
	label := a.text.NoWorkspace()
	if conv.Workspace != "" {
		label = workspaceName(conv.Workspace)
	}
	ui.Row(c).Justify(ui.Center).Children(func() {
		chip := components.Chip(c, components.ChipProps{
			Label:         label,
			LabelMaxWidth: 320,
			Chevron:       true,
			AccessLabel:   a.text.ChooseWorkspace(),
		})
		chip.PopoverMenuButton(a.workspaceMenu(conv))
	})
}

// workspaceButton shows the conversation's folder and lists the recent
// ones.
func (a *App) workspaceButton(c *ui.Context, conv *agent.Conversation) {
	t := c.Theme()
	label := a.text.NoWorkspace()
	if conv.Workspace != "" {
		label = workspaceName(conv.Workspace)
	}
	button := ui.ButtonBase(c).Height(24).Padding(0, 8).Radius(6).Label(label)
	if button.Hovered() {
		button.Background(t.Surface)
	}
	button.Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).MaxLines(1).MaxWidth(130)
		ui.Text(c, "▾").FontSize(9).TextColor(t.TextMuted)
	})
	button.PopoverMenuButton(a.workspaceMenu(conv))
}

// pickWorkspace asks for a folder with the system's picker.
func (a *App) pickWorkspace(conv *agent.Conversation) {
	if a.Win == nil {
		return
	}
	win := a.Win
	title := a.text.ChooseWorkspace()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      win,
			Title:       title,
			DefaultPath: conv.Workspace,
			Directory:   true,
		})
		if err != nil {
			a.update(func() {
				a.chatErr = a.text.ErrWorkspace() + err.Error()
			})
			return
		}
		if len(paths) == 0 {
			return
		}
		workspace := paths[0]
		a.update(func() {
			a.chatErr = ""
			a.chooseWorkspace(conv, workspace)
		})
	}()
}

// composer maps the conversation to the composer component: its draft, what
// answers it, and the actions the buttons report.
func (a *App) composer(c *ui.Context, conv *agent.Conversation) {
	components.Composer(c, components.ComposerProps{
		Text:             &conv.Draft,
		Placeholder:      a.text.ComposerPlaceholder(),
		ModelLabel:       a.modelLabel(conv),
		ModelLive:        a.hasModel(conv),
		ModelAccessLabel: a.text.ChooseModel(),
		Busy:             conv.Streaming(),
		SendLabel:        a.text.Send(),
		StopLabel:        a.text.Stop(),
		OnSend:           func(text string) bool { return a.send(conv, text) },
		OnStop:           func() { a.stop(conv) },
		OnModel:          func() { a.openModelPicker(conv) },
		OnChange:         func(string) { a.saveDraftText(conv) },
	})
}
