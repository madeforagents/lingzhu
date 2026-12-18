package views

import (
	"fmt"
	"strings"

	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// readLineItem is one file in a merged plain-read line.
type readLineItem struct {
	name string
	args []string
}

// isPlainRead reports whether a read call shares a line with other plain reads.
func isPlainRead(part *viewmodel.Part) bool {
	if part == nil || part.Type != viewmodel.PartTool || part.Tool != "read" {
		return false
	}
	if part.Status == viewmodel.PartError || part.Error != "" {
		return false
	}
	if len(part.Loaded) > 0 || part.Image != "" || len(part.Images) > 0 {
		return false
	}
	path := viewmodel.InputValue(part.Input, "path")
	return path != "" && !viewmodel.IsImagePath(path)
}

// readLineItems reads each plain read's file name and offset/limit arguments.
func readLineItems(host ChatHost, convID uint64, parts []viewmodel.PartRef) []readLineItem {
	root := host.WorkspacePath(convID)
	text := host.Text()
	var items []readLineItem
	for _, ref := range parts {
		meta := viewmodel.ToolMetaForRoot("read", ref.Part.Input, ref.Part.Output, root, text)
		if meta.Summary == "" {
			continue
		}
		items = append(items, readLineItem{name: meta.Summary, args: meta.Args})
	}
	return items
}

// readLineSpans styles a merged read list with muted arguments.
func readLineSpans(items []readLineItem) []ui.Span {
	var spans []ui.Span
	for i, item := range items {
		if i > 0 {
			spans = append(spans, ui.Span{Text: ", ", Style: s.TextColor(s.Palette.Text)})
		}
		spans = append(spans, ui.Span{Text: item.name, Style: s.TextColor(s.Palette.Text)})
		for _, arg := range item.args {
			spans = append(spans, ui.Span{Text: "  " + arg, Style: s.TextColor(s.Palette.TextMuted)})
		}
	}
	return spans
}

// readLineWidth measures a merged read list in the row's type.
func readLineWidth(items []readLineItem) float32 {
	var width float32
	for i, item := range items {
		if i > 0 {
			width += labelTextWidth(", ", labelFont)
		}
		width += labelTextWidth(item.name, labelFont)
		for _, arg := range item.args {
			width += labelTextWidth("  "+arg, labelFont)
		}
	}
	return width
}

// readLineA11y names a merged read line for assistive technology.
func readLineA11y(label string, items []readLineItem) string {
	var b strings.Builder
	b.WriteString(label)
	for i, item := range items {
		if i > 0 {
			b.WriteString(", ")
		} else {
			b.WriteString(" ")
		}
		b.WriteString(item.name)
		for _, arg := range item.args {
			b.WriteString(" ")
			b.WriteString(arg)
		}
	}
	return b.String()
}

// readGroupLine draws plain reads on one line: "Read a.ts offset=11, b.ts", wrapping when pressed if long.
func readGroupLine(host ChatHost, convID uint64, parts []viewmodel.PartRef, nested bool) {
	if len(parts) == 0 {
		return
	}
	text := host.Text()
	items := readLineItems(host, convID, parts)
	title := text.ToolRead()
	pending := false
	for _, ref := range parts {
		if ref.Part.Status == viewmodel.PartRunning || ref.Part.Status == viewmodel.PartStreaming {
			pending = true
		}
	}
	first := parts[0]
	key := fmt.Sprintf("%d:read:%d:%d", convID, first.Message.ID, first.Index)
	open := host.OpenPart(key)
	hovered := ui.NewSignal(false)
	ui.Column().Key(key).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(0)).Children(func() {
		disclosure := ui.CollapsibleBase(open)
		row := disclosure.Trigger.
			Style(s.Width(s.Fill), s.MinHeight(28), s.Padding(ChatRowPad, 0), s.Gap(8), s.Align(s.Center)).
			OnHover(hovered.Set)
		if !nested {
			row.Style(s.Margin(chatRowInset, 0))
		}
		row.Label(readLineA11y(title, items))
		row.Children(func() {
			if pending {
				components.Shimmer(components.ShimmerProps{
					Text:       title,
					Base:       s.Palette.TextMuted,
					Peak:       s.Palette.Text,
					FontSize:   13,
					FontWeight: 440,
				}).Style(s.FontSize(13), s.FontWeight(440), s.NoShrink(true))
			} else {
				ui.Text(title).
					Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			}
			listWrap := ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Shrink(1))
			size := listWrap.Size()
			long := ui.NewMemo(func() bool {
				avail := size.Get().Width
				if avail <= 0 {
					avail = ChatColumnWidth - 80
				}
				return readLineWidth(items) > avail
			})
			listWrap.Children(func() {
				ui.Spans(func() []ui.Span { return readLineSpans(items) }).
					Style(
						s.FontSize(13), s.FontWeight(440),
						s.MaxLines(func() int {
							if long.Get() && open.Get() {
								return 0
							}
							return 1
						}),
						s.Grow(1), s.MinWidth(0),
					)
			})
			ui.Show(func() bool { return long.Get() }, func() {
				toolArrow(open, hovered)
			})
			toolDuration(host, first.Part)
		})
	})
}

// readRow draws a separate read-activity row, merging plain reads into one line.
func readRow(host ChatHost, convID uint64, identity string) {
	rev := host.TimelineRevision()
	ui.Column().
		Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center), s.NoShrink(true), s.Gap(0)).
		Children(func() {
			ui.Dynamic(func() {
				rev.Get()
				row, ok := findRow(host, convID, rev, identity)
				if !ok {
					return
				}
				readRowParts(host, convID, row.Parts)
			})
		})
}

// readRowParts draws a read run's parts, grouping consecutive plain reads.
func readRowParts(host ChatHost, convID uint64, parts []viewmodel.PartRef) {
	for i := 0; i < len(parts); {
		part := parts[i]
		if part.Part.Type == viewmodel.PartReasoning {
			reasoningRow(host, convID, part.Message, part.Part, part.Index, false)
			i++
			continue
		}
		if isPlainRead(part.Part) {
			j := i + 1
			for j < len(parts) && parts[j].Part.Type == viewmodel.PartTool && isPlainRead(parts[j].Part) {
				j++
			}
			readGroupLine(host, convID, parts[i:j], false)
			i = j
			continue
		}
		toolRow(host, convID, part.Message, part.Part, part.Index, false)
		i++
	}
}
