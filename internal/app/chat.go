package app

import (
	"lingzhu/internal/agent"
	"lingzhu/internal/components"

	"github.com/egoist/mygo/ui"
)

// chatRowGap is the vertical space between timeline rows, whether they hold
// a message or a run of tool calls.
const chatRowGap float32 = 18

// The message list's padding, and where its content ends above its bottom
// edge.
const (
	chatListPadX      float32 = 24
	chatListPadTop    float32 = 24
	chatListPadBottom float32 = 18
)

// chatScroll remembers where the message list and its last row were in the
// previous frame, so the offer to return to the end can wait until the reader
// is more than a screen away. shown is whether the offer was built, and
// lastRowH the last row's height while the list still built it.
type chatScroll struct {
	viewport     ui.Rect
	viewportConv uint64
	lastRow      ui.Rect
	lastRowConv  uint64
	lastRowH     float32
	lastRowHConv uint64
	shown        bool
	shownConv    uint64
}

// endDistance is how far the conversation's end is below the list's visible
// content, in DIPs: at most zero at the end, positive when it is out of view.
func (s chatScroll) endDistance() (float32, bool) {
	if s.viewport.H <= 0 || s.lastRowConv == 0 || s.lastRowConv != s.viewportConv {
		return 0, false
	}
	bottom := s.viewport.Y + s.viewport.H - chatListPadBottom
	return s.lastRow.Y + s.lastRow.H - bottom, true
}

// farFromEnd reports whether the end of the conversation is more than a
// screen below the list, as opencode's timeline asks before it offers its
// jump button: max(400 DIPs, the list's height). It reads the previous
// frame's measurements, so it says no until the list has laid out once.
func (s chatScroll) farFromEnd(convID uint64, rows int, list *ui.ListState) bool {
	if s.viewportConv != convID || s.viewport.H <= 0 {
		return false
	}
	limit := max(400, s.viewport.H)
	if distance, ok := s.endDistance(); ok {
		return distance > limit
	}
	// The last row is beyond the rows the list built, so the end is below the
	// view. A row it measured taller than the limit is far on its own; else
	// count a screen of rows gone by as far enough.
	if s.lastRowHConv == convID && s.lastRowH > limit {
		return true
	}
	first, last := list.Visible()
	visible := last - first + 1
	return visible > 0 && rows-1-last >= visible
}

// chat draws the chosen conversation: its title, its messages, and the
// composer that sends the next one. With no conversation open, as after
// deleting the last draft, it offers a new one.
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
		// A draft is not a session yet: the welcome, the workspace choice
		// and the composer wait together in the middle of the window, as
		// opencode's new session does, until the first message sends them
		// to the usual places.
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
		// Following pins the newest row to the end at once, as opencode's
		// timeline does while it follows: a spring keeps gliding toward a
		// target that grows with every streamed token, which reads as the
		// content swaying while the model works.
		list.FollowEnd = true
		// The offer reads where the list was in the last frame; this frame's
		// paint records it again.
		scroll := a.view.chatScroll
		// Keep the last row's height after it leaves the built rows: it is a
		// lower bound of how far the end is below. Its box, though, must not
		// be used once the list stops building it.
		a.view.chatScroll = chatScroll{lastRowH: scroll.lastRowH, lastRowHConv: scroll.lastRowHConv}
		atEnd := list.AtEnd()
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
						// The last row's box measures how far its end is
						// below the list, when the list built it.
						ui.Column(c).FillWidth().
							Draw(func(_ *ui.Painter, r ui.Rect) { a.measureLastRow(conv, r, atEnd) }).
							Children(build)
					}).
						Grow(1).
						Padding(chatListPadTop, chatListPadX, chatListPadBottom, chatListPadX).
						Gap(chatRowGap)
					// Reading older messages stops the list following the reply, so
					// a reply that arrives meanwhile would go unseen. The offer
					// floats over the list, and waits until the reader is a screen
					// away, as opencode's timeline does.
					show := !atEnd && scroll.farFromEnd(conv.ID, len(rows), list)
					if show {
						a.jumpToLatest(c, list)
					}
					a.view.chatScroll.shown = show
					a.view.chatScroll.shownConv = conv.ID
				})
		}
		a.workingRow(c, conv)
		a.queuedPrompts(c, conv)
		a.composer(c, conv)
	})
}

// workingRow keeps one status for the whole reply at the timeline's end, so
// it does not change between waiting, thinking and running.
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

// jumpToLatest offers to scroll back to the newest message, for when the
// user is reading older ones as a reply arrives. It floats over the bottom of
// the list, so it takes no room from the messages.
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

// measureLastRow records where the last row showed, and asks for the frame
// that shows or hides the offer when this frame's layout crossed its
// threshold. It runs in paint, after the list laid the row out.
func (a *App) measureLastRow(conv *agent.Conversation, r ui.Rect, atEnd bool) {
	s := &a.view.chatScroll
	s.lastRow, s.lastRowConv = r, conv.ID
	s.lastRowH, s.lastRowHConv = r.H, conv.ID
	if s.viewportConv != conv.ID || s.shownConv != conv.ID {
		return
	}
	distance, ok := s.endDistance()
	if !ok {
		return
	}
	should := !atEnd && distance > max(400, s.viewport.H)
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
