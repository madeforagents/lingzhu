package views

import (
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// toolDetails hangs a call's output or error under its row, along a quiet rail.
func toolDetails(host ChatHost, part *viewmodel.Part, key string, nested bool) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(detailsTopPadding(nested), 0, 6, 0)).Children(func() {
		railColumn(func() {
			switch {
			case part.Error != "":
				toolError(part)
			case part.Tool == "shell" || part.Tool == "bash":
				shellConsole(host, part, key)
			case part.Tool == "websearch" && len(viewmodel.WebLinks(part.Output)) > 0:
				websearchOutput(host, part, key)
			case part.Output != "":
				toolOutput(host, part, key)
			}
		})
	})
}

// websearchOutput lists the unique links a web search returned.
func websearchOutput(host ChatHost, part *viewmodel.Part, key string) {
	links := viewmodel.WebLinks(part.Output)
	if len(links) == 0 {
		toolOutput(host, part, key)
		return
	}
	const maxLinks = 10
	more := host.OpenPart(key + ":more")
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.For(func() []string {
			if more.Get() || len(links) <= maxLinks {
				return links
			}
			return links[:maxLinks]
		}, func(link string) string { return link }, func(link string) {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
				ui.Link(link, link).
					Style(s.FontSize(13), s.FontWeight(440), s.MaxLines(1), s.MinWidth(0), s.Shrink(1))
			})
		})
		ui.Show(func() bool { return !more.Get() && len(links) > maxLinks }, func() {
			label := host.Text().MoreCount(len(links) - maxLinks)
			button := ui.ButtonBase().
				Style(s.Height(24), s.Align(s.Center), s.NoShrink(true), s.Radius(4), s.Hover(s.Background(components.OverlayHover()))).
				Label(label)
			button.OnClick(func() { more.Set(true) })
			button.Children(func() {
				ui.Text(label).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}
