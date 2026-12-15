package app

import (
	"context"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo/ui"
)

type snapshotModel struct {
	chunks chan agent.Chunk
}

func (m *snapshotModel) Stream(context.Context, []agent.Message, []agent.ToolDef) (<-chan agent.Chunk, error) {
	return m.chunks, nil
}

// While a reply streams, rows are built from published snapshots and follow each update.
func TestStreamingRowsUseSnapshot(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	model := &snapshotModel{chunks: make(chan agent.Chunk, 4)}
	if !conv.Send("go", agent.SendOptions{Model: model, Post: func(f func()) { f() }}) {
		t.Fatal("send refused")
	}
	model.chunks <- agent.Chunk{Text: "one"}
	waitFor(t, func() bool { return rowsText(a.rowsFor(conv)) == "one" })
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("one") {
		t.Errorf("no streaming text in %q", tt.Texts())
	}
	model.chunks <- agent.Chunk{Text: " two"}
	close(model.chunks)
	waitFor(t, func() bool { return !conv.Busy() })
	a.touch()
	tt.Frame()
	if got := rowsText(a.rowsFor(conv)); got != "one two" {
		t.Errorf("rows after the reply %q", got)
	}
	if !tt.HasText("one two") {
		t.Errorf("no final text in %q", tt.Texts())
	}
}

func rowsText(rows []viewmodel.Row) string {
	var b []byte
	for _, row := range rows {
		if row.Kind != viewmodel.RowText {
			continue
		}
		for _, ref := range row.Parts {
			if ref.Part.Type == agent.PartText {
				b = append(b, ref.Part.Text...)
			}
		}
	}
	return string(b)
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for the snapshot")
		}
		time.Sleep(time.Millisecond)
	}
}
