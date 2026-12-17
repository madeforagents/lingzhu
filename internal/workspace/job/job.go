// Package job runs shell commands in the background and reports how they end.
package job

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Status is how a background command ended.
type Status string

// The states a background command can be in.
const (
	Running     Status = "running"
	Done        Status = "done"
	Failed      Status = "failed"
	Canceled    Status = "canceled"
	TimedOut    Status = "timed_out"
	Interrupted Status = "interrupted"
)

// Record is one background command, as stored and reported.
type Record struct {
	ID             string
	ConversationID uint64
	// CallID is the model call that started the command, so its notice can reveal that call.
	CallID      string
	Command     string
	Workdir     string
	OutputID    string
	PID         int
	Status      Status
	ExitCode    int
	Error       string
	StartedAt   int64
	CompletedAt int64
	Notified    bool
	// Stopping says a running command was asked to stop and has not ended yet.
	Stopping bool
	// Preview is the tail of the output read when the command ends; it is not stored.
	Preview string
}

// Store keeps job records across launches.
type Store interface {
	SaveJob(Record) error
	FinishJob(Record) error
	LoadJobs() ([]Record, error)
	// SaveOutput keeps a command's full output and returns the id it is named by.
	SaveOutput(text string) (string, error)
}

// Spec describes one command to run.
type Spec struct {
	ConversationID uint64
	// CallID is the model call that started the command.
	CallID  string
	Command string
	Workdir string
	Env     []string
}

// Run is a prepared command and the buffer its output streams to.
type Run struct {
	ID  string
	Cmd *exec.Cmd
	Out *Output
}

// NewRun prepares a command and its output buffer without starting it.
func NewRun(spec Spec) (*Run, error) {
	command := strings.TrimSpace(spec.Command)
	if command == "" {
		return nil, errors.New("command must not be empty")
	}
	cmd := shellCommand(command)
	cmd.Dir = spec.Workdir
	cmd.Env = append(os.Environ(), spec.Env...)
	configure(cmd)
	out := newOutput(maxOutputBytes)
	cmd.Stdout, cmd.Stderr = out, out
	return &Run{ID: newID(), Cmd: cmd, Out: out}, nil
}

// Start starts the command and returns a channel that reports its exit.
func (r *Run) Start() (<-chan error, error) {
	if err := r.Cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() {
		done <- r.Cmd.Wait()
	}()
	return done, nil
}

// Manager owns the background commands and reports each one when it ends.
type Manager struct {
	mu     sync.Mutex
	store  Store
	onDone func(Record)
	jobs   map[string]*active
	closed bool
}

type active struct {
	record    Record
	cmd       *exec.Cmd
	notify    bool
	quiet     bool
	stop      Status
	stopError string
	timer     *time.Timer
	killTimer *time.Timer
	finished  bool
}

const (
	// stopGrace is how long a stopped command has to exit before it is killed.
	stopGrace = 3 * time.Second
	// previewBytes is how much of the end of the output a notification carries.
	previewBytes = 16 * 1024
)

// NewManager makes a manager, persisting through store and reporting through onDone.
func NewManager(store Store, onDone func(Record)) *Manager {
	return &Manager{store: store, onDone: onDone, jobs: map[string]*active{}}
}

// Adopt starts tracking a command that has already been started.
func (m *Manager) Adopt(spec Spec, run *Run, done <-chan error, timeout time.Duration) (Record, error) {
	record := Record{
		ID:             run.ID,
		ConversationID: spec.ConversationID,
		CallID:         spec.CallID,
		Command:        spec.Command,
		Workdir:        spec.Workdir,
		OutputID:       "",
		Status:         Running,
		StartedAt:      time.Now().UnixMilli(),
	}
	if run.Cmd.Process != nil {
		record.PID = run.Cmd.Process.Pid
	}
	if m.store != nil {
		if err := m.store.SaveJob(record); err != nil {
			return Record{}, err
		}
	}
	item := &active{record: record, cmd: run.Cmd, notify: true}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		kill(run.Cmd)
		return Record{}, errors.New("the app is closing")
	}
	m.jobs[record.ID] = item
	if timeout > 0 {
		item.timer = time.AfterFunc(timeout, func() {
			m.stop(record.ID, TimedOut, fmt.Sprintf("command timed out after %s", timeout))
		})
	}
	m.mu.Unlock()
	go m.wait(record.ID, run, done)
	return record, nil
}

// wait records how a command ended and reports it once.
func (m *Manager) wait(id string, run *Run, done <-chan error) {
	err := <-done
	text := run.Out.String()
	outputID := ""
	if m.store != nil {
		if kept, saveErr := m.store.SaveOutput(text); saveErr == nil {
			outputID = kept
		}
	}
	m.mu.Lock()
	item := m.jobs[id]
	if item == nil {
		m.mu.Unlock()
		return
	}
	if item.timer != nil {
		item.timer.Stop()
	}
	if item.killTimer != nil {
		item.killTimer.Stop()
	}
	record := item.record
	record.CompletedAt = time.Now().UnixMilli()
	record.Stopping = false
	if item.stop != "" {
		record.Status = item.stop
		record.Error = item.stopError
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			record.ExitCode = exit.ExitCode()
		}
	} else if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			record.Status = Done
			record.ExitCode = exit.ExitCode()
		} else {
			record.Status = Failed
			record.Error = err.Error()
		}
	} else {
		record.Status = Done
	}
	record.Notified = true
	record.Preview = previewText(text)
	record.OutputID = outputID
	item.record = record
	item.finished = true
	closed := m.closed
	notify := item.notify && !item.quiet
	m.mu.Unlock()
	if m.store != nil && !closed {
		_ = m.store.FinishJob(record)
	}
	if !closed && notify && m.onDone != nil {
		m.onDone(record)
	}
}

func (m *Manager) stop(id string, status Status, reason string) {
	m.mu.Lock()
	item := m.jobs[id]
	if item == nil || item.finished || item.stop != "" {
		m.mu.Unlock()
		return
	}
	item.stop = status
	item.stopError = reason
	item.record.Stopping = true
	if item.timer != nil {
		item.timer.Stop()
	}
	cmd := item.cmd
	item.killTimer = time.AfterFunc(stopGrace, func() {
		kill(cmd)
	})
	m.mu.Unlock()
	terminate(cmd)
}

// Stop asks a running command to stop, then kills it after the grace period.
func (m *Manager) Stop(id, reason string) {
	m.stop(id, Canceled, reason)
}

// CancelOutcome is how a request to cancel one background command ends.
type CancelOutcome uint8

// The outcomes a cancellation request can report.
const (
	CancelMissing CancelOutcome = iota
	CancelFinished
	CancelStopped
)

// StopQuiet asks one of a conversation's running commands to stop without reporting it afterwards, and says how the request ended.
func (m *Manager) StopQuiet(id string, conversationID uint64, reason string) CancelOutcome {
	m.mu.Lock()
	item := m.jobs[id]
	if item == nil || item.record.ConversationID != conversationID {
		m.mu.Unlock()
		return CancelMissing
	}
	if item.finished || item.stop != "" {
		m.mu.Unlock()
		return CancelFinished
	}
	item.quiet = true
	item.stop = Canceled
	item.stopError = reason
	item.record.Stopping = true
	if item.timer != nil {
		item.timer.Stop()
	}
	cmd := item.cmd
	item.killTimer = time.AfterFunc(stopGrace, func() {
		kill(cmd)
	})
	m.mu.Unlock()
	terminate(cmd)
	return CancelStopped
}

// Running returns the commands a conversation still runs, oldest first.
func (m *Manager) Running(conversationID uint64) []Record {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	var out []Record
	for _, item := range m.jobs {
		if item.finished || item.record.ConversationID != conversationID {
			continue
		}
		out = append(out, item.record)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt < out[j].StartedAt })
	return out
}

// Close stops every command the manager still runs, as the app quits.
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	commands := make([]*exec.Cmd, 0, len(m.jobs))
	for _, item := range m.jobs {
		if item.finished {
			continue
		}
		if item.timer != nil {
			item.timer.Stop()
		}
		if item.killTimer != nil {
			item.killTimer.Stop()
		}
		if item.stop == "" {
			item.stop = Interrupted
			item.stopError = "the app stopped before the command finished"
		}
		commands = append(commands, item.cmd)
	}
	m.mu.Unlock()
	for _, cmd := range commands {
		kill(cmd)
	}
}

// Recover marks commands a previous launch left running as interrupted.
func (m *Manager) Recover() {
	if m.store == nil {
		return
	}
	records, err := m.store.LoadJobs()
	if err != nil {
		return
	}
	for _, record := range records {
		if record.Status != Running {
			continue
		}
		record.Status = Interrupted
		record.Error = "the app stopped before the command finished"
		record.CompletedAt = time.Now().UnixMilli()
		_ = m.store.FinishJob(record)
	}
}

// Get returns a job the manager still knows.
func (m *Manager) Get(id string) (Record, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.jobs[id]
	if !ok {
		return Record{}, false
	}
	return item.record, true
}

// shellCommand runs a command through the platform's shell.
func shellCommand(command string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.Command("cmd", "/C", command)
	}
	return exec.Command("sh", "-c", command)
}

// newID makes an opaque id for one background command.
func newID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("job_%d", time.Now().UnixNano())
	}
	return "job_" + hex.EncodeToString(b[:])
}

// Kill stops a command and its children now.
func Kill(cmd *exec.Cmd) {
	kill(cmd)
}
