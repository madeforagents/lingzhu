package views

import (
	"fmt"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/workspace/job"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// ChatHost is the app state and actions the chat timeline draws from.
type ChatHost interface {
	Revision() *ui.Signal[uint64]
	Text() locales.Messages
	Title(*agent.Conversation) string
	Rows(*agent.Conversation) []viewmodel.Row
	TurnView(*agent.Conversation) viewmodel.TurnView
	CostLabel(*agent.Conversation) string
	ContextTokens(*agent.Conversation) int
	Summary(*agent.Conversation) string
	Empty(*agent.Conversation) bool
	Draft(uint64) *ui.Signal[string]
	SetDraft(*agent.Conversation, string)
	Markdown() *markdown.Options
	SetList(*ui.ListElement[viewmodel.Row, any])
	OpenPart(string) *ui.Signal[bool]
	ScrollState(string) *ui.ScrollState
	Copier(string, string) components.CopyProps
	CopierFunc(string, func() string) components.CopyProps
	CopierOutput(string, string) components.CopyProps
	OutputText(string) string
	RevealCall(*agent.Conversation, string) (int, bool)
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
	BackgroundOpen(uint64) *ui.Signal[bool]
	BackgroundJobs(*agent.Conversation) []job.Record
	StopBackground(string)
	ForkMessage(*agent.Conversation, uint64)
	MentionItems(*agent.Conversation) []string
	MentionIndex(*agent.Conversation) int
	MentionKey(*agent.Conversation, ui.Key) bool
	MentionPick(*agent.Conversation, int)
	CommandItems(*agent.Conversation) []components.CommandSuggestion
	CommandIndex(*agent.Conversation) int
	CommandKey(*agent.Conversation, ui.Key) bool
	CommandPick(*agent.Conversation, int)
	HistoryMove(*agent.Conversation, bool) (string, bool)
	UndoFrom(*agent.Conversation, uint64)
	AttachmentNames(*agent.Conversation) []string
	Attach(*agent.Conversation)
	AttachPaths(*agent.Conversation, []string)
	RemoveAttachment(*agent.Conversation, int)
	PasteAttachment(*agent.Conversation) bool
}

// Chat draws the chosen conversation, its messages, and the composer.
func Chat(host ChatHost, conv *agent.Conversation) {
	if conv == nil {
		emptyChat(host)
		return
	}
	rev := host.Revision()
	draft := host.Draft(conv.ID)
	chatCard(func() {
		chatHeader(host, conv)
		ui.Show(
			func() bool {
				rev.Get()
				return host.Empty(conv)
			},
			func() { draftPane(host, conv, draft) },
			func() { conversationPane(host, conv, draft) },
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
func chatHeader(host ChatHost, conv *agent.Conversation) {
	rev := host.Revision()
	ui.Row().
		Style(
			s.Height(48), s.Padding(0, 20), s.Gap(8), s.Align(s.Center),
			s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0),
		).
		Children(func() {
			ui.Text(func() string {
				rev.Get()
				return host.Title(conv)
			}).Style(s.FontSize(13), s.FontWeight(530), s.MaxLines(1), s.Grow(1), s.Shrink(1))
			ui.Dynamic(func() {
				rev.Get()
				if label := host.CostLabel(conv); label != "" {
					ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
				}
				openApp := host.OpenApp(conv)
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
func draftPane(host ChatHost, conv *agent.Conversation, draft *ui.Signal[string]) {
	rev := host.Revision()
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(chatGapInline)).Children(func() {
			welcome(host)
			DraftWorkspace(WorkspaceProps{
				Text:        host.Text(),
				Label:       func() string { rev.Get(); return host.WorkspaceLabel(conv) },
				AccessLabel: host.Text().ChooseWorkspace(),
				Menu:        host.WorkspaceMenu(conv),
			})
			composer(host, conv, draft)
		})
	})
}

// conversationPane draws the message list and the composer under it.
func conversationPane(host ChatHost, conv *agent.Conversation, draft *ui.Signal[string]) {
	rev := host.Revision()
	rows := ui.NewMemoFunc(func() []viewmodel.Row {
		rev.Get()
		rows := host.Rows(conv)
		if host.TurnView(conv).Live && (len(rows) == 0 || rows[len(rows)-1].Kind != viewmodel.RowActivity) {
			rows = append(rows, viewmodel.Row{Key: "reserve", Spacer: chatActivityHeight})
		}
		return rows
	}, nil)
	ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
		ui.Box().Style(s.Grow(1)).Children(func() {
			var list *ui.ListElement[viewmodel.Row, any]
			list = ui.List(rows, func(row viewmodel.Row) any { return rowKey(row) }, func(row viewmodel.Row, _ ui.ListRow) {
				if row.Spacer > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(row.Spacer))
					return
				}
				column := ui.Column().Style(s.Width(s.Fill))
				if row.Gap > 0 {
					column.Style(s.Padding(0, 0, row.Gap, 0))
				}
				column.Children(func() { drawChatRow(host, conv, row, list) })
			}).
				FollowEnd().
				FollowAnimation(ui.Smooth).
				Style(s.Grow(1), s.Padding(chatListPadTop, chatGutter, chatListPadBottom, chatGutter), s.Gap(0))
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
		})
		ui.Dynamic(func() {
			rev.Get()
			statusLane(host, conv)
		})
		ui.Column().
			Style(s.Width(s.Fill), s.Padding(0, chatDockGutter)).
			Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(chatDockWidth), s.AlignSelf(s.Center)).Children(func() {
					backgroundTasks(host, conv)
					queuedPrompts(host, conv)
					composer(host, conv, draft)
				})
			})
	})
}

// backgroundTasks floats one chip above the composer naming the running commands.
func backgroundTasks(host ChatHost, conv *agent.Conversation) {
	BackgroundTasks(BackgroundProps{
		Open: host.BackgroundOpen(conv.ID),
		Text: host.Text(),
		Jobs: func() []job.Record {
			host.Revision().Get()
			return host.BackgroundJobs(conv)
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

// statusLane draws the reply's status below the timeline.
func statusLane(host ChatHost, conv *agent.Conversation) {
	turn := host.TurnView(conv)
	label := turn.Status(host.Text())
	lane := ui.Column().
		Style(
			s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center),
			s.Height(ChatLane), s.Padding(chatLanePad, 0, 0, 0),
		)
	if label == "" {
		return
	}
	lane.Role(ui.RoleStatus).Label(label)
	lane.Children(func() {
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
		row.Kind == viewmodel.RowMessage && row.Message != nil && row.Message.Role == agent.RoleAssistant
	if row.Message != nil {
		mix(row.Message.ID)
		mix(uint64(row.Message.Role))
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
func drawChatRow(host ChatHost, conv *agent.Conversation, row viewmodel.Row, list *ui.ListElement[viewmodel.Row, any]) {
	switch row.Kind {
	case viewmodel.RowCompaction:
		compactionRow(host, conv)
	case viewmodel.RowMessage:
		message(host, conv, row.Message, row.Copy, row.Footer, list)
	case viewmodel.RowError:
		messageError(host, row.Message)
	case viewmodel.RowText:
		messagePart(host, conv, row.Parts[0], row.Copy, row.Footer)
	case viewmodel.RowActivity:
		messageActivity(host, conv, row.Parts, row.Activity)
	}
}

// composer maps the conversation to the composer component.
func composer(host ChatHost, conv *agent.Conversation, draft *ui.Signal[string]) {
	text := host.Text()
	rev := host.Revision()
	props := components.ComposerProps{
		Text:               draft,
		Placeholder:        text.ComposerPlaceholder(),
		QueuePlaceholder:   text.QueuePlaceholder(),
		ModelLabel:         func() string { rev.Get(); return host.ModelLabel(conv) },
		ModelLive:          func() bool { rev.Get(); return host.HasModel(conv) },
		ModelAccessLabel:   text.ChooseModel(),
		Busy:               func() bool { rev.Get(); return conv.Busy() },
		SendLabel:          text.Send(),
		QueueLabel:         text.QueueLabel(),
		StopLabel:          text.Stop(),
		OnSend:             func(t string) bool { return host.Send(conv, t) },
		OnQueue:            func(t string) bool { return host.Queue(conv, t) },
		OnStop:             func() { host.Stop(conv) },
		OnModel:            func() { host.OpenModelPicker(conv) },
		OnChange:           func(t string) { host.SetDraft(conv, t); host.SaveDraft(conv) },
		MentionItems:       func() []string { rev.Get(); return host.MentionItems(conv) },
		MentionIndex:       func() int { return host.MentionIndex(conv) },
		OnMentionKey:       func(key ui.Key) bool { return host.MentionKey(conv, key) },
		OnMentionPick:      func(index int) { host.MentionPick(conv, index) },
		CommandItems:       func() []components.CommandSuggestion { rev.Get(); return host.CommandItems(conv) },
		CommandIndex:       func() int { return host.CommandIndex(conv) },
		OnCommandKey:       func(key ui.Key) bool { return host.CommandKey(conv, key) },
		OnCommandPick:      func(index int) { host.CommandPick(conv, index) },
		OnHistory:          func(up bool) (string, bool) { return host.HistoryMove(conv, up) },
		Attachments:        func() []string { rev.Get(); return host.AttachmentNames(conv) },
		AttachLabel:        text.Attach(),
		OnAttach:           func() { host.Attach(conv) },
		OnRemoveAttachment: func(index int) { host.RemoveAttachment(conv, index) },
		OnDropFiles:        func(files []string) { host.AttachPaths(conv, files) },
		OnPaste:            func() bool { return host.PasteAttachment(conv) },
	}
	if host.HasReasoning(conv) {
		props.ReasoningLabel = func() string { rev.Get(); return host.ReasoningLabel(conv) }
		props.ReasoningAccessLabel = text.ReasoningLevel()
		props.ReasoningMenu = host.ReasoningMenu(conv)
	}
	ui.Column().Style(s.Padding(8, 0, 12, 0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(chatDockWidth), s.AlignSelf(s.Center)).Children(func() {
			components.Composer(props)
		})
	})
}
