package tool

import (
	"context"
	"encoding/json"
	"runtime"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/job"
)

// A background shell call returns at once and its job reports when the command ends.
func TestShellBackground(t *testing.T) {
	env := testEnv(t)
	env.OutputDir = t.TempDir()
	done := make(chan job.Record, 1)
	env.Jobs = job.NewManager(nil, func(record job.Record) { done <- record })
	input := json.RawMessage(`{"command":"echo hi","background":true}`)
	result, err := (Shell{}).Run(context.Background(), input, env)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "running in the background") {
		t.Errorf("notice %q", result.Output)
	}
	select {
	case record := <-done:
		if record.Status != job.Done || !strings.Contains(record.Preview, "hi") {
			t.Errorf("record %+v", record)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the background command did not report")
	}
}

// A window without a job manager cannot run a command in the background.
func TestShellBackgroundUnavailable(t *testing.T) {
	env := testEnv(t)
	input := json.RawMessage(`{"command":"echo hi","background":true}`)
	if _, err := (Shell{}).Run(context.Background(), input, env); err == nil {
		t.Fatal("background command ran without a manager")
	}
}

// A foreground command still running at its timeout keeps running in the background.
func TestShellTimeoutMovesToBackground(t *testing.T) {
	env := testEnv(t)
	env.OutputDir = t.TempDir()
	manager := job.NewManager(nil, nil)
	defer manager.Close()
	env.Jobs = manager
	input := json.RawMessage(`{"command":"` + longCommand() + `","timeout":100}`)
	result, err := (Shell{}).Run(context.Background(), input, env)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "moved to the background") {
		t.Errorf("notice %q", result.Output)
	}
}

// longCommand runs long enough for a timeout to move it to the background.
func longCommand() string {
	if runtime.GOOS == "windows" {
		return "ping -n 10 127.0.0.1 > NUL"
	}
	return "sleep 10"
}
