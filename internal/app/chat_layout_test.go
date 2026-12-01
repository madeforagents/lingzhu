package app

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/agent"
	"lingzhu/internal/views"

	"github.com/egoist/mygo/ui"
)

// Every row of the timeline starts on one left edge, and the user's bubble ends on its right edge.
func TestChatColumnAlignment(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Summary = "older turns"
	conv.SummaryCutoff = 1
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "OLD", Done: true},
		{ID: 2, Role: agent.RoleUser, Text: "USER", Done: true},
		{ID: 3, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartText, Text: "TEXT", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
		}},
	}
	conv.NoticeCard("notice", &agent.NoticeCard{
		Kind:    agent.NoticeBackground,
		Title:   "已完成",
		Command: "npm run dev",
		CallID:  "c1",
		Outcome: agent.NoticeDone,
	})
	tt := ui.NewTester(a.View, 1100, 760)
	tt.Frame()
	text, ok := tt.Find("TEXT")
	if !ok {
		t.Fatal("no assistant text")
	}
	column := text.X + views.ChatColumnWidth
	for _, want := range []string{"读取 1 个文件", a.text.CompactionDone(), "已完成 npm run dev"} {
		el, ok := tt.Find(want)
		if !ok {
			t.Errorf("no %q", want)
			continue
		}
		if math.Abs(float64(el.X-text.X)) > 1 {
			t.Errorf("%q starts at %.1f, the message text at %.1f", want, el.X, text.X)
		}
	}
	conv.Compacting = true
	tt.Frame()
	working, ok := tt.Find(a.text.Working())
	if !ok {
		t.Fatal("no working status")
	}
	if math.Abs(float64(working.X-text.X)) > 1 {
		t.Errorf("the working status starts at %.1f, the message text at %.1f", working.X, text.X)
	}
	user, ok := tt.Find("USER")
	if !ok {
		t.Fatal("no user message")
	}
	if math.Abs(float64(user.X+user.W-column)) > 1 {
		t.Errorf("the user's bubble ends at %.1f, the column at %.1f", user.X+user.W, column)
	}
}

// The timeline fades into the background above the dock, so scrolled content never shows a cut edge under it.
func TestChatEndFadesUnderDock(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "问题", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: strings.Repeat("这一行文字会排到右边去，并且一直排到窗口的底边。\n", 120), Done: true},
	}
	tt := ui.NewTester(a.View, 1100, 760)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	a.view.listFor(conv.ID).ScrollTo(0, ui.Start)
	tt.Frame()
	tt.Frame()

	img := tt.Image()
	bounds := img.Bounds()
	dark := 0
	for y := bounds.Max.Y - 8; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if int(r>>8)+int(g>>8)+int(bl>>8) < 500 {
				dark++
			}
		}
	}
	if dark > 0 {
		t.Errorf("%d pixels show under the dock, so the timeline does not fade into the background there", dark)
	}
}

// Finishing a reply leaves the timeline where it was: the working status floats above the dock, and a copy control's space is kept from the start.
func TestTurnEndKeepsTheTimeline(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	for i := 0; i < 8; i++ {
		conv.Messages = append(conv.Messages,
			&agent.Message{ID: uint64(i*2 + 1), Role: agent.RoleUser, Text: "问题", Done: true},
			&agent.Message{ID: uint64(i*2 + 2), Role: agent.RoleAssistant, Text: fmt.Sprintf("回答%d", i), Done: true},
		)
	}
	conv.Messages = append(conv.Messages, &agent.Message{ID: 100, Role: agent.RoleUser, Text: "最后的提问", Done: true})
	reply := &agent.Message{ID: 101, Role: agent.RoleAssistant, Parts: []agent.Part{
		{Type: agent.PartText, Text: "答案", Status: agent.PartStreaming},
	}}
	conv.Messages = append(conv.Messages, reply)

	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	before, ok := tt.Find("最后的提问")
	if !ok {
		t.Fatalf("no turn's question in %q", tt.Texts())
	}
	if !tt.HasText(a.text.Working()) {
		t.Fatalf("no working status in %q", tt.Texts())
	}

	reply.Parts[0].Status = agent.PartDone
	reply.Done = true
	tt.Advance(time.Second)
	tt.Frame()
	after, ok := tt.Find("最后的提问")
	if !ok {
		t.Fatalf("no turn's question after the reply in %q", tt.Texts())
	}
	if after.Y != before.Y || after.H != before.H {
		t.Errorf("the timeline moved %.2f when the reply finished: %+v, was %+v", after.Y-before.Y, after, before)
	}
	if tt.HasText(a.text.Working()) {
		t.Errorf("the working status stayed after the reply: %q", tt.Texts())
	}
}

// The working status sits in the lane below the last row, above the dock, and the lane keeps its height while the status is away.
func TestWorkingStatusSitsInItsLane(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	for i := 0; i < 20; i++ {
		conv.Messages = append(conv.Messages,
			&agent.Message{ID: uint64(i*2 + 1), Role: agent.RoleUser, Text: "问题", Done: true},
			&agent.Message{ID: uint64(i*2 + 2), Role: agent.RoleAssistant, Text: "回答", Done: true},
		)
	}
	conv.Compacting = true
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	tt.Frame()
	list, ok := listArea(tt)
	if !ok {
		t.Fatal("no list")
	}
	lane := a.view.chatScroll.LastBox()
	if lane.H != views.ChatLane {
		t.Errorf("the lane is %.1f tall, not %v", lane.H, views.ChatLane)
	}
	if lane.Y+lane.H+a.view.dockHeight > list.Y+list.H {
		t.Errorf("the lane ends at %.1f, under the dock at %.1f", lane.Y+lane.H, list.Y+list.H-a.view.dockHeight)
	}
	status, ok := tt.Find(a.text.Working())
	if !ok {
		t.Fatalf("no working status in %q", tt.Texts())
	}
	if status.Y < lane.Y || status.Y+status.H > lane.Y+lane.H {
		t.Errorf("the working status sits at %+v, outside the lane %+v", status, lane)
	}

	conv.Compacting = false
	tt.Frame()
	tt.Frame()
	if idle := a.view.chatScroll.LastBox(); idle.H != views.ChatLane || idle.Y != lane.Y {
		t.Errorf("the lane moved when the status left: %+v, was %+v", idle, lane)
	}
}

// The working status shimmers as opencode's does: its text brightens and dims while the reply runs.
func TestWorkingStatusShimmers(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	for i := 0; i < 6; i++ {
		conv.Messages = append(conv.Messages,
			&agent.Message{ID: uint64(i*2 + 1), Role: agent.RoleUser, Text: "问题", Done: true},
			&agent.Message{ID: uint64(i*2 + 2), Role: agent.RoleAssistant, Text: "回答", Done: true},
		)
	}
	conv.Messages = append(conv.Messages, &agent.Message{ID: 100, Role: agent.RoleUser, Text: "最后的提问", Done: true})
	conv.Messages = append(conv.Messages, &agent.Message{ID: 101, Role: agent.RoleAssistant, Done: false})
	tt := ui.NewTester(a.View, 900, 620)
	tt.Frame()
	status, ok := tt.Find(a.text.Working())
	if !ok {
		t.Fatalf("no working status in %q", tt.Texts())
	}

	darkest := func() int {
		img := tt.Image()
		best := 3 * 255
		for y := int(status.Y); y < int(status.Y+status.H); y++ {
			for x := int(status.X); x < int(status.X)+60; x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				if sum := int(r>>8) + int(g>>8) + int(b>>8); sum < best {
					best = sum
				}
			}
		}
		return best
	}
	seen := map[int]bool{darkest(): true}
	for i := 0; i < 6; i++ {
		tt.Advance(150 * time.Millisecond)
		tt.Frame()
		seen[darkest()] = true
	}
	if len(seen) < 2 {
		t.Errorf("the working status kept one brightness, so it does not shimmer: %v", seen)
	}
}

// A turn that ends on a call shows no copy control, so no control sits between two calls.
func TestNoCopyControlBetweenCalls(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "question", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartText, Text: "first", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x"},
			{Type: agent.PartText, Text: "second", Status: agent.PartDone},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c2", Tool: "read", Input: `{"path":"b.go"}`, Output: "y"},
		}},
	}
	marked := 0
	for _, row := range a.rowsFor(conv) {
		if row.Copy {
			marked++
		}
	}
	if marked != 0 {
		t.Errorf("%d rows carry a copy control though the turn ends on a call", marked)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if tt.HasText(a.text.Copy()) {
		t.Errorf("a copy control shows between calls: %q", tt.Texts())
	}
}

// A call coming after the turn's text takes the copy control's place without pulling the timeline down.
func TestCallAfterTextKeepsTheTimeline(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	for i := 0; i < 8; i++ {
		conv.Messages = append(conv.Messages,
			&agent.Message{ID: uint64(i*2 + 1), Role: agent.RoleUser, Text: "问题", Done: true},
			&agent.Message{ID: uint64(i*2 + 2), Role: agent.RoleAssistant, Text: "回答", Done: true},
		)
	}
	conv.Messages = append(conv.Messages, &agent.Message{ID: 100, Role: agent.RoleUser, Text: "最后的提问", Done: true})
	reply := &agent.Message{ID: 101, Role: agent.RoleAssistant, Parts: []agent.Part{
		{Type: agent.PartText, Text: "先看看。", Status: agent.PartStreaming},
	}}
	conv.Messages = append(conv.Messages, reply)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	tt.Frame()
	before, ok := tt.Find("最后的提问")
	if !ok {
		t.Fatalf("no turn's question in %q", tt.Texts())
	}
	reply.Parts[0].Status = agent.PartDone
	reply.Parts = append(reply.Parts, agent.Part{
		Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"a.go"}`, Output: "x",
	})
	tt.Frame()
	tt.Frame()
	after, ok := tt.Find("最后的提问")
	if !ok {
		t.Fatalf("no turn's question after the call in %q", tt.Texts())
	}
	if after.Y > before.Y+0.5 {
		t.Errorf("the timeline moved down %.2f when the call came", after.Y-before.Y)
	}
}

// An open group spaces its rows apart instead of letting their hit areas overlap.
func TestToolGroupRowsDoNotOverlap(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "go", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c1", Tool: "read", Input: `{"path":"src/main.ts"}`, Output: "x"},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c2", Tool: "read", Input: `{"path":"package.json"}`, Output: "y"},
			{Type: agent.PartTool, Status: agent.PartDone, ToolCallID: "c3", Tool: "shell", Input: `{"command":"npm run dev"}`, Output: "z"},
		}},
	}
	tt := ui.NewTester(a.View, 1100, 760)
	tt.Frame()
	if err := tt.Click("运行 1 个命令 · 读取 2 个文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	var tops []float32
	for _, want := range []string{"读取 src/main.ts", "读取 package.json", "运行 npm run dev"} {
		el, ok := tt.Find(want)
		if !ok {
			t.Fatalf("no row %q", want)
		}
		tops = append(tops, el.Y)
	}
	for i := 1; i < len(tops); i++ {
		if space := tops[i] - tops[i-1]; space < 28 {
			t.Errorf("group rows %d and %d sit %.1f apart, less than the 28 their hit areas take", i-1, i, space)
		}
	}
}
