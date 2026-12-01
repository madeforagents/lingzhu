// Package job runs shell commands in the background and reports how they end.
package job

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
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
	OutputPath  string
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
}

// Spec describes one command to run.
type Spec struct {
	ConversationID uint64
	// CallID is the model call that started the command.
	CallID    string
	Command   string
	Workdir   string
	OutputDir string
	Env       []string
}

// Run is a prepared command and the file its output streams to.
type Run struct {
	ID   string
	Cmd  *exec.Cmd
	File *os.File
	Path string
	temp bool
}

// NewRun prepares a command and its output file without starting it.
func NewRun(spec Spec) (*Run, error) {
	command := strings.TrimSpace(spec.Command)
	if command == "" {
		return nil, errors.New("command must not be empty")
	}
	id := newID()
	file, path, temp, err := createOutput(spec.OutputDir, id)
	if err != nil {
		return nil, err
	}
	cmd := shellCommand(command)
	cmd.Dir = spec.Workdir
	cmd.Env = append(os.Environ(), spec.Env...)
	configure(cmd)
	return &Run{ID: id, Cmd: cmd, File: file, Path: path, temp: temp}, nil
}

// Start starts the command and returns a channel that reports its exit.
func (r *Run) Start() (<-chan error, error) {
	if err := r.Cmd.Start(); err != nil {
		r.Remove()
		return nil, err
	}
	done := make(chan error, 1)
	go func() {
		done <- r.Cmd.Wait()
	}()
	return done, nil
}

// Close closes the output file and removes it when it was temporary.
func (r *Run) Close() {
	if r.File != nil {
		_ = r.File.Close()
		r.File = nil
	}
	if r.temp {
		_ = os.Remove(r.Path)
		r.temp = false
	}
}

// Remove closes the output file and deletes it.
func (r *Run) Remove() {
	r.Close()
	if r.Path != "" {
		_ = os.Remove(r.Path)
	}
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
		OutputPath:     run.Path,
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
	if run.File != nil {
		_ = run.File.Close()
		run.File = nil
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
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			record.ExitCode = exit.ExitCode()
		}
	} else if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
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
	record.Preview = preview(run.Path)
	item.record = record
	item.finished = true
	closed := m.closed
	m.mu.Unlock()
	if m.store != nil && !closed {
		_ = m.store.FinishJob(record)
	}
	if !closed && item.notify && m.onDone != nil {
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

// Cleanup removes saved outputs older than maxAge.
func Cleanup(dir string, maxAge time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-maxAge)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		matched, _ := filepath.Match("shell-*.log", entry.Name())
		if !matched {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.Remove(filepath.Join(dir, entry.Name()))
	}
}

// createOutput makes the file a command's output streams to.
func createOutput(dir, id string) (*os.File, string, bool, error) {
	if dir == "" {
		file, err := os.CreateTemp("", "lingzhu-shell-*.log")
		if err != nil {
			return nil, "", false, err
		}
		return file, file.Name(), true, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, "", false, err
	}
	path := filepath.Join(dir, "shell-"+id+".log")
	file, err := os.Create(path)
	if err != nil {
		return nil, "", false, err
	}
	return file, path, false, nil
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

// Preview reads the end of a command's output file, without terminal escape codes.
func Preview(path string) string {
	return preview(path)
}

// preview reads the end of a command's output, without terminal escape codes.
func preview(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return ""
	}
	if info.Size() <= previewBytes {
		data, _ := io.ReadAll(file)
		return sanitizeOutput(string(data))
	}
	if _, err := file.Seek(info.Size()-previewBytes, io.SeekStart); err != nil {
		return ""
	}
	data, _ := io.ReadAll(file)
	if cut := bytes.IndexByte(data, '\n'); cut >= 0 && cut+1 < len(data) {
		data = data[cut+1:]
	}
	return "(output truncated)\n" + sanitizeOutput(string(data))
}
