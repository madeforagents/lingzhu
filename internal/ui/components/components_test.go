package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A navigation row reports its click, and its label names it.
func TestNavRow(t *testing.T) {
	clicked := false
	tt := ui.NewTester(func() {
		NavRow(NavRowProps{
			Label:   "New chat",
			Icon:    NavIconNewChat,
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
	tt := ui.NewTester(func() {
		ContrastAction(ContrastActionProps{Label: "Send", OnClick: func() { clicks++ }})
		ContrastAction(ContrastActionProps{Label: "Off", Disabled: true, OnClick: func() { clicks++ }})
	}, 400, 200)
	tt.Frame()
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 {
		t.Fatalf("%d clicks after pressing the action", clicks)
	}
	_ = tt.Click("Off")
	if clicks != 1 {
		t.Errorf("%d clicks after pressing the disabled action", clicks)
	}
}

// A chip shows its label and reports its click.
func TestChip(t *testing.T) {
	clicked := false
	tt := ui.NewTester(func() {
		Chip(ChipProps{
			Label:   "chip",
			Chevron: true,
			OnClick: func() { clicked = true },
		})
	}, 400, 200)
	tt.Frame()
	if !tt.HasText("chip") {
		t.Fatalf("no label in %q", tt.Texts())
	}
	if err := tt.Click("chip"); err != nil {
		t.Fatal(err)
	}
	if !clicked {
		t.Error("the click was not reported")
	}
}

// The quiet input keeps the caret but shows no focus ring.
func TestQuietTextInput(t *testing.T) {
	value := ui.NewSignal("")
	tt := ui.NewTester(func() {
		QuietTextInput(value).AutoFocus()
	}, 400, 200)
	tt.Frame()
	tt.Type("typing")
	if value.Peek() != "typing" {
		t.Errorf("value %q", value.Peek())
	}
}

// The search field reports keys it takes and closes on Escape.
func TestSearchFieldKeys(t *testing.T) {
	query := ui.NewSignal("")
	closed := false
	var seen []ui.Key
	tt := ui.NewTester(func() {
		SearchField(SearchFieldProps{
			Text:        query,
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
	tt := ui.NewTester(func() {
		TitleBar(TitleBarProps{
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

// Enter sends the draft, and the field clears once the send went.
func TestComposerSend(t *testing.T) {
	text := ui.NewSignal("")
	sent := ""
	tt := ui.NewTester(func() {
		Composer(ComposerProps{
			Text:        text,
			Placeholder: "message",
			ModelLabel:  func() string { return "model" },
			SendLabel:   "Send",
			StopLabel:   "Stop",
			OnSend: func(s string) bool {
				sent = s
				return true
			},
		})
	}, 800, 300)
	tt.Type("hello")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if sent != "hello" {
		t.Fatalf("sent %q", sent)
	}
	if text.Peek() != "" {
		t.Fatalf("draft %q after sending", text.Peek())
	}
}

// While busy, Enter queues the draft instead of sending it.
func TestComposerQueue(t *testing.T) {
	text := ui.NewSignal("next")
	queued := ""
	tt := ui.NewTester(func() {
		Composer(ComposerProps{
			Text:             text,
			ModelLabel:       func() string { return "model" },
			Busy:             func() bool { return true },
			QueueLabel:       "Queue",
			QueuePlaceholder: "queue",
			OnQueue: func(value string) bool {
				queued = value
				return true
			},
		})
	}, 800, 300)
	tt.Key(0, ui.KeyEnter)
	if queued != "next" {
		t.Fatalf("queued %q", queued)
	}
	if text.Peek() != "" {
		t.Fatalf("draft %q after queueing", text.Peek())
	}
}

// The mode chip opens a menu of modes and reports the choice.
func TestComposerModeMenu(t *testing.T) {
	text := ui.NewSignal("")
	mode := "执行"
	tt := ui.NewTester(func() {
		Composer(ComposerProps{
			Text:            text,
			ModelLabel:      func() string { return "model" },
			ModeLabel:       func() string { return mode },
			ModeAccessLabel: "模式",
			ModeMenu: func(m *ui.Menu) {
				m.Item("执行").Radio(mode == "执行").OnClick(func() { mode = "执行" })
				m.Item("规划").Radio(mode == "规划").OnClick(func() { mode = "规划" })
			},
			SendLabel: "Send",
			OnSend:    func(string) bool { return true },
		})
	}, 800, 300)
	tt.Frame()
	if err := tt.Click("模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("规划") {
		t.Fatalf("mode menu did not open: %q", tt.Texts())
	}
	if err := tt.Click("规划"); err != nil {
		t.Fatal(err)
	}
	if mode != "规划" {
		t.Errorf("mode %q after choosing from the menu", mode)
	}
}

// The busy composer reports the stop button, and does not send.
func TestComposerStop(t *testing.T) {
	text := ui.NewSignal("still here")
	stopped := false
	tt := ui.NewTester(func() {
		Composer(ComposerProps{
			Text:       text,
			ModelLabel: func() string { return "model" },
			StopLabel:  "Stop",
			Busy:       func() bool { return true },
			OnSend: func(string) bool {
				t.Error("sent while busy")
				return false
			},
			OnStop: func() { stopped = true },
		})
	}, 800, 300)
	if err := tt.Click("Stop"); err != nil {
		t.Fatal(err)
	}
	if !stopped {
		t.Error("stop not reported")
	}
}
