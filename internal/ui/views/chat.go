package views

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/workspace/job"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// ChatHost is the app state and actions the chat timeline draws from.
type ChatHost interface {
	Text() locales.Messages
	Title(*agent.Conversation) string
	Rows(*agent.Conversation) []viewmodel.Row
	TurnView(*agent.Conversation) viewmodel.TurnView
	List(uint64) *ui.ListState
	HoldPlace(uint64)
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
	OpenApp(*agent.Conversation) components.OpenAppProps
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
			Gap(8).
			AlignItems(ui.Center).
			Children(func() {
				ui.Text(c, host.Title(conv)).
					FontSize(13).
					FontWeight(530).
					MaxLines(1).
					Grow(1).
					Shrink(1)
				openApp := host.OpenApp(conv)
				if openApp.Error != "" {
					ui.Text(c, openApp.Error).
						FontSize(11).
						TextColor(c.Theme().Danger).
						MaxLines(1).
						MaxWidth(260).
						Shrink(1).
						Role(ui.RoleAlert)
				}
				components.OpenAppButton(c, openApp)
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
		turn := host.TurnView(conv)
		count := len(rows)
		if count > 0 || turn.Live {
			count++
		}
		prev := *host.Scroll()
		scroll := host.Scroll()
		*scroll = ChatScroll{screenRows: prev.screenRows, screenConv: prev.screenConv}
		pad := chatListPadBottom + host.DockHeight() + chatTail
		var reserve float32
		if n := len(rows); n > 0 && rows[n-1].Kind != viewmodel.RowActivity {
			reserve = chatActivityHeight
		}
		list.Key = func(i int) any {
			if i >= len(rows) {
				return "lane"
			}
			return rows[i].Key
		}
		list.FollowEnd = true
		list.FollowAnimation = &ui.Smooth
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
							column.Padding(0, 0, rows[i].Gap, 0)
						}
						if last {
							column.Draw(func(_ *ui.Painter, r ui.Rect) {
								if scroll.measureLastRow(conv.ID, r, atEnd) {
									host.Invalidate()
								}
							})
						}
						if i >= len(rows) {
							column.Children(func() { statusLane(c, host, turn, reserve) })
							return
						}
						column.Children(func() { drawChatRow(c, host, conv, rows[i]) })
					}).
						Grow(1).
						Padding(chatListPadTop, chatGutter, pad, chatGutter).
						ScrollbarInsets(0, 0, pad, 0).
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
	dockColumn(c, 0, ChatRowPad, func() {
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

// drawChatRow draws one projected row.
func drawChatRow(c *ui.Context, host ChatHost, conv *agent.Conversation, row viewmodel.Row) {
	switch row.Kind {
	case viewmodel.RowCompaction:
		compactionRow(c, host, conv)
	case viewmodel.RowMessage:
		message(c, host, conv, row.Message, row.Copy, row.Footer)
	case viewmodel.RowError:
		messageError(c, host, row.Message)
	case viewmodel.RowText:
		messagePart(c, host, conv, row.Parts[0], row.Copy, row.Footer)
	case viewmodel.RowActivity:
		messageActivity(c, host, conv, row.Parts, row.Activity)
	}
}

// statusLane draws the reply's status in the lane the timeline keeps below its last row, with room for a call that may follow.
func statusLane(c *ui.Context, host ChatHost, turn viewmodel.TurnView, reserve float32) {
	t := c.Theme()
	lane := ui.Column(c).
		FillWidth().
		MaxWidth(ChatColumnWidth).
		AlignSelf(ui.Center).
		Height(ChatLane+reserve).
		Padding(chatLanePad+reserve, 0, 0, 0)
	label := turn.Status(host.Text())
	if label == "" {
		return
	}
	lane.Role(ui.RoleStatus).Label(label)
	lane.Children(func() {
		if turn.Live {
			components.Shimmer(c, components.ShimmerProps{
				Text: label,
				Base: t.TextMuted,
				Peak: t.Text,
			}).FontSize(13).FontWeight(530).AccessHidden(true)
			return
		}
		ui.Text(c, label).FontSize(12).TextColor(t.TextMuted)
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
	dockColumn(c, 0, 0, func() { components.Composer(c, props) })
}
