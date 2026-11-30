package app

import (
	"lingzhu/internal/agent"
	"lingzhu/internal/components"

	"github.com/egoist/mygo/ui"
)

// chatRowGap is the vertical space between timeline rows, whether they hold
// a message or a run of tool calls.
const chatRowGap float32 = 18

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
		rows := a.view.rowsFor(conv)
		list.Key = func(i int) any { return rows[i].key }
		list.FollowEnd = true
		list.FollowAnimation = &ui.Smooth
		if len(rows) == 0 {
			ui.Column(c).Grow(1).Center().Children(func() {
				a.welcome(c, conv)
			})
		} else {
			ui.List(c, list, len(rows), func(i int) {
				row := rows[i]
				if row.compaction {
					a.compactionRow(c, conv)
					return
				}
				if row.message != nil {
					a.message(c, conv, row.message)
					return
				}
				a.messageActivity(c, conv, row.parts)
			}).
				Grow(1).
				Padding(24, 24, 18, 24).
				Gap(chatRowGap)
			// Reading older messages stops the list following the reply, so
			// a reply that arrives meanwhile would go unseen.
			if !list.AtEnd() {
				a.jumpToLatest(c, list)
			}
		}
		a.compactingRow(c, conv)
		a.queuedPrompts(c, conv)
		a.composer(c, conv)
	})
}

// jumpToLatest offers to scroll back to the newest message, for when the
// user is reading older ones as a reply arrives.
func (a *App) jumpToLatest(c *ui.Context, list *ui.ListState) {
	t := c.Theme()
	ui.Row(c).Justify(ui.Center).Children(func() {
		button := ui.ButtonBase(c).
			Height(26).
			Padding(0, 12).
			Radius(13).
			Label(a.text.JumpToLatest())
		button.Background(t.Surface).Border(1, t.Border)
		if button.Hovered() {
			button.Background(t.SurfaceHover)
		}
		button.Children(func() {
			ui.Text(c, a.text.JumpToLatest()).FontSize(12).TextColor(t.Text)
		})
		if button.Clicked() {
			list.ScrollToEnd()
		}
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
	subtitle := a.text.WelcomeNoModel()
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

// composer maps the conversation to the composer component: its draft, what
// answers it, and the actions the buttons report.
func (a *App) composer(c *ui.Context, conv *agent.Conversation) {
	props := components.ComposerProps{
		Text:             &conv.Draft,
		Placeholder:      a.text.ComposerPlaceholder(),
		QueuePlaceholder: a.text.QueuePlaceholder(),
		ModelLabel:       a.modelLabel(conv),
		ModelLive:        a.hasModel(conv),
		ModelAccessLabel: a.text.ChooseModel(),
		Busy:             conv.Busy(),
		SendLabel:        a.text.Send(),
		QueueLabel:       a.text.QueueLabel(),
		StopLabel:        a.text.Stop(),
		OnSend:           func(text string) bool { return a.send(conv, text) },
		OnQueue:          func(text string) bool { return a.queue(conv, text) },
		OnStop:           func() { a.stop(conv) },
		OnModel:          func() { a.openModelPicker(conv) },
		OnChange:         func(string) { a.saveDraftText(conv) },
	}
	if a.hasReasoning(conv) {
		props.ReasoningLabel = a.reasoningLabel(conv)
		props.ReasoningAccessLabel = a.text.ReasoningLevel()
		props.ReasoningMenu = a.reasoningMenu(conv)
	}
	components.Composer(c, props)
}
