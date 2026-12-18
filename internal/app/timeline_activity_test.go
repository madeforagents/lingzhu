package app

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A tool row says how long the call took.
func TestToolRowDuration(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{
			Type: agent.PartTool, Status: agent.PartDone, Tool: "read",
			Input: `{"path":"a.go"}`, Output: "a",
			StartedAt: 1000, CompletedAt: 4200,
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if err := tt.Click("读取 1 个文件"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(a.text.ElapsedSeconds(3)) {
		t.Errorf("no call time in %q", tt.Texts())
	}
}

// A busy conversation shows one working status at the timeline's end.
func TestWorkingIndicator(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleAssistant}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.Working()) {
		t.Fatalf("no working status in %q", tt.Texts())
	}
	conv.Messages[0].Done = true
	a.touch()
	tt.Frame()
	if tt.HasText(a.text.Working()) {
		t.Errorf("the working status stayed after the reply: %q", tt.Texts())
	}
}

// The working status sweeps its light immediately and keeps sweeping while the turn runs.
func TestWorkingStatusShimmers(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant,
		Parts: []agent.Part{{Type: agent.PartText, Text: "partial", Status: agent.PartStreaming}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	row, ok := tt.Find(a.text.Working())
	if !ok {
		t.Fatalf("no working status in %q", tt.Texts())
	}
	rowPixels := func() []byte {
		img := tt.Image()
		y0 := max(int(row.Y)-2, 0)
		y1 := min(int(row.Y+row.H)+2, img.Bounds().Dy())
		x0 := max(int(row.X), 0)
		x1 := min(int(row.X+row.W), img.Bounds().Dx())
		out := make([]byte, 0, (y1-y0)*(x1-x0)*4)
		for y := y0; y < y1; y++ {
			i := y * img.Stride
			out = append(out, img.Pix[i+x0*4:i+x1*4]...)
		}
		return out
	}
	first := rowPixels()
	tt.Advance(200 * time.Millisecond)
	if bytes.Equal(first, rowPixels()) {
		t.Error("the working shimmer did not sweep immediately")
	}
	tt.Advance(1200 * time.Millisecond)
	before := rowPixels()
	tt.Advance(300 * time.Millisecond)
	if bytes.Equal(before, rowPixels()) {
		t.Error("the working shimmer stopped after one pass")
	}
}

// The lane follows retry, compaction and interruption phases from the turn read model.
func TestTurnStatusLabels(t *testing.T) {
	a := New()
	conv := a.current()
	reply := &agent.Message{ID: 1, Role: agent.RoleAssistant, Parts: []agent.Part{{Type: agent.PartText, Text: "partial", Status: agent.PartStreaming}}}
	conv.Messages = []*agent.Message{reply}
	reply.Meta = &agent.MessageMeta{Retry: &agent.MessageRetry{Attempt: 2}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.Working()) {
		t.Fatalf("no working status during retry in %q", tt.Texts())
	}
	if !tt.HasText(a.text.RetryAttemptNow(2)) {
		t.Fatalf("no retry note in %q", tt.Texts())
	}
	reply.Meta.Retry = nil
	conv.Compacting = true
	a.touch()
	tt.Frame()
	if !tt.HasText(a.text.Compacting()) {
		t.Fatalf("no compaction status in %q", tt.Texts())
	}
	conv.Compacting = false
	reply.Done = true
	reply.Parts[0].Status = agent.PartDone
	reply.Meta.Error = &agent.MessageError{Kind: agent.ErrorCanceled}
	a.touch()
	tt.Frame()
	if !tt.HasText(a.text.Interrupted()) {
		t.Fatalf("no interrupted status in %q", tt.Texts())
	}
}

// A tool group keeps its open details as calls append, rolling its counts in place.
func TestToolGroupUpdatesInPlace(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{{
		Type: agent.PartTool, ToolCallID: "c1", Tool: "shell", Status: agent.PartDone,
		Input: `{"command":"go test"}`, Output: "ok",
	}}}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	first := a.text.ToolGroupShell() + " " + "1 " + viewmodel.GroupNounCommands(1, a.text)
	if !tt.HasText(first) {
		t.Fatalf("no group label in %q", tt.Texts())
	}
	if err := tt.Click(first); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("go test") {
		t.Fatalf("no details after opening in %q", tt.Texts())
	}
	conv.Messages[0].Parts = append(conv.Messages[0].Parts, agent.Part{
		Type: agent.PartTool, ToolCallID: "c2", Tool: "read", Status: agent.PartDone,
		Input: `{"path":"a.go"}`, Output: "x",
	})
	a.touch()
	tt.Frame()
	updated := a.text.ToolGroupShell() + " " + "1 " + viewmodel.GroupNounCommands(1, a.text) + " · " +
		a.text.ToolGroupRead() + " " + viewmodel.GroupFiles(1, a.text)
	if !tt.HasText(updated) {
		t.Fatalf("the group label did not roll to %q in %q", updated, tt.Texts())
	}
	if !tt.HasText("a.go") {
		t.Errorf("the open details closed as the group grew in %q", tt.Texts())
	}
}

// A user message that arrives while the timeline shows glows once, then settles.
func TestArrivalGlowSettles(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleUser, Text: "first", Done: true}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	conv.Messages = append(conv.Messages, &agent.Message{ID: 2, Role: agent.RoleUser, Text: "arrived", Done: true})
	a.touch()
	tt.Frame()
	if !tt.HasText("arrived") {
		t.Fatalf("no arrived message in %q", tt.Texts())
	}
	if !tt.FrameRequested() {
		t.Fatal("the arrived message did not glow")
	}
	tt.Advance(2 * time.Second)
	if a.view.freshArrival(conv.ID, 2) {
		t.Error("the arrival glow did not settle")
	}
	if tt.FrameRequested() {
		t.Error("the settled arrival still asks for frames")
	}
}

// A message sent from the composer flies from the draft to its place in the timeline.
func TestSendFliesFromComposer(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleUser, Text: "first", Done: true}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	conv.Messages = append(conv.Messages,
		&agent.Message{ID: 2, Role: agent.RoleUser, Text: "flying", Done: true},
		&agent.Message{ID: 3, Role: agent.RoleAssistant, Parts: []agent.Part{{Type: agent.PartText, Text: "replying", Status: agent.PartStreaming}}},
	)
	a.touch()
	a.view.noteSend(conv.ID, 2)
	bumpSignal(a.view.chatRev)
	tt.Frame()
	flying, ok := tt.Find("flying")
	if !ok {
		t.Fatalf("no sent message in %q", tt.Texts())
	}
	if a.view.freshArrival(conv.ID, 2) {
		t.Error("the sent message also glowed as an arrival")
	}
	tt.Advance(800 * time.Millisecond)
	settled, ok := tt.Find("flying")
	if !ok {
		t.Fatalf("no sent message after landing in %q", tt.Texts())
	}
	if settled.Y >= flying.Y-40 {
		t.Errorf("the sent message did not fly up: started at %.1f, landed at %.1f", flying.Y, settled.Y)
	}
}

// A tool group stays in the reading column on a wide window, like the rows around it.
func TestToolGroupStaysInReadingColumn(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "prompt", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{{
			Type: agent.PartTool, ToolCallID: "c1", Tool: "shell", Status: agent.PartDone,
			Input: `{"command":"ls"}`, Output: "x",
		}}},
	}
	tt := ui.NewTester(a.View, 1400, 700)
	tt.Frame()
	label := a.text.ToolGroupShell() + " " + "1 " + viewmodel.GroupNounCommands(1, a.text)
	group, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no group label in %q", tt.Texts())
	}
	prompt, ok := tt.Find("prompt")
	if !ok {
		t.Fatalf("no prompt bubble in %q", tt.Texts())
	}
	if delta := (group.X + group.W) - (prompt.X + prompt.W); delta < -2 || delta > 2 {
		t.Errorf("the group ends %.1f from the message column (%+v vs %+v)", delta, group, prompt)
	}
	if group.X <= 300 {
		t.Errorf("the group starts at %.1f, outside the centered reading column", group.X)
	}
}

// The first message flies out of the draft composer as the welcome gives way to chat.
func TestFirstSendFliesFromDraft(t *testing.T) {
	a := New()
	conv := a.current()
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	conv.Messages = append(conv.Messages,
		&agent.Message{ID: 1, Role: agent.RoleUser, Text: "flying", Done: true},
		&agent.Message{ID: 2, Role: agent.RoleAssistant, Parts: []agent.Part{{Type: agent.PartText, Text: "replying", Status: agent.PartStreaming}}},
	)
	a.touch()
	a.view.noteSend(conv.ID, 1)
	bumpSignal(a.view.chatRev)
	tt.Frame()
	flying, ok := tt.Find("flying")
	if !ok {
		t.Fatalf("no sent message in %q", tt.Texts())
	}
	tt.Advance(800 * time.Millisecond)
	settled, ok := tt.Find("flying")
	if !ok {
		t.Fatalf("no sent message after landing in %q", tt.Texts())
	}
	if settled.Y >= flying.Y-40 {
		t.Errorf("the first message did not fly up: started at %.1f, landed at %.1f", flying.Y, settled.Y)
	}
}

// A running shell holds the status line once steady and keeps it for its dwell.
func TestWaitingShellStatusSettles(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	reply := &agent.Message{ID: 1, Role: agent.RoleAssistant, Parts: []agent.Part{{
		Type: agent.PartText, Text: "partial", Status: agent.PartStreaming,
	}}}
	conv.Messages = []*agent.Message{reply}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.Working()) {
		t.Fatalf("no working status in %q", tt.Texts())
	}
	reply.Parts = append(reply.Parts, agent.Part{
		Type: agent.PartTool, Tool: "shell", Status: agent.PartRunning, Input: `{"command":"go test"}`,
	})
	a.touch()
	tt.Frame()
	if !tt.HasText(a.text.Working()) || tt.HasText(a.text.WaitingShell()) {
		t.Fatalf("the shell wait showed before dwell in %q", tt.Texts())
	}
	tt.Advance(600 * time.Millisecond)
	if !tt.HasText(a.text.WaitingShell()) {
		t.Fatalf("no shell wait after dwell in %q", tt.Texts())
	}
	reply.Parts[len(reply.Parts)-1].Status = agent.PartDone
	a.touch()
	tt.Frame()
	if !tt.HasText(a.text.WaitingShell()) {
		t.Fatalf("the shell wait left before dwell in %q", tt.Texts())
	}
	tt.Advance(600 * time.Millisecond)
	if !tt.HasText(a.text.Working()) {
		t.Fatalf("no working status after the shell ended in %q", tt.Texts())
	}
}

// A retry counts down beside Working, ticking once a second.
func TestRetryCountdownTicks(t *testing.T) {
	a := New()
	conv := a.current()
	start := time.Unix(1_000_000, 0)
	retry := &agent.MessageRetry{
		Attempt: 2,
		Message: "busy",
		At:      start.Add(10 * time.Second).UnixMilli(),
	}
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleAssistant,
		Meta:  &agent.MessageMeta{Retry: retry},
		Parts: []agent.Part{{Type: agent.PartText, Text: "partial", Status: agent.PartStreaming}},
	}}
	tt := ui.NewTesterWith(a.View, 1000, 700, ui.TesterOptions{Now: start})
	tt.Frame()
	if !tt.HasText(a.text.RetryAttemptWaiting(2, 10) + " · busy") {
		t.Fatalf("no retry countdown in %q", tt.Texts())
	}
	tt.Advance(time.Second)
	if !tt.HasText(a.text.RetryAttemptWaiting(2, 9) + " · busy") {
		t.Fatalf("the retry countdown did not tick in %q", tt.Texts())
	}
}

// A sent prompt holds the status lane until its bubble lands.
func TestSendHoldsStatusUntilLanded(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleUser, Text: "first", Done: true}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	conv.Messages = append(conv.Messages,
		&agent.Message{ID: 2, Role: agent.RoleUser, Text: "flying", Done: true},
		&agent.Message{ID: 3, Role: agent.RoleAssistant, Parts: []agent.Part{{Type: agent.PartText, Text: "replying", Status: agent.PartStreaming}}},
	)
	a.touch()
	a.view.noteSend(conv.ID, 2)
	bumpSignal(a.view.chatRev)
	tt.Frame()
	if !a.view.launchPending(conv.ID) {
		t.Fatal("the sent prompt did not gate the status lane")
	}
	tt.Advance(500 * time.Millisecond)
	if a.view.launchPending(conv.ID) {
		t.Error("the status lane stayed gated after the prompt landed")
	}
	if !tt.HasText(a.text.Working()) {
		t.Fatalf("no working status after landing in %q", tt.Texts())
	}
}

// A running compaction shows its own divider and sweeps light along its hairlines.
func TestCompactionSweep(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "old question", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "old answer", Done: true},
	}
	conv.Compacting = true
	tt := ui.NewTester(a.View, 1000, 500)
	tt.Frame()
	row, ok := tt.Find(a.text.Compacting())
	if !ok {
		t.Fatalf("no running compaction divider in %q", tt.Texts())
	}
	if !tt.FrameRequested() {
		t.Fatal("the compaction sweep asks for no frames")
	}
	sameRow := func(a, b []byte) bool {
		img := tt.Image()
		y0 := max(int(row.Y)-2, 0)
		y1 := min(int(row.Y+row.H)+2, img.Bounds().Dy())
		x0 := max(int(row.X), 0)
		x1 := min(int(row.X+row.W), img.Bounds().Dx())
		for y := y0; y < y1; y++ {
			i := y * img.Stride
			if !bytes.Equal(a[i+x0*4:i+x1*4], b[i+x0*4:i+x1*4]) {
				return false
			}
		}
		return true
	}
	first := append([]byte(nil), tt.Image().Pix...)
	tt.Advance(1200 * time.Millisecond)
	swept := append([]byte(nil), tt.Image().Pix...)
	if sameRow(first, swept) {
		t.Error("the compaction sweep did not move")
	}
	tt.Advance(1392 * time.Millisecond)
	if sameRow(swept, tt.Image().Pix) {
		t.Error("the compaction sweep did not rest between passes")
	}
	tt.Advance(1776 * time.Millisecond)
	if !tt.FrameRequested() {
		t.Error("the compaction sweep stopped asking for frames")
	}
	if !sameRow(swept, tt.Image().Pix) {
		t.Error("the compaction sweep did not repeat on its next cycle")
	}

	conv.Compacting = false
	conv.Summary = "The old question was answered."
	conv.SummaryCutoff = 2
	conv.ContextTokens = 123
	a.touch()
	tt.Frame()
	if !tt.HasText(a.text.CompactionDone()) || !tt.HasText(a.text.ContextTokens(123)) {
		t.Fatalf("no completed compaction divider in %q", tt.Texts())
	}
	tt.Advance(400 * time.Millisecond)
	if tt.FrameRequested() {
		t.Error("the finished compaction still asks for frames")
	}

	quiet := New()
	qconv := quiet.current()
	qconv.Temporary = false
	qconv.Messages = conv.Messages
	qconv.Compacting = true
	qtt := ui.NewTester(quiet.View, 1000, 500)
	qtt.SetReduceMotion(true)
	qtt.Frame()
	if qtt.FrameRequested() {
		t.Error("the compaction sweep moves under Reduce Motion")
	}
}

// Automatic compaction shows its running divider while the summary streams.
func TestAutoCompactionShowsRunningDivider(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	long := strings.Repeat("x", 2000)
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: long, Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: long, Done: true},
	}
	model := &blockingCompactionModel{started: make(chan struct{}), release: make(chan struct{})}
	finished := make(chan struct{})
	if !conv.Send("next", agent.SendOptions{
		Model:         model,
		ContextWindow: 2000,
		MaxOutput:     200,
		Post:          func(f func()) { f() },
		OnFinish:      func() { close(finished) },
	}) {
		t.Fatal("send refused")
	}
	select {
	case <-model.started:
	case <-time.After(2 * time.Second):
		t.Fatal("compaction did not start")
	}
	a.touch()
	tt := ui.NewTester(a.View, 1000, 500)
	tt.Frame()
	if !tt.HasText(a.text.Compacting()) {
		t.Fatalf("no running compaction divider in %q", tt.Texts())
	}
	if !tt.FrameRequested() {
		t.Fatal("the running compaction divider asks for no frames")
	}
	close(model.release)
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("send did not finish")
	}
}

type blockingCompactionModel struct {
	calls   int
	started chan struct{}
	release chan struct{}
}

func (m *blockingCompactionModel) Stream(ctx context.Context, _ []agent.Message, _ []agent.ToolDef) (<-chan agent.Chunk, error) {
	m.calls++
	ch := make(chan agent.Chunk, 1)
	if m.calls == 1 {
		close(m.started)
		select {
		case <-m.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		ch <- agent.Chunk{Text: "summary"}
	} else {
		ch <- agent.Chunk{Text: "answer"}
	}
	close(ch)
	return ch, nil
}

// A thought streams as a row, collapsed to its text until opened.
func TestReasoningRow(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant,
		Parts: []agent.Part{{Type: agent.PartReasoning, Text: "checking the file", Status: agent.PartStreaming}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.ReasoningDone()) {
		t.Fatalf("no thought row in %q", tt.Texts())
	}
	if tt.HasText("checking the file") {
		t.Fatalf("thought shows while closed: %q", tt.Texts())
	}
	if err := tt.Click(a.text.ReasoningDone()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	if !tt.HasText("checking the file") {
		t.Errorf("no thought after opening in %q", tt.Texts())
	}
	conv.Messages[0].Parts[0].Status = agent.PartDone
	a.touch()
	tt.Frame()
	if !tt.HasText(a.text.ReasoningDone()) {
		t.Errorf("the finished thought left the timeline in %q", tt.Texts())
	}
}

// Thinking carries the latest thought heading in its status line.
func TestThinkingHeadingInStatus(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant,
		Parts: []agent.Part{{
			Type: agent.PartReasoning, Text: "checking\n## Reading the config\nmore", Status: agent.PartStreaming,
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.Thinking()) || !tt.HasText("Reading the config") {
		t.Fatalf("no thinking heading in %q", tt.Texts())
	}
	conv.Messages[0].Parts[0].Text = "checking\n## Writing the fix"
	a.touch()
	tt.Frame()
	if !tt.HasText("Writing the fix") {
		t.Errorf("the heading did not follow the thought in %q", tt.Texts())
	}
}

// The status lives in the timeline's tail, so scrolling away from the end scrolls it out of view.
func TestStatusScrollsWithTimeline(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	for i := range 12 {
		conv.Messages = append(conv.Messages,
			&agent.Message{ID: uint64(i*2 + 1), Role: agent.RoleUser, Text: "question", Done: true},
			&agent.Message{ID: uint64(i*2 + 2), Role: agent.RoleAssistant, Text: "answer", Done: true},
		)
	}
	conv.Messages = append(conv.Messages, &agent.Message{ID: 100, Role: agent.RoleUser, Text: "ANCHOR", Done: true})
	conv.Messages = append(conv.Messages, &agent.Message{ID: 101, Role: agent.RoleAssistant,
		Parts: []agent.Part{{Type: agent.PartText, Text: "replying", Status: agent.PartStreaming}}})
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.Working()) {
		t.Fatalf("no working status at the end in %q", tt.Texts())
	}
	list := a.view.chatList
	list.ScrollTo(0, s.Start)
	tt.Frame()
	if tt.HasText(a.text.Working()) {
		t.Errorf("the working status stayed over the top of the timeline: %q", tt.Texts())
	}
}

// A read group that gains its count after mount keeps the gap before the number.
func TestLiveReadCountKeepsVerbGap(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Temporary = false
	reply := &agent.Message{ID: 2, Role: agent.RoleAssistant, Parts: []agent.Part{
		{Type: agent.PartTool, Status: agent.PartStreaming, ToolCallID: "c1", Tool: "read", Input: `{"path"`},
	}}
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "go", Done: true},
		reply,
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	reply.Parts[0].Input = `{"path":"a.go"}`
	reply.Parts[0].Status = agent.PartRunning
	a.touch()
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	verb, ok := tt.Find(a.text.ToolGroupRead() + " ")
	if !ok {
		t.Fatalf("no read verb in %q", tt.Texts())
	}
	count, ok := tt.Find("1")
	if !ok {
		t.Fatalf("no read count in %q", tt.Texts())
	}
	if gap := count.X - (verb.X + verb.W); gap < 3 {
		t.Errorf("the read count starts %.1f after the verb", gap)
	}
}

// A live tool group keeps its gap to prose that arrives after it.
func TestLiveActivityKeepsGapToFollowingText(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	reply := &agent.Message{ID: 2, Role: agent.RoleAssistant, Parts: []agent.Part{
		{Type: agent.PartText, Text: "before", Status: agent.PartStreaming},
	}}
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "go", Done: true},
		reply,
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	reply.Parts = []agent.Part{
		{Type: agent.PartText, Text: "before", Status: agent.PartDone},
		{Type: agent.PartTool, Status: agent.PartRunning, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
	}
	a.touch()
	tt.Frame()
	label := ""
	for _, row := range a.rowsFor(conv) {
		if row.Kind != viewmodel.RowActivity {
			continue
		}
		for _, ref := range row.Parts {
			if ref.Part.Type == agent.PartTool {
				label = viewmodel.ToolGroupLabel(row.Parts, a.text)
				break
			}
		}
	}
	if label == "" {
		t.Fatalf("no tool group in %q", tt.Texts())
	}
	reply.Parts = append(reply.Parts, agent.Part{Type: agent.PartText, Text: "after", Status: agent.PartStreaming})
	a.touch()
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	call, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no %q in %q", label, tt.Texts())
	}
	after, ok := tt.Find("after")
	if !ok {
		t.Fatalf("no text after the call in %q", tt.Texts())
	}
	if gap := after.Y - (call.Y + call.H); gap < 12 {
		t.Errorf("the text after the call starts %.1f below the group", gap)
	}
}

// A stopped turn's tail reads Interrupted and copies the partial reply.
func TestInterruptedFooter(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	reply := &agent.Message{ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{Type: agent.PartText, Text: "partial", Status: agent.PartDone}}}
	reply.Meta = &agent.MessageMeta{Error: &agent.MessageError{Kind: agent.ErrorCanceled}}
	conv.Messages = []*agent.Message{reply}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if tt.HasText(a.text.Working()) {
		t.Errorf("the stopped turn kept its working status: %q", tt.Texts())
	}
	if !tt.HasText(a.text.Interrupted()) {
		t.Fatalf("no interrupted label in %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, a.text.Copy()); !ok {
		t.Errorf("no copy control in the interrupted tail: %q", tt.Texts())
	}
}
