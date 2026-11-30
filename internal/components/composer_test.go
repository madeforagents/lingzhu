package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Enter sends the draft, and the field clears once the send went.
func TestComposerSend(t *testing.T) {
	text := ""
	sent := ""
	tt := ui.NewTester(func(c *ui.Context) {
		Composer(c, ComposerProps{
			Text:        &text,
			Placeholder: "message",
			ModelLabel:  "model",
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
	if text != "" {
		t.Fatalf("draft %q after sending", text)
	}
}

// While busy, Enter queues the draft instead of sending it.
func TestComposerQueue(t *testing.T) {
	text := "next"
	queued := ""
	tt := ui.NewTester(func(c *ui.Context) {
		Composer(c, ComposerProps{
			Text:             &text,
			ModelLabel:       "model",
			Busy:             true,
			QueueLabel:       "Queue",
			QueuePlaceholder: "queue",
			OnQueue: func(value string) bool {
				queued = value
				text = ""
				return true
			},
		})
	}, 800, 300)
	tt.Key(0, ui.KeyEnter)
	if queued != "next" {
		t.Fatalf("queued %q", queued)
	}
	if text != "" {
		t.Fatalf("draft %q after queueing", text)
	}
}

// The busy composer reports the stop button, and does not send.
func TestComposerStop(t *testing.T) {
	text := "still here"
	stopped := false
	tt := ui.NewTester(func(c *ui.Context) {
		Composer(c, ComposerProps{
			Text:       &text,
			ModelLabel: "model",
			StopLabel:  "Stop",
			Busy:       true,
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
