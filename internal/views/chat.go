package views

import (
	"strings"

	"lingzhu/internal/agent"
	"lingzhu/internal/components"
	"lingzhu/internal/job"
	"lingzhu/internal/locales"
	"lingzhu/internal/present"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// ChatHost is the app state and actions the chat timeline draws from.
type ChatHost interface {
	Text() locales.Messages
	Title(*agent.Conversation) string
	Rows(*agent.Conversation) []present.Row
	List(uint64) *ui.ListState
	Scroll() *ChatScroll
	DockHeight() float32
	SetDockHeight(float32)
	Markdown() *markdown.Options
	OpenPart(string) *bool
	ScrollState(string) *ui.ScrollState
	Copier(string, string) components.CopyProps
	CopierOutput(string, string) components.CopyProps
	OutputText(string) string
	RevealCall(*agent.Conversation, string) bool
	Invalidate()
	NewChat()
	WorkspaceLabel(*agent.Conversation) string
	WorkspaceMenu(*agent.Conversation) func(*ui.Menu)
	ModelLabel(*agent.Conversation) string
	HasModel(*agent.Conversation) bool
	Send(*agent.Conversation, string) bool
	Queue(*agent.Conversation, string) bool
	Stop(*agent.Conversation)
	OpenModelPicker(*agent.Conversation)
	SaveDraft(*agent.Conversation)
	HasReasoning(*agent.Conversation) bool
	ReasoningLabel(*agent.Conversation) string
	ReasoningMenu(*agent.Conversation) func(*ui.Menu)
	QueuePaused(*agent.Conversation) bool
	SendQueued(*agent.Conversation) bool
	SteerQueued(*agent.Conversation, int) bool
	RemoveQueued(*agent.Conversation, int)
	BackgroundState() *BackgroundState
	BackgroundJobs(*agent.Conversation) []job.Record
	StopBackground(string)
}

// Chat draws the chosen conversation, its messages, and the composer.
func Chat(c *ui.Context, host ChatHost, conv *agent.Conversation) {
	if conv == nil {
		emptyChat(c, host)
		return
	}
	draft := conv.Temporary && len(conv.Messages) == 0
	ui.Column(c.Key(conv.ID)).Grow(1).FillHeight().Children(func() {
		ui.Row(c).
			Height(48).
			PaddingX(20).
			AlignItems(ui.Center).
			Children(func() {
				ui.Text(c, host.Title(conv)).
					FontSize(13).
					FontWeight(530).
					MaxLines(1).
					Grow(1)
			})
		if draft {
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Column(c).FillWidth().Gap(chatGapInline).Children(func() {
					welcome(c, host)
					DraftWorkspace(c, WorkspaceProps{
						Text:        host.Text(),
						Label:       host.WorkspaceLabel(conv),
						AccessLabel: host.Text().ChooseWorkspace(),
						Menu:        host.WorkspaceMenu(conv),
					})
					composer(c, host, conv)
				})
			})
			return
		}
		list := host.List(conv.ID)
		rows := host.Rows(conv)
		status := conv.Busy()
		count := len(rows)
		if count > 0 {
			count++
		}
		prev := *host.Scroll()
		scroll := host.Scroll()
		*scroll = ChatScroll{screenRows: prev.screenRows, screenConv: prev.screenConv}
		pad := chatListPadBottom + host.DockHeight() + chatTail
		lastRow := -1
		for i := len(rows) - 1; i >= 0; i-- {
			if pendingRow(rows[i]) {
				continue
			}
			lastRow = i
			break
		}
		var reserve float32
		if lastRow >= 0 && rows[lastRow].Kind != present.RowActivity {
			reserve = chatActivityHeight
		}
		list.Key = func(i int) any {
			if i >= len(rows) {
				return "lane"
			}
			return rows[i].Key
		}
		list.FollowEnd = true
		atEnd := list.AtEnd()
		if atEnd {
			if first, last := list.Visible(); last >= first {
				scroll.screenRows = last - first + 1
				scroll.screenConv = conv.ID
			}
		}
		if count == 0 {
			ui.Column(c).Grow(1).Center().Children(func() {
				welcome(c, host)
			})
		} else {
			ui.Column(c).Grow(1).
				Draw(func(_ *ui.Painter, r ui.Rect) {
					scroll.viewport = ui.Rect{X: r.X, Y: r.Y, W: r.W, H: max(0, r.H-pad)}
					scroll.viewportConv = conv.ID
				}).
				Children(func() {
					ui.List(c, list, count, func(i int) {
						last := i == count-1
						column := ui.Column(c).FillWidth()
						if i < len(rows) {
							space := rows[i].Gap
							switch {
							case i >= len(rows)-1:
								space = 0
								if rows[i].Kind != present.RowActivity && !pendingRow(rows[i]) && (userRow(rows[i]) || status) {
									space = present.GapBlock
								}
							case pendingRow(rows[i+1]) && rows[i].Kind == present.RowActivity:
								space = 0
							}
							column.Padding(0, 0, space, 0)
						}
						if last {
							column.Draw(func(_ *ui.Painter, r ui.Rect) {
								if scroll.measureLastRow(conv.ID, r, atEnd) {
									host.Invalidate()
								}
							})
						}
						if i >= len(rows) {
							column.Children(func() { statusLane(c, host, status, reserve) })
							return
						}
						column.Children(func() { drawChatRow(c, host, conv, rows[i]) })
					}).
						Grow(1).
						Padding(chatListPadTop, chatGutter, pad, chatGutter).
						Gap(0)
					chatFade(c, host)
					show := !atEnd && prev.farFromEnd(conv.ID, count, list)
					if show {
						jumpToLatest(c, host, list)
					}
					_, measured := prev.endDistance()
					scroll.shown = show
					scroll.shownEnd = show && measured
				})
		}
		dock(c, host, conv)
	})
}

// dock floats the chips, the queue and the composer over the timeline's end, so the conversation scrolls on underneath it.
func dock(c *ui.Context, host ChatHost, conv *agent.Conversation) {
	dock := ui.Column(c).Attach(ui.AnchorBottom, ui.AnchorBottom).FillWidth()
	dock.Draw(func(_ *ui.Painter, r ui.Rect) {
		if r.H != host.DockHeight() {
			host.SetDockHeight(r.H)
			host.Invalidate()
		}
	})
	dock.Children(func() {
		backgroundTasks(c, host, conv)
		queuedPrompts(c, host, conv)
		composer(c, host, conv)
	})
}

// backgroundTasks floats one chip above the composer naming the running commands.
func backgroundTasks(c *ui.Context, host ChatHost, conv *agent.Conversation) {
	state := host.BackgroundState()
	if state.conv != conv.ID {
		state.conv, state.open = conv.ID, false
	}
	jobs := host.BackgroundJobs(conv)
	if len(jobs) == 0 {
		state.open = false
		return
	}
	chatColumn(c, 0, ChatRowPad, func() {
		BackgroundTasks(c, BackgroundProps{
			Open:   &state.open,
			Text:   host.Text(),
			Jobs:   jobs,
			OnStop: host.StopBackground,
		})
	})
}

// chatFade dims the timeline's end into the background, so content scrolling under the dock fades instead of cutting at its edge.
func chatFade(c *ui.Context, host ChatHost) {
	t := c.Theme()
	ui.Box(c).
		Attach(ui.AnchorBottom, ui.AnchorBottom).
		FillWidth().
		Height(host.DockHeight()+chatFadeHeight).
		Gradient(t.Background.Alpha(0), t.Background, 180).
		IgnoreInput(true).
		AccessHidden(true)
}

// userRow reports whether a row is the user's own message.
func userRow(row present.Row) bool {
	return row.Kind == present.RowMessage && row.Message != nil && row.Message.Role == agent.RoleUser
}

// pendingRow reports whether a row is a reply that has shown nothing yet, which a call may take over without moving the list.
func pendingRow(row present.Row) bool {
	m := row.Message
	return row.Kind == present.RowMessage && m != nil && m.Role == agent.RoleAssistant && !m.Done &&
		strings.TrimSpace(m.Text) == "" && !present.MessagePartsVisible(m)
}

// drawChatRow draws one projected row.
func drawChatRow(c *ui.Context, host ChatHost, conv *agent.Conversation, row present.Row) {
	switch row.Kind {
	case present.RowCompaction:
		compactionRow(c, host, conv)
	case present.RowMessage:
		message(c, host, conv, row.Message, row.Copy, row.Footer)
	case present.RowText:
		messagePart(c, host, conv, row.Parts[0], row.Copy, row.Footer)
	case present.RowActivity:
		messageActivity(c, host, conv, row.Parts, row.Activity)
	}
}

// statusLane draws the reply's status in the lane the timeline keeps below its last row, with room for a call that may follow.
func statusLane(c *ui.Context, host ChatHost, busy bool, reserve float32) {
	t := c.Theme()
	lane := ui.Column(c).
		FillWidth().
		MaxWidth(ChatColumnWidth).
		AlignSelf(ui.Center).
		Height(ChatLane+reserve).
		Padding(chatLanePad+reserve, 0, 0, 0)
	if !busy {
		return
	}
	lane.Role(ui.RoleStatus).Label(host.Text().Working())
	lane.Children(func() {
		components.Shimmer(c, components.ShimmerProps{
			Text: host.Text().Working(),
			Base: t.TextMuted,
			Peak: t.Text,
		}).FontSize(13).FontWeight(530).AccessHidden(true)
	})
}

// jumpToLatest floats an offer over the list to return to the newest message.
func jumpToLatest(c *ui.Context, host ChatHost, list *ui.ListState) {
	t := c.Theme()
	button := ui.ButtonBase(c).
		Attach(ui.AnchorBottom, ui.AnchorBottom).
		Bottom(host.DockHeight()+12).
		Height(28).
		Padding(0, 10).
		Radius(8).
		Label(host.Text().JumpToLatest())
	button.Background(t.Surface).Border(1, t.Border)
	if button.Hovered() {
		button.Background(t.SurfaceHover)
	}
	button.Children(func() {
		ui.Text(c, host.Text().JumpToLatest()).FontSize(12).TextColor(t.Text)
	})
	clicked := button.Clicked()
	if clicked || button.Pressed() {
		list.ScrollToEnd()
	}
}

// emptyChat fills the window when no conversation is open.
func emptyChat(c *ui.Context, host ChatHost) {
	t := c.Theme()
	text := host.Text()
	ui.Column(c).Grow(1).FillHeight().Center().Children(func() {
		ui.Column(c).MaxWidth(420).Gap(10).Children(func() {
			ui.Text(c, text.WelcomeTitle()).
				FontSize(22).
				FontWeight(600).
				TextAlign(ui.Center)
			ui.Text(c, text.NoChats()).
				TextColor(t.TextMuted).
				TextAlign(ui.Center)
			ui.Row(c).Justify(ui.Center).Children(func() {
				components.ContrastButton(c, text.NewChat(), host.NewChat)
			})
		})
	})
}

// welcome fills an empty conversation.
func welcome(c *ui.Context, host ChatHost) {
	ui.Column(c).MaxWidth(400).AlignSelf(ui.Center).Children(func() {
		ui.Text(c, host.Text().WelcomeTitle()).
			FontSize(22).
			FontWeight(600).
			TextAlign(ui.Center)
	})
}

// composer maps the conversation to the composer component: its draft, what answers it, and the actions the buttons report.
func composer(c *ui.Context, host ChatHost, conv *agent.Conversation) {
	text := host.Text()
	props := components.ComposerProps{
		Text:             &conv.Draft,
		Placeholder:      text.ComposerPlaceholder(),
		QueuePlaceholder: text.QueuePlaceholder(),
		ModelLabel:       host.ModelLabel(conv),
		ModelLive:        host.HasModel(conv),
		ModelAccessLabel: text.ChooseModel(),
		Busy:             conv.Busy(),
		SendLabel:        text.Send(),
		QueueLabel:       text.QueueLabel(),
		StopLabel:        text.Stop(),
		OnSend:           func(t string) bool { return host.Send(conv, t) },
		OnQueue:          func(t string) bool { return host.Queue(conv, t) },
		OnStop:           func() { host.Stop(conv) },
		OnModel:          func() { host.OpenModelPicker(conv) },
		OnChange:         func(string) { host.SaveDraft(conv) },
	}
	if host.HasReasoning(conv) {
		props.ReasoningLabel = host.ReasoningLabel(conv)
		props.ReasoningAccessLabel = text.ReasoningLevel()
		props.ReasoningMenu = host.ReasoningMenu(conv)
	}
	chatColumn(c, 0, 0, func() { components.Composer(c, props) })
}
