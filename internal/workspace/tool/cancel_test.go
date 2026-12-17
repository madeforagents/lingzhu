package tool

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/workspace/job"
)

// backgroundShellID reads the shell ID a background notice names.
func backgroundShellID(t *testing.T, output string) string {
	t.Helper()
	_, rest, ok := strings.Cut(output, "shell ID: ")
	if !ok {
		t.Fatalf("notice %q has no shell ID", output)
	}
	id, _, _ := strings.Cut(rest, ")")
	return id
}

// Cancelling a background shell command stops it and sends no background report.
func TestCancelShellJob(t *testing.T) {
	env := testEnv(t)
	env.ConversationID = 7
	done := make(chan job.Record, 1)
	manager := job.NewManager(nil, func(record job.Record) { done <- record })
	defer manager.Close()
	env.Jobs = manager
	started, err := (Shell{}).Run(context.Background(), []byte(`{"command":"`+longCommand()+`","background":true}`), env)
	if err != nil {
		t.Fatal(err)
	}
	id := backgroundShellID(t, started.Output)
	result := runTool(t, Cancel{}, env, cancelInput{IDs: []string{id, id, "job_missing"}})
	want := "Cancelled " + id + ".\nNo running background work with id job_missing."
	if result.Output != want {
		t.Errorf("output %q, want %q", result.Output, want)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		record, ok := manager.Get(id)
		if ok && record.Status == job.Canceled {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %s never ended as canceled: %+v ok %v", id, record, ok)
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case record := <-done:
		t.Errorf("quiet cancel still reported %+v", record)
	case <-time.After(300 * time.Millisecond):
	}
}

// Cancelling a command that already finished says so.
func TestCancelFinishedJob(t *testing.T) {
	env := testEnv(t)
	env.ConversationID = 7
	done := make(chan job.Record, 1)
	env.Jobs = job.NewManager(nil, func(record job.Record) { done <- record })
	started, err := (Shell{}).Run(context.Background(), []byte(`{"command":"echo hi","background":true}`), env)
	if err != nil {
		t.Fatal(err)
	}
	id := backgroundShellID(t, started.Output)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the command never reported")
	}
	result := runTool(t, Cancel{}, env, cancelInput{IDs: []string{id}})
	if result.Output != id+" had already finished." {
		t.Errorf("output %q", result.Output)
	}
}

// Another conversation's job reads as missing and keeps running.
func TestCancelOtherConversationJob(t *testing.T) {
	env := testEnv(t)
	env.ConversationID = 7
	manager := job.NewManager(nil, nil)
	defer manager.Close()
	env.Jobs = manager
	started, err := (Shell{}).Run(context.Background(), []byte(`{"command":"`+longCommand()+`","background":true}`), env)
	if err != nil {
		t.Fatal(err)
	}
	id := backgroundShellID(t, started.Output)
	other := env
	other.ConversationID = 8
	result := runTool(t, Cancel{}, other, cancelInput{IDs: []string{id}})
	if result.Output != "No running background work with id "+id+"." {
		t.Errorf("output %q", result.Output)
	}
	if record, ok := manager.Get(id); !ok || record.Status != job.Running {
		t.Errorf("job after foreign cancel %+v ok %v", record, ok)
	}
}

// The subagent handler answers for background subagents by id.
func TestCancelSubagentHandler(t *testing.T) {
	env := testEnv(t)
	env.CancelSubagent = func(id string) CancelOutcome {
		switch id {
		case "sub_run":
			return OutcomeCancelled
		case "sub_done":
			return OutcomeFinished
		default:
			return OutcomeMissing
		}
	}
	result := runTool(t, Cancel{}, env, cancelInput{IDs: []string{"sub_run", "sub_done", "sub_none"}})
	want := "Cancelled sub_run.\nsub_done had already finished.\nNo running background work with id sub_none."
	if result.Output != want {
		t.Errorf("output %q, want %q", result.Output, want)
	}
	requests, err := (Cancel{}).Requests(json.RawMessage(`{"ids":["sub_run"]}`), env)
	if err != nil || requests != nil {
		t.Errorf("requests %+v err %v", requests, err)
	}
}

// Without background work to cancel, the tool refuses and bad ids are refused.
func TestCancelUnavailableAndInvalid(t *testing.T) {
	env := testEnv(t)
	if _, err := (Cancel{}).Run(context.Background(), json.RawMessage(`{"ids":["job_x"]}`), env); err == nil || !strings.Contains(err.Error(), "not available") {
		t.Errorf("unhandled cancel err %v", err)
	}
	manager := job.NewManager(nil, nil)
	defer manager.Close()
	env.Jobs = manager
	if _, err := (Cancel{}).Run(context.Background(), json.RawMessage(`{}`), env); err == nil || !strings.Contains(err.Error(), "at least one") {
		t.Errorf("empty ids err %v", err)
	}
	if _, err := (Cancel{}).Run(context.Background(), json.RawMessage(`{"ids":["  "]}`), env); err == nil {
		t.Error("blank ids ran")
	}
}

// A batch can cancel a background job by id mid-chain.
func TestCancelInsideBatch(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	manager := job.NewManager(nil, nil)
	defer manager.Close()
	runtime.SetJobs(manager, 7)
	args := batchArguments(t, batchItem("cancel", map[string]any{"ids": []string{"job_missing"}}))
	result, err := runtime.Execute(context.Background(), agent.ToolCall{ID: "call_batch", Name: "batch", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "[1/1] cancel: ok") || !strings.Contains(result.Output, "No running background work with id job_missing.") {
		t.Errorf("batch output %q", result.Output)
	}
}
