package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A navigation row reports its click, and its label names it.
func TestNavRow(t *testing.T) {
	clicked := false
	tt := ui.NewTester(func(c *ui.Context) {
		NavRow(c, NavRowProps{
			Label:   "New chat",
			Icon:    NavIconPlus,
			Primary: true,
			OnClick: func() { clicked = true },
		})
	}, 400, 200)
	tt.Frame()
	if !tt.HasText("New chat") {
		t.Fatalf("no label in %q", tt.Texts())
	}
	if err := tt.Click("New chat"); err != nil {
		t.Fatal(err)
	}
	if !clicked {
		t.Error("the click was not reported")
	}
}

// A contrast action reports its click, and a disabled one does not.
func TestContrastAction(t *testing.T) {
	clicks := 0
	tt := ui.NewTester(func(c *ui.Context) {
		ContrastAction(c, ContrastActionProps{Label: "Send", OnClick: func() { clicks++ }})
		ContrastAction(c, ContrastActionProps{Label: "Off", Disabled: true, OnClick: func() { clicks++ }})
	}, 400, 200)
	tt.Frame()
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 {
		t.Fatalf("%d clicks after pressing the action", clicks)
	}
	// A disabled action is a ButtonBase with Disabled(true): the tester
	// finds it, but the press reports no click.
	_ = tt.Click("Off")
	if clicks != 1 {
		t.Errorf("%d clicks after pressing the disabled action", clicks)
	}
}

// A chip shows its label and reports its click.
func TestChip(t *testing.T) {
	clicked := false
	tt := ui.NewTester(func(c *ui.Context) {
		Chip(c, ChipProps{
			Label:   "demo",
			Chevron: true,
			OnClick: func() { clicked = true },
		})
	}, 400, 200)
	tt.Frame()
	if !tt.HasText("demo") {
		t.Fatalf("no label in %q", tt.Texts())
	}
	if err := tt.Click("demo"); err != nil {
		t.Fatal(err)
	}
	if !clicked {
		t.Error("the click was not reported")
	}
}

// The quiet input keeps the caret but shows no focus ring.
func TestQuietTextInput(t *testing.T) {
	value := ""
	tt := ui.NewTester(func(c *ui.Context) {
		QuietTextInput(c, &value).AutoFocus()
	}, 400, 200)
	tt.Frame()
	tt.Type("typing")
	if value != "typing" {
		t.Errorf("value %q", value)
	}
}

// The search field reports keys it takes and closes on Escape.
func TestSearchFieldKeys(t *testing.T) {
	query := ""
	closed := false
	var seen []ui.Key
	tt := ui.NewTester(func(c *ui.Context) {
		SearchField(c, SearchFieldProps{
			Text:        &query,
			Placeholder: "search",
			Label:       "search",
			CloseLabel:  "close",
			OnKey: func(k ui.TextKey) bool {
				seen = append(seen, k.Key)
				return k.Key == ui.KeyDown
			},
			OnClose: func() { closed = true },
		})
	}, 400, 200)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	if len(seen) == 0 || seen[0] != ui.KeyDown {
		t.Fatalf("keys %v", seen)
	}
	tt.Key(0, ui.KeyEscape)
	if !closed {
		t.Error("Escape did not close the field")
	}
}

// The title bar names its window and draws a button for each control.
func TestTitleBarLabels(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		TitleBar(c, TitleBarProps{
			Title:         "Lingzhu Agent",
			MinimizeLabel: "minimize",
			MaximizeLabel: "maximize",
			RestoreLabel:  "restore",
			CloseLabel:    "close",
		})
	}, 600, 200)
	tt.Frame()
	for _, want := range []string{"Lingzhu Agent", "minimize", "maximize", "close"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
}
