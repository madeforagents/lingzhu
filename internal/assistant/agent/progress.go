package agent

import "context"

// ToolProgress is what a running tool reports before it settles: the output it has produced so far, and the change it is applying when it has one.
type ToolProgress struct {
	Output string
	Diff   string
}

// toolProgressKey gives a tool's context its reporter.
type toolProgressKey struct{}

// WithToolProgress returns a context whose tools report what they produce while they run. The app sets a reporter per call; a tool without one drops its reports.
func WithToolProgress(ctx context.Context, report func(ToolProgress)) context.Context {
	if report == nil {
		return ctx
	}
	return context.WithValue(ctx, toolProgressKey{}, report)
}

// ReportToolProgress sends a running tool's progress to the view. It may be called from any goroutine, and a report outside a chat, as in tests, is dropped.
func ReportToolProgress(ctx context.Context, progress ToolProgress) {
	report, ok := ctx.Value(toolProgressKey{}).(func(ToolProgress))
	if !ok {
		return
	}
	report(progress)
}

// TransformToolProgress wraps the progress reporter in ctx so every report passes through transform.
func TransformToolProgress(ctx context.Context, transform func(ToolProgress) ToolProgress) context.Context {
	report, ok := ctx.Value(toolProgressKey{}).(func(ToolProgress))
	if !ok || transform == nil {
		return ctx
	}
	return WithToolProgress(ctx, func(progress ToolProgress) {
		report(transform(progress))
	})
}
