package tool

import (
	"context"
	"fmt"
	"sync"
	"time"

	"lingzhu/internal/agent"
)

// progressInterval is how often a running tool reports what it has produced,
// so the view can show it before the tool ends.
const progressInterval = 100 * time.Millisecond

// progressThrottle reports a running tool's output at most once an interval.
// The first report goes at once, so a call shows what it has as soon as it
// has some. It is safe for a command's stdout and stderr at once.
type progressThrottle struct {
	ctx   context.Context
	every time.Duration
	mu    sync.Mutex
	last  time.Time
}

func newProgressThrottle(ctx context.Context) *progressThrottle {
	return &progressThrottle{ctx: ctx, every: progressInterval}
}

// report sends what build returns, when a report is due. build runs under the
// lock and only when due, so a tool that has produced nothing new costs
// nothing, and concurrent writers report their output in order.
func (p *progressThrottle) report(build func() string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if !p.last.IsZero() && now.Sub(p.last) < p.every {
		return
	}
	p.last = now
	agent.ReportToolProgress(p.ctx, agent.ToolProgress{Output: build()})
}

// reportDiff publishes a change as the tool applies it, so the view can show
// the diff while the file is written rather than only once the call settles.
func reportDiff(ctx context.Context, diff string) {
	if diff == "" {
		return
	}
	agent.ReportToolProgress(ctx, agent.ToolProgress{Diff: diff})
}

// byteSize names a byte count the way a running fetch shows it.
func byteSize(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}
