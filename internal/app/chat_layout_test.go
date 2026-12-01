package app

import (
	"math"
	"strings"
	"testing"

	"lingzhu/internal/agent"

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
	column := text.X + chatColumnWidth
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
