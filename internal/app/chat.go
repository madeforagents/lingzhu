package app

import (
	"lingzhu/internal/agent"
	"lingzhu/internal/components"

	"github.com/egoist/mygo/ui"
)

// chatRowGap is the vertical space between timeline rows, whether they hold a message or a run of tool calls.
const chatRowGap float32 = 18

// The message list's padding, and where its content ends above its bottom edge.
const (
	chatListPadX      float32 = 24
	chatListPadTop    float32 = 24
	chatListPadBottom float32 = 18
)

// chatScroll holds the previous frame's list end so the jump offer stays steady as rows rebuild.
type chatScroll struct {
	viewport     ui.Rect
	viewportConv uint64
	lastRow      ui.Rect
	lastRowConv  uint64
	screenRows   int
	screenConv   uint64
	shown        bool
	shownEnd     bool
}

// jumpHysteresis keeps the offer from changing at the threshold's last pixels.
const jumpHysteresis float32 = 24

// endDistance is how far the conversation's end is below the visible content, in DIPs.
func (s chatScroll) endDistance() (float32, bool) {
	if s.viewport.H <= 0 || s.lastRowConv == 0 || s.lastRowConv != s.viewportConv {
		return 0, false
	}
	bottom := s.viewport.Y + s.viewport.H - chatListPadBottom
	return s.lastRow.Y + s.lastRow.H - bottom, true
}

// beyond reports whether distance is far enough, with a margin for the offer's state.
func (s chatScroll) beyond(distance float32) bool {
	limit := max(400, s.viewport.H)
	if s.shown {
		return distance > limit-jumpHysteresis
	}
	return distance > limit+jumpHysteresis
}

// farFromEnd reports whether the end is more than max(400, list height) below, keeping a measured offer across list rebuilds.
func (s chatScroll) farFromEnd(convID uint64, rows int, list *ui.ListState) bool {
	if s.viewportConv != convID || s.viewport.H <= 0 {
		return false
	}
	if distance, ok := s.endDistance(); ok {
		return s.beyond(distance)
	}
	if s.shown && s.shownEnd {
		return true
	}
	first, last := list.Visible()
	if last < first {
		return false
	}
	screen := last - first + 1
	if s.screenConv == convID && s.screenRows > 0 {
		screen = s.screenRows
	}
	if s.shown {
		return rows-1-last >= screen-1
	}
	return rows-1-last >= screen+1
}

// chat draws the chosen conversation, its messages, and the composer.
func (a *App) chat(c *ui.Context) {
	conv := a.current()
	if conv == nil {
		a.emptyChat(c)
		return
	}
	draft := conv.Temporary && len(conv.Messages) == 0
	ui.Column(c.Key(conv.ID)).Grow(1).FillHeight().Children(func() {
		ui.Row(c).
			Height(48).
			PaddingX(20).
			AlignItems(ui.Center).
			Children(func() {
				ui.Text(c, a.chatTitle(conv)).
					FontSize(13).
					FontWeight(530).
					MaxLines(1).
					Grow(1)
			})
		if draft {
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Column(c).MaxWidth(840).FillWidth().Gap(16).Children(func() {
					a.welcome(c)
					a.draftWorkspace(c, conv)
					a.composer(c, conv)
				})
			})
			return
		}
		list := a.view.listFor(conv.ID)
		rows := a.rowsFor(conv)
		list.Key = func(i int) any { return rows[i].key }
		list.FollowEnd = true
		scroll := a.view.chatScroll
		a.view.chatScroll = chatScroll{
			screenRows: scroll.screenRows,
			screenConv: scroll.screenConv,
		}
		atEnd := list.AtEnd()
		if atEnd {
			if first, last := list.Visible(); last >= first {
				a.view.chatScroll.screenRows = last - first + 1
				a.view.chatScroll.screenConv = conv.ID
			}
		}
		if len(rows) == 0 {
			ui.Column(c).Grow(1).Center().Children(func() {
				a.welcome(c)
			})
		} else {
			ui.Column(c).Grow(1).
				Draw(func(_ *ui.Painter, r ui.Rect) {
					a.view.chatScroll.viewport = r
					a.view.chatScroll.viewportConv = conv.ID
				}).
				Children(func() {
					ui.List(c, list, len(rows), func(i int) {
						build := func() {
							row := rows[i]
							switch row.kind {
							case chatRowCompaction:
								a.compactionRow(c, conv)
							case chatRowMessage:
								a.message(c, conv, row.message)
							case chatRowText:
								a.messagePart(c, row.parts[0])
							case chatRowActivity:
								a.messageActivity(c, conv, row.parts, row.activity)
							}
						}
						if i != len(rows)-1 {
							build()
							return
						}
						ui.Column(c).FillWidth().
							Draw(func(_ *ui.Painter, r ui.Rect) { a.measureLastRow(conv, r, atEnd) }).
							Children(build)
					}).
						Grow(1).
						Padding(chatListPadTop, chatListPadX, chatListPadBottom, chatListPadX).
						Gap(chatRowGap)
					show := !atEnd && scroll.farFromEnd(conv.ID, len(rows), list)
					if show {
						a.jumpToLatest(c, list)
					}
					_, measured := scroll.endDistance()
					a.view.chatScroll.shown = show
					a.view.chatScroll.shownEnd = show && measured
				})
		}
		a.workingRow(c, conv)
		a.backgroundTasks(c, conv)
		a.queuedPrompts(c, conv)
		a.composer(c, conv)
	})
}

// workingRow keeps one status for the whole reply at the timeline's end.
func (a *App) workingRow(c *ui.Context, conv *agent.Conversation) {
	if !conv.Busy() {
		return
	}
	t := c.Theme()
	ui.Row(c).
		FillWidth().
		MaxWidth(760).
		AlignSelf(ui.Center).
		Padding(0, 24, 6, 24).
		Children(func() {
			ui.Text(c, a.text.Working()).FontSize(11).TextColor(t.TextMuted)
		})
}

// jumpToLatest floats an offer over the list to return to the newest message.
func (a *App) jumpToLatest(c *ui.Context, list *ui.ListState) {
	t := c.Theme()
	button := ui.ButtonBase(c).
		Attach(ui.AnchorBottom, ui.AnchorBottom).
		Bottom(14).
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
}

// measureLastRow records the last row and asks for a frame when this paint crosses the threshold.
func (a *App) measureLastRow(conv *agent.Conversation, r ui.Rect, atEnd bool) {
	s := &a.view.chatScroll
	s.lastRow, s.lastRowConv = r, conv.ID
	if s.viewportConv != conv.ID {
		return
	}
	distance, ok := s.endDistance()
	if !ok {
		return
	}
	should := !atEnd && s.beyond(distance)
	if should != s.shown && a.Win != nil && !a.closed {
		a.Win.Invalidate()
	}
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
func (a *App) welcome(c *ui.Context) {
	ui.Column(c).MaxWidth(400).AlignSelf(ui.Center).Children(func() {
		ui.Text(c, a.text.WelcomeTitle()).
			FontSize(22).
			FontWeight(600).
			TextAlign(ui.Center)
	})
}

// composer maps the conversation to the composer component: its draft, what answers it, and the actions the buttons report.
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
