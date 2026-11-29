package app

import (
	"lingzhu/internal/agent"
	"lingzhu/internal/components"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// chat draws the chosen conversation: its title, its messages, and the
// composer that sends the next one.
func (a *App) chat(c *ui.Context) {
	conv := a.current()
	t := c.Theme()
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
				ui.Text(c, a.modelLabel(conv)).
					FontSize(11).
					TextColor(t.TextMuted)
			})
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

// welcome fills an empty conversation.
func (a *App) welcome(c *ui.Context, conv *agent.Conversation) {
	t := c.Theme()
	subtitle := a.text.WelcomeDemo()
	if a.hasModel(conv) {
		subtitle = a.text.WelcomeModel(a.modelLabel(conv))
	}
	ui.Column(c).MaxWidth(400).Gap(8).Children(func() {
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
		if m.Text == "" && !m.Done {
			ui.Text(c, a.text.Typing()).FontSize(12).TextColor(t.TextMuted)
		}
		if m.Done {
			markdown.View(c, m.Text, &a.view.md)
		} else {
			markdown.Stream(c, m.Text, &a.view.md)
		}
		if m.Err != "" {
			ui.Text(c, m.Err).
				FontSize(12).
				TextColor(t.Danger).
				Selectable()
		}
	})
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
	})
}
