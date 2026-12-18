package app

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/workspace/job"

	"github.com/egoist/mygo/ui"
)

// A finished background command wakes its conversation and the model answers.
func TestBackgroundNoticeWakesConversation(t *testing.T) {
	a := newTestApp(t)
	conv := a.newChat()
	a.backgroundDone(job.Record{
		ConversationID: conv.ID,
		Command:        "echo hi",
		Status:         job.Done,
		Preview:        "hi",
		OutputID:       "out_1",
	})
	if len(conv.Messages) != 2 {
		t.Fatalf("messages %+v", conv.Messages)
	}
	if conv.Messages[0].Role != agent.RoleNotice || !strings.Contains(conv.Messages[0].Text, "echo hi") {
		t.Errorf("notice %+v", conv.Messages[0])
	}
	if conv.Messages[1].Text != testReply {
		t.Errorf("reply %q", conv.Messages[1].Text)
	}
}

// A stopped background command leaves a quiet notice instead of starting a reply.
func TestBackgroundCanceledIsQuiet(t *testing.T) {
	a := newTestApp(t)
	conv := a.newChat()
	a.backgroundDone(job.Record{
		ConversationID: conv.ID,
		Command:        "sleep 1",
		Status:         job.Canceled,
		Error:          "the user stopped the command",
	})
	if len(conv.Messages) != 1 || conv.Messages[0].Role != agent.RoleNotice {
		t.Fatalf("messages %+v", conv.Messages)
	}
	if !strings.Contains(conv.Messages[0].Text, "sleep 1") {
		t.Errorf("notice %q", conv.Messages[0].Text)
	}
	if conv.Messages[0].NoticePart() == nil {
		t.Error("the notice has no card")
	}
}

// A background result is one line with its command, which opens the call that started it.
func TestBackgroundNoticeLine(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "hi", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{{
			Type:       agent.PartTool,
			Tool:       "shell",
			ToolCallID: "call_1",
			Input:      `{"command":"npm run dev"}`,
			Output:     "VITE v6.4.6 ready in 381 ms",
			Status:     agent.PartDone,
		}}},
	}
	conv.NoticeCard("stopped", &agent.NoticeCard{
		Kind:    agent.NoticeBackground,
		Title:   "已停止",
		Command: "npm run dev",
		ID:      "out_1",
		CallID:  "call_1",
		Outcome: agent.NoticeStopped,
	})
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("已停止") || !tt.HasText("npm run dev") {
		t.Fatalf("no notice line in %q", tt.Texts())
	}
	if tt.HasText("VITE v6.4.6 ready") {
		t.Errorf("the output shows before the line opens in %q", tt.Texts())
	}
	if err := tt.Click("已停止"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("VITE v6.4.6 ready") {
		t.Errorf("the output does not show after opening the call in %q", tt.Texts())
	}
	groupKey := fmt.Sprintf("%d:g%d:%d", conv.ID, 2, 0)
	partKey := fmt.Sprintf("%d:%d:%d", conv.ID, 2, 0)
	if !a.view.openPart(groupKey).Peek() || !a.view.openPart(partKey).Peek() {
		t.Errorf("the call stays closed: group %v, part %v", a.view.openPart(groupKey).Peek(), a.view.openPart(partKey).Peek())
	}
}

// A notice whose call is gone opens its own output instead.
func TestBackgroundNoticeWithoutCall(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleUser, Text: "hi", Done: true}}
	conv.NoticeCard("stopped", &agent.NoticeCard{
		Kind:    agent.NoticeBackground,
		Title:   "已停止",
		Command: "npm run dev",
		Output:  "VITE v6.4.6 ready in 381 ms",
		ID:      "out_1",
		Outcome: agent.NoticeStopped,
	})
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if tt.HasText("VITE v6.4.6 ready") {
		t.Errorf("the output shows before the line opens in %q", tt.Texts())
	}
	if err := tt.Click("已停止"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("VITE v6.4.6 ready") || !tt.HasText(a.text.ToolOutputKept()) {
		t.Errorf("the output does not show after opening the line in %q", tt.Texts())
	}
}

// A finished background command puts its output under the call that started it.
func TestBackgroundDoneFillsCall(t *testing.T) {
	a := newTestApp(t)
	conv := a.newChat()
	conv.Messages = append(conv.Messages,
		&agent.Message{ID: 1, Role: agent.RoleUser, Text: "hi", Done: true},
		&agent.Message{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{{
			Type:       agent.PartTool,
			Tool:       "shell",
			ToolCallID: "call_1",
			Input:      `{"command":"npm run dev"}`,
			Output:     "Command is running in the background.",
			Status:     agent.PartDone,
		}}},
	)
	a.backgroundDone(job.Record{
		ConversationID: conv.ID,
		CallID:         "call_1",
		Command:        "npm run dev",
		Status:         job.Done,
		Preview:        "VITE v6.4.6 ready in 381 ms",
		OutputID:       "out_1",
	})
	if got := conv.Messages[1].Parts[0].Output; got != "VITE v6.4.6 ready in 381 ms" {
		t.Errorf("call output %q", got)
	}
	var notice *agent.Message
	for _, m := range conv.Messages {
		if m.Role == agent.RoleNotice {
			notice = m
		}
	}
	if notice == nil {
		t.Fatal("no notice")
	}
	if part := notice.NoticePart(); part == nil || part.ToolCallID != "call_1" {
		t.Errorf("notice part %+v", part)
	}
}

// The background task list offers a stop control, which stops the command.
func TestBackgroundTasksStop(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleUser, Text: "hi", Done: true}}
	manager := job.NewManager(nil, nil)
	defer manager.Close()
	a.background.manager = manager
	spec := job.Spec{ConversationID: conv.ID, Command: backgroundCommand()}
	run, err := job.NewRun(spec)
	if err != nil {
		t.Fatal(err)
	}
	exit, err := run.Start()
	if err != nil {
		t.Fatal(err)
	}
	record, err := manager.Adopt(spec, run, exit, 0)
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.BackgroundTasks(1)) {
		t.Fatalf("no task chip in %q", tt.Texts())
	}
	if tt.HasText(backgroundCommand()) {
		t.Errorf("the command shows before the chip opens in %q", tt.Texts())
	}
	if err := tt.Click(a.text.BackgroundTasks(1)); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(backgroundCommand()) {
		t.Fatalf("no command in the open panel of %q", tt.Texts())
	}
	command, ok := tt.Find(backgroundCommand())
	if !ok {
		t.Fatalf("no command rect in %q", tt.Texts())
	}
	chipInfo, ok := tt.AccessByRole(ui.RoleButton, a.text.BackgroundTasks(1))
	if !ok {
		t.Fatalf("no chip button in %q", tt.Texts())
	}
	chip := chipInfo.Bounds
	if command.Y >= chip.Y {
		t.Errorf("the panel at %v is not above the chip at %v", command, chip)
	}
	if err := tt.Click(a.text.BackgroundStop()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		tt.Frame()
		jobs := manager.Running(conv.ID)
		if len(jobs) == 0 {
			break
		}
		if jobs[0].ID != record.ID || !jobs[0].Stopping {
			t.Fatalf("jobs %+v", jobs)
		}
		if time.Now().After(deadline) {
			t.Fatalf("the command did not stop: %+v", jobs)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// backgroundCommand runs long enough for the list to show it.
func backgroundCommand() string {
	if runtime.GOOS == "windows" {
		return "ping -n 10 127.0.0.1 > NUL"
	}
	return "sleep 10"
}
