package views

import (
	"fmt"

	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// ChatHost is the app state and actions the chat timeline draws from.
type ChatHost interface {
	Revision() *ui.Signal[uint64]
	Text() locales.Messages
	Title(uint64) string
	Rows(uint64) []viewmodel.Row
	TurnView(uint64) viewmodel.TurnView
	CostLabel(uint64) string
	ContextTokens(uint64) int
	Summary(uint64) string
	Empty(uint64) bool
	Busy(uint64) bool
	Queued(uint64) []string
	Draft(uint64) *ui.Signal[string]
	SetDraft(uint64, string)
	Markdown() *markdown.Options
	SetList(*ui.ListElement[viewmodel.Row, any])
	ChatScroll(uint64) *ui.ScrollState
	HoldTimeline(uint64)
	FindOpen() *ui.Signal[bool]
	FindQuery() *ui.Signal[string]
	FindIndex() *ui.Signal[int]
	TimelinePlace(uint64) string
	RememberTimelinePlace(uint64, string)
	OpenPart(string) *ui.Signal[bool]
	ScrollState(string) *ui.ScrollState
	Copier(string, string) components.CopyProps
	CopierFunc(string, func() string) components.CopyProps
	CopierOutput(string, string) components.CopyProps
	OutputText(string) string
	RevealCall(uint64, string) (int, bool)
	NewChat()
	WorkspaceLabel(uint64) string
	WorkspaceMenu(uint64) func(*ui.Menu)
	ModelLabel(uint64) string
	ModelProvider(uint64) string
	HasModel(uint64) bool
	Send(uint64, string) bool
	Queue(uint64, string) bool
	Stop(uint64)
	OpenModelPicker(uint64)
	OpenApp(uint64) components.OpenAppProps
	SaveDraft(uint64)
	HasReasoning(uint64) bool
	ReasoningLabel(uint64) string
	ReasoningMenu(uint64) func(*ui.Menu)
	QueuePaused(uint64) bool
	SendQueued(uint64) bool
	SteerQueued(uint64, int) bool
	RemoveQueued(uint64, int)
	EditQueued(uint64, int) bool
	MoveQueued(uint64, int, int)
	CanUndoQueued(uint64) bool
	UndoQueued(uint64) bool
	QueueFirst(uint64, string) bool
	BackgroundOpen(uint64) *ui.Signal[bool]
	BackgroundJobs(uint64) []viewmodel.BackgroundJob
	StopBackground(string)
	ForkMessage(uint64, uint64)
	MentionItems(uint64) []string
	MentionIndex(uint64) int
	MentionKey(uint64, ui.Key) bool
	MentionPick(uint64, int)
	CommandItems(uint64) []components.CommandSuggestion
	CommandIndex(uint64) int
	CommandKey(uint64, ui.Key) bool
	CommandPick(uint64, int)
	HistoryMove(uint64, bool) (string, bool)
	UndoFrom(uint64, uint64)
	AttachmentNames(uint64) []string
	Attach(uint64)
	AttachPaths(uint64, []string)
	RemoveAttachment(uint64, int)
	PasteAttachment(uint64) bool
}

// Chat draws the chosen conversation, its messages, and the composer.
func Chat(host ChatHost, convID uint64) {
	if convID == 0 {
		emptyChat(host)
		return
	}
	rev := host.Revision()
	draft := host.Draft(convID)
	chatCard(func() {
		chatHeader(host, convID)
		ui.Show(
			func() bool {
				rev.Get()
				return host.Empty(convID)
			},
			func() { draftPane(host, convID, draft) },
			func() { conversationPane(host, convID, draft) },
		)
	})
}

// chatCard frames a conversation as a panel floating on the page.
func chatCard(children func()) {
	ui.Column().
		Style(
			s.Grow(1), s.Height(s.Fill), s.Radius(10), s.Overflow(s.Clip),
			s.Background(components.PanelColor()), components.Raised(),
		).
		Children(children)
}

// chatHeader draws the conversation's title and open-in-app control.
func chatHeader(host ChatHost, convID uint64) {
	rev := host.Revision()
	ui.Row().
		Style(
			s.Height(48), s.Padding(0, 20), s.Gap(8), s.Align(s.Center),
			s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0),
		).
		Children(func() {
			ui.Text(func() string {
				rev.Get()
				return host.Title(convID)
			}).Style(s.FontSize(13), s.FontWeight(530), s.MaxLines(1), s.Grow(1), s.Shrink(1))
			components.IconButton(components.IconButtonProps{
				Icon:    "search",
				Label:   host.Text().FindInChat(),
				Size:    24,
				OnClick: func() { host.FindOpen().Set(true) },
			})
			ui.Dynamic(func() {
				rev.Get()
				if label := host.CostLabel(convID); label != "" {
					ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
				}
				openApp := host.OpenApp(convID)
				if openApp.Error != "" {
					ui.Text(openApp.Error).
						Style(s.FontSize(11), s.TextColor(s.Palette.Danger), s.MaxLines(1), s.MaxWidth(260), s.Shrink(1)).
						Role(ui.RoleAlert)
				}
				components.OpenAppButton(openApp)
			})
		})
}

// draftPane fills an empty conversation: a welcome, the workspace chip and the composer, together in the middle of the panel.
func draftPane(host ChatHost, convID uint64, draft *ui.Signal[string]) {
	rev := host.Revision()
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(chatGapInline)).Children(func() {
			welcome(host)
			DraftWorkspace(WorkspaceProps{
				Text:        host.Text(),
				Label:       func() string { rev.Get(); return host.WorkspaceLabel(convID) },
				AccessLabel: host.Text().ChooseWorkspace(),
				Menu:        host.WorkspaceMenu(convID),
			})
			composer(host, convID, draft)
		})
	})
}

// conversationPane draws the message list and the composer under it.
func conversationPane(host ChatHost, convID uint64, draft *ui.Signal[string]) {
	rev := host.Revision()
	rows := ui.NewMemoFunc(func() []viewmodel.Row {
		rev.Get()
		rows := host.Rows(convID)
		if host.TurnView(convID).Live && (len(rows) == 0 || rows[len(rows)-1].Kind != viewmodel.RowActivity) {
			rows = append(rows, viewmodel.Row{Key: "reserve", Spacer: chatActivityHeight})
		}
		return rows
	}, nil)
	ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
		var list *ui.ListElement[viewmodel.Row, any]
		findBar(host, func() []viewmodel.Row { return rows.Peek() }, func() *ui.ListElement[viewmodel.Row, any] { return list })
		ui.Box().Style(s.Grow(1)).Children(func() {
			list = ui.List(rows, func(row viewmodel.Row) any { return rowKey(row) }, func(row viewmodel.Row, _ ui.ListRow) {
				if row.Spacer > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(row.Spacer))
					return
				}
				column := ui.Column().Style(s.Width(s.Fill))
				if row.Gap > 0 {
					column.Style(s.Padding(0, 0, row.Gap, 0))
				}
				column.Children(func() { drawChatRow(host, convID, row, list) })
			}).
				FollowEnd().
				FollowAnimation(ui.Smooth).
				Style(s.Grow(1), s.Padding(chatListPadTop, chatGutter, chatListPadBottom, chatGutter), s.Gap(0))
			scroll := host.ChatScroll(convID)
			list.TrackScroll(scroll)
			if ui.Untrack(func() bool { return scroll.Y() < scroll.MaxY()-0.5 }) {
				list.HoldPlace()
			} else if place := host.TimelinePlace(convID); place != "" && ui.Untrack(func() bool { return scroll.Y() == 0 && scroll.MaxY() == 0 }) {
				for i, row := range rows.Peek() {
					if RowIdentity(row) == place {
						list.ScrollTo(i, s.Start)
						break
					}
				}
			}
			ui.OnCleanup(func() {
				first, _ := list.Visible()
				items := host.Rows(convID)
				if first >= 0 && first < len(items) {
					host.RememberTimelinePlace(convID, RowIdentity(items[first]))
				}
			})
			host.SetList(list)
			ui.Show(
				func() bool {
					rev.Get()
					return len(rows.Peek()) == 0
				},
				func() {
					ui.Column().Style(s.Grow(1), s.Align(s.Center)).Children(func() { welcome(host) })
				},
			)
			ui.Show(
				func() bool { return !list.AtEnd() },
				func() { jumpToLatest(host, list) },
			)
			ui.Dynamic(func() {
				rev.Get()
				statusLane(host, convID)
			})
		})
		ui.Column().
			Style(s.Width(s.Fill), s.Padding(0, chatDockGutter)).
			Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(chatDockWidth), s.AlignSelf(s.Center)).Children(func() {
					backgroundTasks(host, convID)
					queuedPrompts(host, convID)
					composer(host, convID, draft)
				})
			})
	})
}

// backgroundTasks floats one chip above the composer naming the running commands.
func backgroundTasks(host ChatHost, convID uint64) {
	BackgroundTasks(BackgroundProps{
		Open: host.BackgroundOpen(convID),
		Text: host.Text(),
		Jobs: func() []viewmodel.BackgroundJob {
			host.Revision().Get()
			return host.BackgroundJobs(convID)
		},
		OnStop: host.StopBackground,
	})
}

// jumpToLatest floats an offer over the list's bottom edge, out of the flow, to return to the newest message.
func jumpToLatest(host ChatHost, list *ui.ListElement[viewmodel.Row, any]) {
	ui.Row().Style(s.Position(s.Absolute), s.InsetStart(0), s.InsetEnd(0), s.Bottom(10), s.Justify(s.Center)).Children(func() {
		button := ui.ButtonBase().
			Style(
				s.Height(32), s.Padding(0, 12), s.Gap(6), s.Radius(8), s.Align(s.Center),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
			).
			Label(host.Text().JumpToLatest())
		button.OnClick(func() { list.ScrollToEnd() })
		button.Children(func() {
			components.SmallIcon("arrow-down").Style(s.TextColor(s.Palette.TextMuted))
			ui.Text(host.Text().JumpToLatest()).Style(s.FontSize(13), s.TextColor(s.Palette.Text))
		})
	})
}

// statusLane floats the reply's status above the composer, over the timeline, so the timeline never moves.
func statusLane(host ChatHost, convID uint64) {
	turn := host.TurnView(convID)
	label := turn.Status(host.Text())
	if label == "" {
		return
	}
	ui.Column().
		Style(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(4),
			s.Align(s.Center),
		).
		IgnoreInput(true).
		Role(ui.RoleStatus).
		Label(label).
		Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.Align(s.Start)).Children(func() {
				pill := ui.Row().
					Style(
						s.Height(28), s.Padding(0, 10), s.Radius(6), s.Align(s.Center),
						s.Background(components.PanelColor()), components.Raised(),
					)
				pill.Children(func() {
					if turn.Live {
						components.Shimmer(components.ShimmerProps{
							Text: label,
							Base: s.Palette.TextMuted,
							Peak: s.Palette.Text,
						}).Style(s.FontSize(13), s.FontWeight(530)).AccessHidden(true)
						return
					}
					ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
			})
		})
}

// emptyChat fills the window when no conversation is open.
func emptyChat(host ChatHost) {
	text := host.Text()
	chatCard(func() {
		ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Column().Style(s.MaxWidth(420), s.Gap(10)).Children(func() {
				ui.Text(text.WelcomeTitle()).Style(s.FontSize(22), s.FontWeight(600), s.TextAlign(s.Center))
				ui.Text(text.NoChats()).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
				ui.Row().Style(s.Justify(s.Center)).Children(func() {
					components.ContrastButton(text.NewChat(), host.NewChat)
				})
			})
		})
	})
}

// welcome fills an empty conversation.
func welcome(host ChatHost) {
	ui.Column().Style(s.MaxWidth(400), s.AlignSelf(s.Center)).Children(func() {
		ui.Text(host.Text().WelcomeTitle()).
			Style(s.FontSize(22), s.FontWeight(600), s.TextAlign(s.Center))
	})
}

// RowIdentity returns the stable string key of a row, as stored with a conversation's reading place.
func RowIdentity(row viewmodel.Row) string { return fmt.Sprint(rowKey(row)) }

// rowKey names a row by its place and what it shows, so a changed row is made anew.
func rowKey(row viewmodel.Row) any {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	mix := func(value uint64) {
		h ^= value
		h *= prime64
	}
	mixString := func(value string) {
		for i := 0; i < len(value); i++ {
			mix(uint64(value[i]))
		}
		mix(0)
	}
	mix(uint64(row.Kind))
	mix(uint64(row.Activity))
	mix(uint64(row.Gap * 100))
	mix(uint64(row.Spacer * 100))
	if row.Copy {
		mix(1)
	}
	if row.Footer {
		mix(2)
	}
	markdownRow := row.Kind == viewmodel.RowText ||
		row.Kind == viewmodel.RowMessage && row.Message != nil && row.Message.Role == viewmodel.RoleAssistant
	if row.Message != nil {
		mix(row.Message.ID)
		mixString(row.Message.Role)
		if !markdownRow || row.Snapshot {
			mixString(row.Message.Text)
		}
		mixString(row.Message.Err)
		if row.Message.Done {
			mix(3)
		}
	}
	for _, ref := range row.Parts {
		mix(uint64(ref.Index))
		part := ref.Part
		mixString(part.Type)
		mixString(part.Status)
		mixString(part.Tool)
		if !markdownRow || row.Snapshot {
			mixString(part.Text)
		}
		mixString(part.Input)
		mixString(part.Output)
		mixString(part.Diff)
		mixString(part.Error)
		mixString(part.OutputID)
		mix(uint64(part.StartedAt))
		mix(uint64(part.CompletedAt))
		if part.Truncated {
			mix(4)
		}
	}
	return fmt.Sprintf("%v:%x", row.Key, h)
}

// drawChatRow draws one projected row.
func drawChatRow(host ChatHost, convID uint64, row viewmodel.Row, list *ui.ListElement[viewmodel.Row, any]) {
	switch row.Kind {
	case viewmodel.RowCompaction:
		compactionRow(host, convID)
	case viewmodel.RowMessage:
		message(host, convID, row.Message, row.Copy, row.Footer, list)
	case viewmodel.RowError:
		messageError(host, row.Message)
	case viewmodel.RowText:
		messagePart(host, convID, row.Parts[0], row.Copy, row.Footer)
	case viewmodel.RowActivity:
		messageActivity(host, convID, row.Parts, row.Activity)
	}
}

// composer maps the conversation to the composer component.
func composer(host ChatHost, convID uint64, draft *ui.Signal[string]) {
	text := host.Text()
	rev := host.Revision()
	props := components.ComposerProps{
		Text:               draft,
		Placeholder:        text.ComposerPlaceholder(),
		QueuePlaceholder:   text.QueuePlaceholder(),
		ModelLabel:         func() string { rev.Get(); return host.ModelLabel(convID) },
		ModelProvider:      func() string { rev.Get(); return host.ModelProvider(convID) },
		ModelLive:          func() bool { rev.Get(); return host.HasModel(convID) },
		ModelAccessLabel:   text.ChooseModel(),
		Busy:               func() bool { rev.Get(); return host.Busy(convID) },
		SendLabel:          text.Send(),
		QueueLabel:         text.QueueLabel(),
		StopLabel:          text.Stop(),
		OnSend:             func(t string) bool { return host.Send(convID, t) },
		OnQueue:            func(t string) bool { return host.Queue(convID, t) },
		OnQueueFirst:       func(t string) bool { return host.QueueFirst(convID, t) },
		OnStop:             func() { host.Stop(convID) },
		OnModel:            func() { host.OpenModelPicker(convID) },
		OnChange:           func(t string) { host.SetDraft(convID, t); host.SaveDraft(convID) },
		MentionItems:       func() []string { rev.Get(); return host.MentionItems(convID) },
		MentionIndex:       func() int { return host.MentionIndex(convID) },
		OnMentionKey:       func(key ui.Key) bool { return host.MentionKey(convID, key) },
		OnMentionPick:      func(index int) { host.MentionPick(convID, index) },
		CommandItems:       func() []components.CommandSuggestion { rev.Get(); return host.CommandItems(convID) },
		CommandIndex:       func() int { return host.CommandIndex(convID) },
		OnCommandKey:       func(key ui.Key) bool { return host.CommandKey(convID, key) },
		OnCommandPick:      func(index int) { host.CommandPick(convID, index) },
		OnHistory:          func(up bool) (string, bool) { return host.HistoryMove(convID, up) },
		Attachments:        func() []string { rev.Get(); return host.AttachmentNames(convID) },
		ImageLabel:         text.ImageLabel(),
		AttachLabel:        text.Attach(),
		OnAttach:           func() { host.Attach(convID) },
		OnRemoveAttachment: func(index int) { host.RemoveAttachment(convID, index) },
		OnDropFiles:        func(files []string) { host.AttachPaths(convID, files) },
		OnPaste:            func() bool { return host.PasteAttachment(convID) },
	}
	if host.HasReasoning(convID) {
		props.ReasoningLabel = func() string { rev.Get(); return host.ReasoningLabel(convID) }
		props.ReasoningAccessLabel = text.ReasoningLevel()
		props.ReasoningMenu = host.ReasoningMenu(convID)
	}
	ui.Column().Style(s.Padding(8, 0, 12, 0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(chatDockWidth), s.AlignSelf(s.Center)).Children(func() {
			components.Composer(props)
		})
	})
}
