package app

import (
	"runtime"
	"strings"
	"testing"

	"lingzhu/internal/agent"
	"lingzhu/internal/job"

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
		OutputPath:     "shell.log",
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
}

// The background task list offers a stop control, which marks the command as stopping.
func TestBackgroundTasksStop(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleUser, Text: "hi", Done: true}}
	manager := job.NewManager(nil, nil)
	defer manager.Close()
	a.jobs = manager
	spec := job.Spec{ConversationID: conv.ID, Command: backgroundCommand(), OutputDir: t.TempDir()}
	run, err := job.NewRun(spec)
	if err != nil {
		t.Fatal(err)
	}
	run.Cmd.Stdout = run.File
	run.Cmd.Stderr = run.File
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
	chip, ok := tt.Find(a.text.BackgroundTasks(1))
	if !ok {
		t.Fatalf("no chip rect in %q", tt.Texts())
	}
	if command.Y >= chip.Y {
		t.Errorf("the panel at %v is not above the chip at %v", command, chip)
	}
	if err := tt.Click(a.text.BackgroundStop()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(a.text.BackgroundStopping()) {
		t.Errorf("no stopping state in %q", tt.Texts())
	}
	jobs := manager.Running(conv.ID)
	if len(jobs) != 1 || !jobs[0].Stopping || jobs[0].ID != record.ID {
		t.Errorf("jobs %+v", jobs)
	}
}

// backgroundCommand runs long enough for the list to show it.
func backgroundCommand() string {
	if runtime.GOOS == "windows" {
		return "ping -n 10 127.0.0.1 > NUL"
	}
	return "sleep 10"
}
