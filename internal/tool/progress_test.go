package tool

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"lingzhu/internal/agent"
)

// A report goes out at once and then no more than once an interval, so a
// running tool shows what it has without flooding the view.
func TestProgressThrottleSpacesReports(t *testing.T) {
	var reports []string
	ctx := agent.WithToolProgress(context.Background(), func(progress agent.ToolProgress) {
		reports = append(reports, progress.Output)
	})
	throttle := newProgressThrottle(ctx)
	throttle.every = 15 * time.Millisecond
	built := 0
	throttle.report(func() string { built++; return "first" })
	throttle.report(func() string { built++; return "second" })
	if built != 1 {
		t.Errorf("built %d reports, want 1", built)
	}
	if len(reports) != 1 || reports[0] != "first" {
		t.Fatalf("reports %q", reports)
	}
	time.Sleep(25 * time.Millisecond)
	throttle.report(func() string { built++; return "third" })
	if len(reports) != 2 || reports[1] != "third" {
		t.Fatalf("reports %q", reports)
	}
}

// A running read shows the lines it has numbered so far.
func TestReadReportsLines(t *testing.T) {
	env := testEnv(t)
	var reports []string
	ctx := agent.WithToolProgress(context.Background(), func(progress agent.ToolProgress) {
		reports = append(reports, progress.Output)
	})
	if _, err := (Read{}).Run(ctx, mustJSON(t, readInput{Path: "main.go"}), env); err != nil {
		t.Fatal(err)
	}
	if len(reports) == 0 {
		t.Fatal("read reported nothing")
	}
	if !strings.HasPrefix(reports[0], "1: package main\n") {
		t.Errorf("first report %q", reports[0])
	}
	if strings.Contains(reports[0], "5: }") {
		t.Errorf("first report already holds the whole file: %q", reports[0])
	}
}

// A running search lists the matches it has found so far.
func TestGrepReportsMatches(t *testing.T) {
	env := testEnv(t)
	var reports []string
	ctx := agent.WithToolProgress(context.Background(), func(progress agent.ToolProgress) {
		reports = append(reports, progress.Output)
	})
	if _, err := (Grep{}).Run(ctx, mustJSON(t, grepInput{Pattern: "func Add"}), env); err != nil {
		t.Fatal(err)
	}
	if len(reports) == 0 {
		t.Fatal("grep reported nothing")
	}
	if !strings.Contains(reports[0], "pkg/util.go:") || !strings.Contains(reports[0], "func Add") {
		t.Errorf("first report %q", reports[0])
	}
}

// A running glob lists the paths it has found so far.
func TestGlobReportsPaths(t *testing.T) {
	env := testEnv(t)
	var reports []string
	ctx := agent.WithToolProgress(context.Background(), func(progress agent.ToolProgress) {
		reports = append(reports, progress.Output)
	})
	if _, err := (Glob{}).Run(ctx, mustJSON(t, globInput{Pattern: "**/*.go"}), env); err != nil {
		t.Fatal(err)
	}
	if len(reports) == 0 {
		t.Fatal("glob reported nothing")
	}
	if reports[0] != "main.go" {
		t.Errorf("first report %q", reports[0])
	}
}

// A slow page reports the bytes it has received before its body ends.
func TestWebFetchReportsBytes(t *testing.T) {
	release := make(chan struct{})
	var once sync.Once
	releaseNow := func() { once.Do(func() { close(release) }) }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		// Let the connecting report fall outside the throttle window, so the
		// first chunk is reported before the body ends.
		time.Sleep(120 * time.Millisecond)
		io.WriteString(w, "hello")
		w.(http.Flusher).Flush()
		<-release
		io.WriteString(w, " world")
	}))
	defer server.Close()
	defer releaseNow()

	var mu sync.Mutex
	var reports []string
	ctx := agent.WithToolProgress(context.Background(), func(progress agent.ToolProgress) {
		mu.Lock()
		reports = append(reports, progress.Output)
		mu.Unlock()
	})
	type outcome struct {
		result agent.ToolResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := (WebFetch{}).Run(ctx, mustJSON(t, webFetchInput{URL: server.URL}), Env{})
		done <- outcome{result, err}
	}()

	deadline := time.After(2 * time.Second)
	for {
		mu.Lock()
		received := false
		for _, report := range reports {
			if strings.Contains(report, "received") {
				received = true
			}
		}
		mu.Unlock()
		if received {
			break
		}
		select {
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			t.Fatal("no byte progress before the body ended")
		}
	}
	releaseNow()
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatal(got.err)
		}
		if got.result.Output != "hello world" {
			t.Errorf("output %q", got.result.Output)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the fetch did not finish")
	}
}

// An edit publishes its diff before it settles, so a running row can show the
// change while the file is written.
func TestEditReportsDiff(t *testing.T) {
	env := testEnv(t)
	var diffs []string
	ctx := agent.WithToolProgress(context.Background(), func(progress agent.ToolProgress) {
		if progress.Diff != "" {
			diffs = append(diffs, progress.Diff)
		}
	})
	result, err := (Edit{}).Run(ctx, mustJSON(t, editInput{
		Path:      "main.go",
		OldString: "println(\"hi\")",
		NewString: "println(\"bye\")",
	}), env)
	if err != nil {
		t.Fatal(err)
	}
	if len(diffs) != 1 {
		t.Fatalf("%d progress diffs", len(diffs))
	}
	if !strings.Contains(diffs[0], "+\tprintln(\"bye\")") {
		t.Errorf("progress diff %q", diffs[0])
	}
	if diffs[0] != result.Diff {
		t.Errorf("progress diff differs from the result: %q vs %q", diffs[0], result.Diff)
	}
}

// A write publishes its diff before it settles too.
func TestWriteReportsDiff(t *testing.T) {
	env := testEnv(t)
	var diffs []string
	ctx := agent.WithToolProgress(context.Background(), func(progress agent.ToolProgress) {
		if progress.Diff != "" {
			diffs = append(diffs, progress.Diff)
		}
	})
	result, err := (Write{}).Run(ctx, mustJSON(t, writeInput{Path: "new.txt", Content: "one\n"}), env)
	if err != nil {
		t.Fatal(err)
	}
	if len(diffs) != 1 {
		t.Fatalf("%d progress diffs", len(diffs))
	}
	if !strings.Contains(diffs[0], "+one") {
		t.Errorf("progress diff %q", diffs[0])
	}
	if diffs[0] != result.Diff {
		t.Errorf("progress diff differs from the result: %q vs %q", diffs[0], result.Diff)
	}
}
