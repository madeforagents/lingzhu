package views

import (
	"math"
	"strings"

	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// shellConsoleMaxHeight bounds the command and output console's total height.
const shellConsoleMaxHeight float32 = 240

// shellConsole draws a shell call as OpenCode's console card: the command over its output, copy controls on hover, scrolling together.
func shellConsole(host ChatHost, part *viewmodel.Part, key string) {
	command := strings.TrimRight(toolCommand(part), "\n")
	output := viewmodel.CleanTerminalText(part.Output)
	if viewmodel.ShellLargeOutput(output) {
		shellLargeCard(host, part, key, output)
		return
	}
	hovered := ui.NewSignal(false)
	card := ui.Column().
		Style(
			s.Width(s.Fill), s.NoShrink(true), s.Radius(6), s.Overflow(s.Clip),
			s.Background(components.PanelColor()), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		).
		OnHover(hovered.Set)
	card.Children(func() {
		scroll := host.ScrollState(key)
		if part.Status == viewmodel.PartRunning || part.Status == viewmodel.PartStreaming {
			ui.Effect(func() {
				y, maxY := scroll.Y(), scroll.MaxY()
				if maxY == 0 || y >= maxY-4 {
					scroll.ScrollTo(0, math.MaxFloat32)
				}
			})
		}
		ui.ScrollView().TrackScroll(scroll).Style(s.Width(s.Fill), s.MaxHeight(shellConsoleMaxHeight)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
				if command != "" {
					consoleSection(hovered, s.Transparent, s.Palette.Text, command, host.Copier("command:"+key, command), false)
				}
				if output != "" {
					copier := host.Copier("output:"+key, output)
					if part.OutputID != "" {
						copier = host.CopierOutput("output:"+key, part.OutputID)
					}
					consoleSection(hovered, components.LayerColor()(), s.Palette.TextMuted, output, copier, command != "")
				}
			})
		})
		if part.OutputID != "" {
			ui.Box().Style(s.Width(s.Fill), s.Padding(0, 12, 8, 12)).Children(func() {
				ui.Text(host.Text().ToolOutputKept()).
					Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(2)).
					Selectable()
			})
		}
	})
}

// consoleSection draws one console section with a copy button that fades in on hover.
func consoleSection(hovered *ui.Signal[bool], bg s.Color, ink s.Color, body string, copier components.CopyProps, rule bool) {
	ui.Column().Style(s.Width(s.Fill), s.Background(bg)).Children(func() {
		if rule {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Padding(10, 12, 10, 8), s.Gap(6)).Children(func() {
			ui.Text(body).
				Style(
					s.Font("monospace"), s.FontSize(13), s.LineHeight(1.55),
					s.TextColor(ink), s.Grow(1), s.MinWidth(0), s.BreakAll(true),
				).
				Selectable()
			ui.Box().
				Style(
					s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					ui.Animate(&ui.Transition{Animation: fadeAnimation, Opacity: true}),
					s.Opacity(func() float32 {
						if hovered.Get() {
							return 1
						}
						return 0
					}),
				).
				IgnoreInput(func() bool { return !hovered.Get() }).
				Children(func() {
					components.CopyButton(copier)
				})
		})
	})
}

// shellLargeCard summarizes a shell output too large to show inline.
func shellLargeCard(host ChatHost, part *viewmodel.Part, key string, output string) {
	text := host.Text()
	copier := host.Copier("output:"+key, output)
	if part.OutputID != "" {
		copier = host.CopierOutput("output:"+key, part.OutputID)
	}
	ui.Column().
		Style(
			s.Width(s.Fill), s.NoShrink(true), s.Padding(10, 12), s.Gap(8), s.Radius(6),
			s.Background(components.PanelColor()), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(text.ToolOutputTooLarge(viewmodel.ByteSize(len(part.Output)))).
					Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0))
				components.CopyButton(copier)
			})
			if excerpt := toolOutputExcerpt(output, 4); excerpt != "" {
				ui.Text(excerpt).
					Style(s.Font("monospace"), s.FontSize(13), s.LineHeight(1.55), s.TextColor(s.Palette.TextMuted), s.MaxLines(12)).
					Selectable()
			}
			if part.OutputID != "" {
				ui.Text(text.ToolOutputKept()).
					Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(2)).
					Selectable()
			}
		})
}

// toolOutputExcerpt keeps the first and last lines of a large output.
func toolOutputExcerpt(output string, edge int) string {
	lines := strings.Split(output, "\n")
	if len(lines) <= edge*2 {
		return output
	}
	head := strings.Join(lines[:edge], "\n")
	tail := strings.Join(lines[len(lines)-edge:], "\n")
	return head + "\n…\n" + tail
}
