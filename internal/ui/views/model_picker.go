package views

import (
	"strings"

	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	"github.com/egoist/mygo/ui"
)

// ModelOption is one choice of the conversation model.
type ModelOption struct {
	Ref   provider.Ref
	Label string
}

// ModelPickerProps is the model picker's state, choices and actions.
type ModelPickerProps struct {
	Open     *bool
	Query    *string
	Seen     *string
	Index    *int
	Moved    *bool
	List     *ui.ListState
	Text     locales.Messages
	Options  []ModelOption
	Ref      *provider.Ref
	OnManage func()
	OnChoose func(provider.Ref)
}

// modelPickerEntry is one row of the model palette: a model, or the providers action.
type modelPickerEntry struct {
	option ModelOption
	manage bool
}

// ModelPickerDialog chooses the model for one conversation from a search palette.
func ModelPickerDialog(c *ui.Context, props ModelPickerProps) {
	if !*props.Open {
		return
	}
	t := c.Theme()
	close := func() { *props.Open = false }
	entries := func() []modelPickerEntry {
		return modelPickerEntries(props.Options, *props.Query)
	}
	key := func(k ui.TextKey) bool {
		found := entries()
		switch k.Key {
		case ui.KeyDown:
			if len(found) > 0 {
				*props.Index = min(*props.Index+1, len(found)-1)
				*props.Moved = true
			}
			return true
		case ui.KeyUp:
			if len(found) > 0 {
				*props.Index = max(*props.Index-1, 0)
				*props.Moved = true
			}
			return true
		case ui.KeyEnter:
			if *props.Index >= 0 && *props.Index < len(found) {
				if found[*props.Index].manage {
					if props.OnManage != nil {
						props.OnManage()
					}
				} else if props.OnChoose != nil {
					props.OnChoose(found[*props.Index].option.Ref)
				}
			}
			return true
		}
		return false
	}
	w, h := c.Size()
	panelWidth := min(float32(560), w-32)
	panelHeight := min(h-96, float32(480))
	listHeight := min(panelHeight-49, float32(400))
	ui.Overlay(c, func() {
		back := ui.Box(c).
			Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Background(ui.RGBA(0, 0, 0, 0.4)).
			Modal()
		back.Children(func() {
			ui.Column(c).
				FillWidth().
				Height(h).
				Center().
				Children(func() {
					panel := ui.Column(c).
						Width(panelWidth).
						MaxHeight(panelHeight).
						Radius(12).
						Background(t.Background).
						Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.22)).
						Role(ui.RoleDialog).
						Label(props.Text.ChooseModel())
					panel.Children(func() {
						if len(props.Options) == 0 {
							ui.Column(c).FillWidth().Height(160).Center().Gap(10).Children(func() {
								ui.Text(c, props.Text.NoModelsHint()).
									FontSize(13).
									TextColor(t.TextMuted)
								if ui.Button(c, props.Text.ManageProviders()).Clicked() && props.OnManage != nil {
									props.OnManage()
								}
							})
							return
						}
						ui.Column(c).FillWidth().Padding(6, 6, 2, 6).Children(func() {
							closeLabel := props.Text.CloseSearch()
							if *props.Query != "" {
								closeLabel = props.Text.ClearSearch()
							}
							components.SearchField(c, components.SearchFieldProps{
								Text:        props.Query,
								Placeholder: props.Text.SearchModels(),
								Label:       props.Text.SearchModels(),
								CloseLabel:  closeLabel,
								Height:      28,
								OnKey:       key,
								OnClose: func() {
									if *props.Query != "" {
										*props.Query = ""
										return
									}
									close()
								},
							})
						})
						ui.Box(c).FillWidth().Height(1).Background(t.Border)
						ui.Column(c).FillWidth().Padding(6).Children(func() {
							if *props.Query != *props.Seen {
								*props.Seen = *props.Query
								*props.Index = 0
								*props.Moved = false
								*props.List = ui.ListState{}
							}
							found := entries()
							if len(found) == 0 {
								*props.Index = -1
							} else if *props.Index < 0 {
								*props.Index = 0
							} else if *props.Index >= len(found) {
								*props.Index = len(found) - 1
							}
							if *props.Moved && *props.Index >= 0 {
								props.List.ScrollTo(*props.Index, ui.Center)
								*props.Moved = false
							}
							if len(found) == 0 {
								ui.Column(c).FillWidth().Height(120).Center().Children(func() {
									ui.Text(c, props.Text.NoMatchingModels()).
										FontSize(13).
										TextColor(t.TextMuted)
								})
								return
							}
							props.List.Key = func(i int) any {
								if found[i].manage {
									return "manage"
								}
								return found[i].option.Ref
							}
							ui.List(c, props.List, len(found), func(i int) {
								modelPickerRow(c, props, found[i], i)
							}).
								FillWidth().
								MaxHeight(listHeight).
								Gap(2)
						})
					})
					if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
						close()
					}
				})
		})
	})
}

// modelPickerRow draws one model, or the providers action, as a palette row.
func modelPickerRow(c *ui.Context, props ModelPickerProps, entry modelPickerEntry, i int) {
	t := c.Theme()
	label := entry.option.Label
	if entry.manage {
		label = props.Text.ManageProviders()
	}
	row := ui.ButtonBase(c).
		FillWidth().
		Height(32).
		KeepFocus().
		Justify(ui.Start).
		Padding(0, 10).
		Radius(6).
		Label(label)
	overlay := float32(0.06)
	if t.Dark {
		overlay = 0.10
	}
	if i == *props.Index {
		row.Background(t.Text.Alpha(overlay))
	} else if row.Hovered() {
		row.Background(t.Text.Alpha(overlay / 2))
	}
	row.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ink := t.Text
			if entry.manage && i != *props.Index && !row.Hovered() {
				ink = t.TextMuted
			}
			ui.Text(c, label).
				FontSize(13).
				TextColor(ink).
				MaxLines(1).
				Grow(1)
			if !entry.manage && entry.option.Ref == *props.Ref {
				check := ui.Box(c).Size(16, 16).AccessHidden(true)
				check.Draw(func(p *ui.Painter, r ui.Rect) {
					drawModelCheck(p, r, t.Accent)
				})
			}
		})
	})
	if row.Clicked() {
		if entry.manage {
			if props.OnManage != nil {
				props.OnManage()
			}
		} else if props.OnChoose != nil {
			props.OnChoose(entry.option.Ref)
		}
	}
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
func drawModelCheck(p *ui.Painter, r ui.Rect, ink ui.Color) {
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
