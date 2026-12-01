package job

import (
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// memoryStore keeps jobs and their outputs in memory for a test.
type memoryStore struct {
	mu      sync.Mutex
	records map[string]Record
	outputs map[string]string
	next    int
}

func newMemoryStore() *memoryStore {
	return &memoryStore{records: map[string]Record{}, outputs: map[string]string{}}
}

func (s *memoryStore) SaveJob(record Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records[record.ID] = record
	return nil
}

func (s *memoryStore) FinishJob(record Record) error {
	return s.SaveJob(record)
}

func (s *memoryStore) LoadJobs() ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Record, 0, len(s.records))
	for _, record := range s.records {
		out = append(out, record)
	}
	return out, nil
}

// SaveOutput keeps a command's output under an id of the store's making.
func (s *memoryStore) SaveOutput(text string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	id := "out_" + itoa(s.next)
	s.outputs[id] = text
	return id, nil
}

// Output returns the text kept under id.
func (s *memoryStore) Output(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.outputs[id]
}

// A background command reports its output and exit when it ends.
func TestBackgroundCommandReports(t *testing.T) {
	store := newMemoryStore()
	done := make(chan Record, 1)
	manager := NewManager(store, func(record Record) { done <- record })
	spec := Spec{Command: "echo hello"}
	run, err := NewRun(spec)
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
	select {
	case final := <-done:
		if final.Status != Done || final.ExitCode != 0 {
			t.Errorf("final %+v", final)
		}
		if !strings.Contains(final.Preview, "hello") {
			t.Errorf("preview %q", final.Preview)
		}
		if final.OutputID == "" || !strings.Contains(store.Output(final.OutputID), "hello") {
			t.Errorf("kept output %q of %q", final.OutputID, store.Output(final.OutputID))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the command did not report")
	}
	if got, ok := manager.Get(record.ID); !ok || got.Status != Done {
		t.Errorf("stored job %+v", got)
	}
}

// A background command stopped at its timeout reports as timed out.
func TestBackgroundCommandTimesOut(t *testing.T) {
	done := make(chan Record, 1)
	manager := NewManager(nil, func(record Record) { done <- record })
	spec := Spec{Command: sleepCommand()}
	run, err := NewRun(spec)
	if err != nil {
		t.Fatal(err)
	}
	exit, err := run.Start()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Adopt(spec, run, exit, 100*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	select {
	case final := <-done:
		if final.Status != TimedOut {
			t.Errorf("status %q error %q", final.Status, final.Error)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("the command did not stop")
	}
}

// A launch marks commands left running by the previous launch as interrupted.
func TestRecoverMarksRunningInterrupted(t *testing.T) {
	store := newMemoryStore()
	store.records["job_1"] = Record{ID: "job_1", Status: Running, StartedAt: 1}
	manager := NewManager(store, nil)
	manager.Recover()
	records, _ := store.LoadJobs()
	if len(records) != 1 || records[0].Status != Interrupted || records[0].CompletedAt == 0 {
		t.Errorf("records %+v", records)
	}
}

// Running lists only a conversation's active commands, and a stop shows before the command exits.
func TestRunningAndStop(t *testing.T) {
	done := make(chan Record, 1)
	manager := NewManager(nil, func(record Record) { done <- record })
	defer manager.Close()
	spec := Spec{ConversationID: 7, CallID: "call_1", Command: sleepCommand()}
	run, err := NewRun(spec)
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
	jobs := manager.Running(7)
	if len(jobs) != 1 || jobs[0].ID != record.ID {
		t.Fatalf("running %+v", jobs)
	}
	if jobs[0].CallID != "call_1" {
		t.Errorf("call ID %q", jobs[0].CallID)
	}
	if len(manager.Running(8)) != 0 {
		t.Error("another conversation lists the command")
	}
	manager.Stop(record.ID, "test")
	jobs = manager.Running(7)
	if len(jobs) != 1 || !jobs[0].Stopping {
		t.Fatalf("stopping %+v", jobs)
	}
	select {
	case final := <-done:
		if final.Status != Canceled {
			t.Errorf("final %+v", final)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("the command did not stop")
	}
	if len(manager.Running(7)) != 0 {
		t.Error("a finished command is still running")
	}
}

// sleepCommand waits long enough for a timeout to stop it.
func sleepCommand() string {
	if runtime.GOOS == "windows" {
		return "ping -n 10 127.0.0.1 > NUL"
	}
	return "sleep 10"
}

// itoa writes n in decimal.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	out := ""
	for n > 0 {
		out = string(rune('0'+n%10)) + out
		n /= 10
	}
	return out
}
