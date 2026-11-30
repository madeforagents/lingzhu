package tool

import (
	"context"
	"testing"
	"time"

	"lingzhu/internal/agent"
)

// A running command reports what it has printed, so the view can show it
// before the command ends.
func TestShellProgressReportsOutput(t *testing.T) {
	buf := &cappedBuffer{limit: 1024}
	var reports []string
	ctx := agent.WithToolProgress(context.Background(), func(progress agent.ToolProgress) {
		reports = append(reports, progress.Output)
	})
	w := &shellProgress{buf: buf, progress: newProgressThrottle(ctx)}
	if _, err := w.Write([]byte("first\n")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(120 * time.Millisecond)
	if _, err := w.Write([]byte("second\n")); err != nil {
		t.Fatal(err)
	}
	if len(reports) < 2 {
		t.Fatalf("reports %q", reports)
	}
	if reports[0] != "first\n" {
		t.Errorf("first report %q", reports[0])
	}
	if last := reports[len(reports)-1]; last != "first\nsecond\n" {
		t.Errorf("last report %q", last)
	}
}
