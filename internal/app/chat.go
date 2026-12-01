package app

import (
	"lingzhu/internal/agent"
	"lingzhu/internal/components"

	"github.com/egoist/mygo/ui"
)

// The message list's padding, and where its content ends above its bottom edge.
const (
	chatListPadTop    float32 = 24
	chatListPadBottom float32 = 6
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
	bottom := s.viewport.Y + s.viewport.H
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
				ui.Column(c).FillWidth().Gap(chatGapInline).Children(func() {
					a.welcome(c)
					a.draftWorkspace(c, conv)
					a.composer(c, conv)
				})
			})
			return
		}
		list := a.view.listFor(conv.ID)
		rows := a.rowsFor(conv)
		status := conv.Busy()
		count := len(rows)
		if count > 0 {
			count++
		}
		pad := chatListPadBottom + a.view.dockHeight + chatTail
		list.Key = func(i int) any {
			if i >= len(rows) {
				return "lane"
			}
			return rows[i].key
		}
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
		if count == 0 {
			ui.Column(c).Grow(1).Center().Children(func() {
				a.welcome(c)
			})
		} else {
			ui.Column(c).Grow(1).
				Draw(func(_ *ui.Painter, r ui.Rect) {
					a.view.chatScroll.viewport = ui.Rect{X: r.X, Y: r.Y, W: r.W, H: max(0, r.H-pad)}
					a.view.chatScroll.viewportConv = conv.ID
				}).
				Children(func() {
					ui.List(c, list, count, func(i int) {
						last := i == count-1
						column := ui.Column(c).FillWidth()
						if i < len(rows) {
							space := rows[i].gap
							if i >= len(rows)-1 {
								space = 0
							}
							column.Padding(0, 0, space, 0)
						}
						if last {
							column.Draw(func(_ *ui.Painter, r ui.Rect) { a.measureLastRow(conv, r, atEnd) })
						}
						if i >= len(rows) {
							column.Children(func() { a.statusLane(c, status) })
							return
						}
						column.Children(func() { a.drawChatRow(c, conv, rows[i]) })
					}).
						Grow(1).
						Padding(chatListPadTop, chatGutter, pad, chatGutter).
						Gap(0)
					a.chatFade(c)
					show := !atEnd && scroll.farFromEnd(conv.ID, count, list)
					if show {
						a.jumpToLatest(c, list)
					}
					_, measured := scroll.endDistance()
					a.view.chatScroll.shown = show
					a.view.chatScroll.shownEnd = show && measured
				})
		}
		a.dock(c, conv)
	})
}

// dock floats the chips, the queue and the composer over the timeline's end, so the conversation scrolls on underneath it.
func (a *App) dock(c *ui.Context, conv *agent.Conversation) {
	dock := ui.Column(c).Attach(ui.AnchorBottom, ui.AnchorBottom).FillWidth()
	dock.Draw(func(_ *ui.Painter, r ui.Rect) { a.measureDock(r) })
	dock.Children(func() {
		a.backgroundTasks(c, conv)
		a.queuedPrompts(c, conv)
		a.composer(c, conv)
	})
}

// chatFade dims the timeline's end into the background, so content scrolling under the dock fades instead of cutting at its edge.
func (a *App) chatFade(c *ui.Context) {
	t := c.Theme()
	ui.Box(c).
		Attach(ui.AnchorBottom, ui.AnchorBottom).
		FillWidth().
		Height(a.view.dockHeight+chatFade).
		Gradient(t.Background.Alpha(0), t.Background, 180).
		IgnoreInput(true).
		AccessHidden(true)
}

// measureDock records the height the dock took, which the list reserves at its end and asks a frame to apply.
func (a *App) measureDock(r ui.Rect) {
	if r.H == a.view.dockHeight {
		return
	}
	a.view.dockHeight = r.H
	if a.Win != nil && !a.closed {
		a.Win.Invalidate()
	}
}

// drawChatRow draws one projected row.
func (a *App) drawChatRow(c *ui.Context, conv *agent.Conversation, row chatRow) {
	switch row.kind {
	case chatRowCompaction:
		a.compactionRow(c, conv)
	case chatRowMessage:
		a.message(c, conv, row.message, row.copy)
	case chatRowText:
		a.messagePart(c, conv, row.parts[0], row.copy)
	case chatRowActivity:
		a.messageActivity(c, conv, row.parts, row.activity)
	}
}

// statusLane draws the reply's status in the lane the timeline keeps below its last row, as opencode's status lane does; the lane holds its height while the status is away.
func (a *App) statusLane(c *ui.Context, busy bool) {
	t := c.Theme()
	lane := ui.Column(c).
		FillWidth().
		MaxWidth(chatColumnWidth).
		AlignSelf(ui.Center).
		Height(chatLane).
		Padding(chatLanePad, 0, 0, 0)
	if !busy {
		return
	}
	lane.Role(ui.RoleStatus).Label(a.text.Working())
	lane.Children(func() {
		components.Shimmer(c, components.ShimmerProps{
			Text: a.text.Working(),
			Base: t.TextMuted,
			Peak: t.Text,
		}).FontSize(13).FontWeight(530).AccessHidden(true)
	})
}

// jumpToLatest floats an offer over the list to return to the newest message.
func (a *App) jumpToLatest(c *ui.Context, list *ui.ListState) {
	t := c.Theme()
	button := ui.ButtonBase(c).
		Attach(ui.AnchorBottom, ui.AnchorBottom).
		Bottom(a.view.dockHeight+12).
		Height(28).
		Padding(0, 10).
		Radius(8).
		Label(a.text.JumpToLatest())
	button.Background(t.Surface).Border(1, t.Border)
	if button.Hovered() {
		button.Background(t.SurfaceHover)
	}
	button.Children(func() {
		ui.Text(c, a.text.JumpToLatest()).FontSize(12).TextColor(t.Text)
	})
	clicked := button.Clicked()
	if clicked || button.Pressed() {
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
	chatColumn(c, 0, 0, func() { components.Composer(c, props) })
}
