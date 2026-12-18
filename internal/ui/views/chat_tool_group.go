package views

import (
	"strconv"
	"strings"

	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// holdOnToggle keeps the pressed disclosure's place while it opens or shuts off the end of the timeline.
func holdOnToggle(host ChatHost, convID uint64, open *ui.Signal[bool]) {
	ui.Watch(open.Get, func(now, prev bool) {
		if now != prev {
			host.HoldTimeline(convID)
		}
	})
}

// activityGroupView draws a tool group whose label rolls and slides as calls come.
func activityGroupView(host ChatHost, convID uint64, identity, openKey string) {
	rev := host.TimelineRevision()
	open := host.OpenPart(openKey)
	model := func() viewmodel.LabelModel {
		rev.Get()
		row, ok := findRow(host, convID, rev, identity)
		if !ok {
			return viewmodel.LabelModel{}
		}
		return labelModelFor(row, host.Text())
	}
	liveRow := func() (viewmodel.Row, bool) {
		rev.Get()
		return findRow(host, convID, rev, identity)
	}
	holdOnToggle(host, convID, open)
	ui.Column().Key(identity).
		Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center), s.NoShrink(true), s.Gap(0)).
		Children(func() {
			disclosure := ui.CollapsibleBase(open)
			hovered := ui.NewSignal(false)
			row := activityRow(disclosure.Trigger, false).
				Style(s.Radius(6), s.Align(s.Center), s.Gap(8)).
				OnHover(hovered.Set)
			row.Label(func() string { return model().Text })
			row.Children(func() {
				words := ui.Row().
					Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(0), s.Overflow(s.Clip))
				size := words.Size()
				fitted := ui.NewMemoFunc(func() viewmodel.LabelModel {
					m := model()
					width := size.Get().Width
					if width <= 0 {
						width = ChatColumnWidth - 24
					}
					return fitLabel(m, width)
				}, labelModelEqual)
				words.Children(func() {
					ui.For(func() []string {
						cars := fitted.Get().Cars
						ids := make([]string, len(cars))
						for i, car := range cars {
							ids[i] = car.ID
						}
						return ids
					}, func(carID string) string { return carID }, func(carID string) {
						activityCar(fitted.Get, carID, fitted)
					})
					ui.Show(func() bool { return fitted.Get().More > 0 }, func() {
						ui.Row().
							Style(
								s.Gap(0), s.Align(s.Center), s.NoShrink(true),
								ui.Animate(&ui.Transition{Animation: slideAnimation, Position: true, ClipInset: true, Opacity: true}),
								s.Enter(s.Opacity(0), s.ClipInset(s.Inset{Right: 100, Percent: true})),
							).
							Children(func() {
								labelGap()
								ui.Text("·").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
								labelGap()
								ui.Text(func() string { return "+" + strconv.Itoa(fitted.Get().More) }).
									ContentTransition(ui.ContentTransition{Numeric: true, Animation: slideAnimation}).
									Style(s.FontSize(13), s.FontWeight(440), s.FontFeatures("\"tnum\""), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
							})
					})
				})
				ui.Dynamic(func() {
					if liveRow, ok := liveRow(); ok {
						toolGroupStatus(host, liveRow.Parts)
					}
				})
				toolArrow(open, hovered)
			})
			disclosure.Panel(func(panel ui.Element) {
				panel.Style(s.Width(s.Fill))
				ui.Dynamic(func() {
					if row, ok := liveRow(); ok {
						toolGroupDetails(host, convID, row.Parts)
					}
				})
			})
		})
}

// labelModelFor models a row's tool activity as ordered cars and clauses.
func labelModelFor(row viewmodel.Row, text locales.Messages) viewmodel.LabelModel {
	switch row.Activity {
	case viewmodel.ActivityRead:
		return viewmodel.LabelForReads(viewmodel.ToolFileNames(row.Parts), text)
	case viewmodel.ActivityFile:
		return viewmodel.LabelForFiles(viewmodel.ToolFileNames(row.Parts), text)
	default:
		return viewmodel.LabelForTools(row.Parts, text)
	}
}

// activityCar renders one train car of an activity label.
func activityCar(model func() viewmodel.LabelModel, carID string, fitted *ui.Memo[viewmodel.LabelModel]) {
	carOf := func() viewmodel.LabelCar {
		for _, car := range model().Cars {
			if car.ID == carID {
				return car
			}
		}
		return viewmodel.LabelCar{}
	}
	ui.Row().
		Key(carID).
		Style(
			s.Gap(0), s.Align(s.Center), s.NoShrink(true),
			ui.Animate(&ui.Transition{Animation: slideAnimation, Position: true, ClipInset: true, Opacity: true}),
			s.Enter(s.Opacity(0), s.ClipInset(s.Inset{Right: 100, Percent: true})),
		).
		Children(func() {
			if carOf().Verb != "" {
				ui.Text(func() string { return carOf().Verb + " " }).
					Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				ui.Show(func() bool { return len(carOf().Clauses) > 0 }, func() { labelGap() })
			}
			ui.For(func() []string {
				car := carOf()
				ids := make([]string, len(car.Clauses))
				for i, clause := range car.Clauses {
					ids[i] = clause.ID
				}
				return ids
			}, func(clauseID string) string { return clauseID }, func(clauseID string) {
				clauseOf := func() viewmodel.LabelClause {
					for _, clause := range carOf().Clauses {
						if clause.ID == clauseID {
							return clause
						}
					}
					return viewmodel.LabelClause{}
				}
				ui.Row().
					Key(clauseID).
					Style(
						s.Gap(0), s.Align(s.Center), s.NoShrink(true),
						ui.Animate(&ui.Transition{Animation: slideAnimation, Position: true, ClipInset: true, Opacity: true}),
						s.Enter(s.Opacity(0), s.ClipInset(s.Inset{Right: 100, Percent: true})),
					).
					Children(func() {
						ui.Show(func() bool { return labelClauseIndex(carOf(), clauseID) > 0 }, func() {
							ui.Text(", ").Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.Text), s.NoShrink(true))
						})
						clause := clauseOf()
						if clause.Count > 0 {
							ui.Text(func() string { return strconv.Itoa(clauseOf().Count) }).
								ContentTransition(ui.ContentTransition{Numeric: true, Animation: slideAnimation}).
								Style(s.FontSize(13), s.FontWeight(440), s.FontFeatures("\"tnum\""), s.TextColor(s.Palette.Text), s.NoShrink(true))
							labelGap()
							ui.Text(func() string { return clauseOf().Noun }).
								ContentTransition(ui.ContentTransition{Morph: true, Animation: slideAnimation}).
								Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.Text), s.NoShrink(true))
							return
						}
						ui.Text(func() string { return clauseOf().Text }).
							ContentTransition(ui.ContentTransition{Morph: true, Animation: slideAnimation}).
							Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.Text), s.NoShrink(true))
					})
			})
			ui.Show(func() bool {
				cars := fitted.Get().Cars
				return len(cars) > 1 && cars[len(cars)-1].ID != carID
			}, func() {
				ui.Row().
					Style(
						s.Gap(0), s.Align(s.Center),
						ui.Animate(&ui.Transition{Animation: fadeAnimation, Opacity: true}), s.Enter(s.Opacity(0)),
					).
					Children(func() {
						labelGap()
						ui.Text("·").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
						labelGap()
					})
			})
		})
}

// labelGap is the quiet room between a count and its noun, kept out of the text.
func labelGap() ui.Element {
	return ui.Box().Style(s.Width(4), s.Height(4)).AccessHidden(true)
}

// toolGroup draws thoughts and calls as one activity line; a lone question keeps its own row.
func toolGroup(host ChatHost, convID uint64, tools []viewmodel.PartRef) {
	if len(tools) == 0 {
		return
	}
	if len(tools) == 1 && tools[0].Part.Type == viewmodel.PartTool && tools[0].Part.Tool == "question" {
		tool := tools[0]
		toolRow(host, convID, tool.Message, tool.Part, tool.Index, false)
		return
	}
	activityGroup(host, convID, tools, viewmodel.ToolGroupLabel(tools, host.Text()))
}

// activityGroup draws a run of calls as one line with label, opening to the calls and thoughts it holds.
func activityGroup(host ChatHost, convID uint64, tools []viewmodel.PartRef, label string) {
	first := tools[0]
	key := viewmodel.ActivityKey(convID, first)
	open := host.OpenPart(key)
	holdOnToggle(host, convID, open)
	hovered := ui.NewSignal(false)

	ui.Column().Key(key).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(0)).Children(func() {
		disclosure := ui.CollapsibleBase(open)
		row := activityRow(disclosure.Trigger, false).
			Style(s.Radius(6), s.Align(s.Center), s.Gap(8)).
			OnHover(hovered.Set)
		row.Label(label)
		row.Children(func() {
			verb, detail, _ := strings.Cut(label, " ")
			ui.Spans(func() []ui.Span {
				spans := []ui.Span{{Text: verb, Style: s.TextColor(s.Palette.TextMuted)}}
				if detail != "" {
					spans = append(spans, ui.Span{Text: " " + detail, Style: s.TextColor(s.Palette.Text)})
				}
				return spans
			}).Style(s.FontSize(13), s.FontWeight(440), s.MaxLines(1), s.Grow(1))
			toolGroupStatus(host, tools)
			toolArrow(open, hovered)
		})
		disclosure.Panel(func(panel ui.Element) {
			panel.Style(s.Width(s.Fill))
			toolGroupDetails(host, convID, tools)
		})
	})
}

// readGroupLabel names the files a run of reads opened, and falls back to a count when there are many.
func readGroupLabel(host ChatHost, tools []viewmodel.PartRef) string {
	return viewmodel.ReadGroupLabel(viewmodel.ToolFileNames(tools), host.Text())
}

// fileGroupLabel names the files a run of changes touched, and falls back to a count when there are many.
func fileGroupLabel(host ChatHost, tools []viewmodel.PartRef) string {
	return viewmodel.FileGroupLabel(viewmodel.ToolFileNames(tools), host.Text())
}

// toolGroupDetails lists a group's calls and thoughts along the rail, each a row of its own.
func toolGroupDetails(host ChatHost, convID uint64, tools []viewmodel.PartRef) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(ChatRowPad, 0, 6, 0)).Children(func() {
		railColumn(func() {
			for i := 0; i < len(tools); {
				tool := tools[i]
				if tool.Part.Type == viewmodel.PartReasoning {
					reasoningRow(host, convID, tool.Message, tool.Part, tool.Index, true)
					i++
					continue
				}
				if tool.Part.Type == viewmodel.PartTool && isPlainRead(tool.Part) {
					j := i + 1
					for j < len(tools) && tools[j].Part.Type == viewmodel.PartTool && isPlainRead(tools[j].Part) {
						j++
					}
					readGroupLine(host, convID, tools[i:j], true)
					i = j
					continue
				}
				if tool.Part.Type == viewmodel.PartTool && isFileTool(tool.Part.Tool) {
					fileToolCards(host, convID, tool.Message, tool.Part, tool.Index, true)
					i++
					continue
				}
				toolRow(host, convID, tool.Message, tool.Part, tool.Index, true)
				i++
			}
		})
	})
}

// toolGroupStatus says whether a group is working, or failed, or was stopped or denied.
func toolGroupStatus(host ChatHost, tools []viewmodel.PartRef) {
	failed, canceled, denied := false, false, false
	streaming, running := false, false
	for _, tool := range tools {
		part := tool.Part
		if part.Type != viewmodel.PartTool {
			continue
		}
		switch part.Status {
		case viewmodel.PartStreaming:
			streaming = true
		case viewmodel.PartRunning:
			running = true
		case viewmodel.PartError:
			switch part.ErrorKind {
			case viewmodel.ErrorCanceled, viewmodel.ErrorDismissed:
				canceled = true
			case viewmodel.ErrorDenied:
				denied = true
			default:
				failed = true
			}
		}
	}
	text := host.Text()
	if failed {
		components.Badge(components.BadgeProps{Label: text.ToolFailed(), Tone: components.BadgeDanger})
		return
	}
	if canceled {
		components.Badge(components.BadgeProps{Label: text.ToolCanceled(), Tone: components.BadgeNeutral})
		return
	}
	if denied {
		components.Badge(components.BadgeProps{Label: text.ToolDenied(), Tone: components.BadgeNeutral})
		return
	}
	if streaming || running {
		ui.Spinner().Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
	}
}
