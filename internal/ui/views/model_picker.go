package views

import (
	"strings"

	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ModelOption is one choice of the conversation model.
type ModelOption struct {
	Ref   provider.Ref
	Label string
}

// ModelPickerProps is the model picker's state, choices and actions.
type ModelPickerProps struct {
	Rev      *ui.Signal[uint64]
	Open     *ui.Signal[bool]
	Query    *ui.Signal[string]
	Index    *ui.Signal[int]
	Text     locales.Messages
	Options  func() []ModelOption
	Ref      func() provider.Ref
	OnManage func()
	OnChoose func(provider.Ref)
}

// modelPickerEntry is one row of the model palette: a model, or the providers action.
type modelPickerEntry struct {
	option ModelOption
	manage bool
}

// ModelPickerDialog chooses the model for one conversation from a search palette.
func ModelPickerDialog(props ModelPickerProps) {
	close := func() { props.Open.Set(false) }
	ui.Watch(props.Query.Get, func(_, _ string) {
		props.Index.Set(0)
	})
	ui.Watch(func() int {
		return len(modelPickerEntries(props.Options(), props.Query.Get()))
	}, func(n, _ int) {
		if n == 0 {
			props.Index.Set(-1)
			return
		}
		if i := props.Index.Peek(); i < 0 {
			props.Index.Set(0)
		} else if i >= n {
			props.Index.Set(n - 1)
		}
	})
	ui.Dialog(props.Open, func(panel ui.Element) {
		c := ui.Current()
		panel.Style(
			s.Width(func() s.Length { return s.Px(min(float32(560), c.Size().Get().Width-32)) }),
			s.MaxHeight(func() s.Length { return s.Px(min(c.Size().Get().Height-96, 480)) }),
			s.Radius(12),
			s.Background(s.Palette.Background),
			s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 32, Color: s.RGBA(0, 0, 0, 0.22)}),
		).Role(ui.RoleDialog).Label(props.Text.ChooseModel())
		ui.Dynamic(func() {
			if len(props.Options()) == 0 {
				ui.Column().Style(s.Width(s.Fill), s.Height(160), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
					ui.Text(props.Text.NoModelsHint()).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
					ui.Button(props.Text.ManageProviders()).OnClick(func() {
						if props.OnManage != nil {
							props.OnManage()
						}
					})
				})
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(6, 6, 2, 6)).Children(func() {
				closeLabel := props.Text.CloseSearch()
				if props.Query.Peek() != "" {
					closeLabel = props.Text.ClearSearch()
				}
				components.SearchField(components.SearchFieldProps{
					Text:        props.Query,
					Placeholder: props.Text.SearchModels(),
					Label:       props.Text.SearchModels(),
					CloseLabel:  closeLabel,
					Height:      28,
					OnKey:       modelPickerKey(props),
					OnClose: func() {
						if props.Query.Peek() != "" {
							props.Query.Set("")
							return
						}
						close()
					},
				})
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			ui.Column().Style(s.Width(s.Fill), s.Padding(6)).Children(func() {
				ui.Show(
					func() bool {
						return len(modelPickerEntries(props.Options(), props.Query.Get())) == 0
					},
					func() {
						ui.Column().Style(s.Width(s.Fill), s.Height(120), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Text(props.Text.NoMatchingModels()).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
						})
					},
				)
				list := ui.List(
					func() []modelPickerEntry {
						props.Rev.Get()
						return modelPickerEntries(props.Options(), props.Query.Get())
					},
					func(entry modelPickerEntry) string {
						if entry.manage {
							return "manage"
						}
						return entry.option.Ref.Provider + "/" + entry.option.Ref.Model
					},
					func(entry modelPickerEntry, _ ui.ListRow) {
						modelPickerRow(props, entry)
					},
				).Style(
					s.Width(s.Fill),
					s.MaxHeight(func() s.Length { return s.Px(min(c.Size().Get().Height-96, 480) - 49) }),
					s.Gap(2),
				)
				ui.Watch(props.Index.Get, func(i, _ int) {
					if i >= 0 {
						list.ScrollTo(i, s.Center)
					}
				})
			})
		})
	})
}

// modelPickerKey moves the choice with the arrows and chooses on Enter.
func modelPickerKey(props ModelPickerProps) func(ui.TextKey) bool {
	return func(k ui.TextKey) bool {
		found := modelPickerEntries(props.Options(), props.Query.Peek())
		switch k.Key {
		case ui.KeyDown:
			if len(found) > 0 {
				props.Index.Set(min(props.Index.Peek()+1, len(found)-1))
			}
			return true
		case ui.KeyUp:
			if len(found) > 0 {
				props.Index.Set(max(props.Index.Peek()-1, 0))
			}
			return true
		case ui.KeyEnter:
			if i := props.Index.Peek(); i >= 0 && i < len(found) {
				if found[i].manage {
					if props.OnManage != nil {
						props.OnManage()
					}
				} else if props.OnChoose != nil {
					props.OnChoose(found[i].option.Ref)
				}
			}
			return true
		}
		return false
	}
}

// modelPickerRow draws one model, or the providers action, as a palette row.
func modelPickerRow(props ModelPickerProps, entry modelPickerEntry) {
	label := entry.option.Label
	if entry.manage {
		label = props.Text.ManageProviders()
	}
	row := ui.ButtonBase().
		Style(
			s.Width(s.Fill), s.Height(32), s.Justify(s.Start), s.Padding(0, 10), s.Radius(6),
			s.Dynamic(func() s.Attr {
				if entryKey(entry) == currentModelKey(props) {
					return s.Background(s.Palette.Text.Alpha(0.08))
				}
				return s.Attr{}
			}),
			s.Hover(s.Background(s.Palette.Text.Alpha(0.05))),
		).
		KeepFocus().
		Label(label)
	row.OnClick(func() {
		if entry.manage {
			if props.OnManage != nil {
				props.OnManage()
			}
			return
		}
		if props.OnChoose != nil {
			props.OnChoose(entry.option.Ref)
		}
	})
	row.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ink := s.Palette.Text
			if entry.manage {
				ink = s.Palette.TextMuted
			}
			ui.Text(label).Style(s.FontSize(13), s.TextColor(ink), s.MaxLines(1), s.Grow(1))
			if !entry.manage && entry.option.Ref == props.Ref() {
				check := ui.Box().Style(s.Width(16), s.Height(16)).AccessHidden(true)
				check.Draw(func(p *ui.Painter, r ui.Rect) {
					drawModelCheck(p, r, s.Palette.Accent)
				})
			}
		})
	})
}

// entryKey names a picker entry.
func entryKey(entry modelPickerEntry) string {
	if entry.manage {
		return "manage"
	}
	return entry.option.Ref.Provider + "/" + entry.option.Ref.Model
}

// currentModelKey returns the key at the chosen index.
func currentModelKey(props ModelPickerProps) string {
	found := modelPickerEntries(props.Options(), props.Query.Get())
	i := props.Index.Get()
	if i >= 0 && i < len(found) {
		return entryKey(found[i])
	}
	return ""
}

// modelPickerEntries filters the models and adds the providers action while the search is empty.
func modelPickerEntries(options []ModelOption, query string) []modelPickerEntry {
	found := filterModelOptions(options, query)
	entries := make([]modelPickerEntry, len(found), len(found)+1)
	for i, option := range found {
		entries[i] = modelPickerEntry{option: option}
	}
	if strings.TrimSpace(query) == "" {
		entries = append(entries, modelPickerEntry{manage: true})
	}
	return entries
}

// drawModelCheck draws a check mark for the chosen model.
func drawModelCheck(p *ui.Painter, r ui.Rect, ink s.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.StrokePolyline([][2]float32{{cx - 4, cy}, {cx - 1, cy + 3}, {cx + 4, cy - 3}}, 1.5, ink)
}

// filterModelOptions returns the choices whose label, provider or model contains query, ignoring case.
func filterModelOptions(options []ModelOption, query string) []ModelOption {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return options
	}
	out := make([]ModelOption, 0, len(options))
	for _, option := range options {
		haystack := option.Label + " " + option.Ref.Provider + " " + option.Ref.Model
		if strings.Contains(strings.ToLower(haystack), query) {
			out = append(out, option)
		}
	}
	return out
}
