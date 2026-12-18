package app

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
)

func messageTask(convID uint64, position int, text string) persistTask {
	return persistTask{kind: persistMessage, convID: convID, position: position, message: &agent.Message{ID: uint64(position + 1), Text: text}}
}

func stepTask(convID uint64, id, model string) persistTask {
	return persistTask{kind: persistStep, convID: convID, step: &agent.Step{ID: id, Model: model}}
}

// Pending writes coalesce per message or step, keep their order, and flush at a barrier.
func TestPersistQueueCoalescesAndFlushes(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var mu sync.Mutex
	var batches [][]persistTask
	queue := newPersistQueue(func(batch []persistTask) error {
		mu.Lock()
		batches = append(batches, append([]persistTask(nil), batch...))
		first := len(batches) == 1
		mu.Unlock()
		if first {
			close(started)
			<-release
		}
		return nil
	}, nil)
	queue.post(messageTask(1, 0, "first"))
	<-started
	queue.post(messageTask(1, 0, "stale"))
	queue.post(messageTask(1, 0, "latest"))
	queue.post(stepTask(1, "s1", "old"))
	queue.post(stepTask(1, "s1", "new"))
	flushed := make(chan struct{})
	go func() {
		queue.flush()
		close(flushed)
	}()
	close(release)
	select {
	case <-flushed:
	case <-time.After(time.Second):
		t.Fatal("flush did not return")
	}
	queue.close()
	mu.Lock()
	defer mu.Unlock()
	if len(batches) != 2 {
		t.Fatalf("batches %+v", batches)
	}
	if len(batches[1]) != 2 || batches[1][0].message.Text != "latest" || batches[1][1].step.Model != "new" {
		t.Fatalf("second batch %+v", batches[1])
	}
}

// Errors are reported once per failed batch and close drains pending writes.
func TestPersistQueueReportsAndCloses(t *testing.T) {
	var writes atomic.Int32
	var mu sync.Mutex
	var reports []error
	queue := newPersistQueue(func([]persistTask) error {
		writes.Add(1)
		return errors.New("disk full")
	}, func(err error) {
		mu.Lock()
		reports = append(reports, err)
		mu.Unlock()
	})
	queue.post(messageTask(1, 0, "a"))
	queue.post(stepTask(1, "s1", "m"))
	queue.flush()
	if writes.Load() == 0 {
		t.Fatal("no write attempted")
	}
	mu.Lock()
	if len(reports) == 0 {
		t.Error("failed batch was not reported")
	}
	mu.Unlock()
	queue.close()

	var drained atomic.Int32
	var drainedMu sync.Mutex
	var drainedTasks []persistTask
	closing := newPersistQueue(func(batch []persistTask) error {
		drainedMu.Lock()
		drainedTasks = append(drainedTasks, batch...)
		drainedMu.Unlock()
		drained.Add(int32(len(batch)))
		return nil
	}, nil)
	closing.post(messageTask(2, 0, "one"))
	closing.post(messageTask(2, 1, "two"))
	closing.close()
	if drained.Load() != 2 {
		t.Errorf("close drained %d tasks, want 2", drained.Load())
	}
	if closing.post(messageTask(2, 2, "three")) {
		t.Error("closed queue accepted a write")
	}
	drainedMu.Lock()
	if len(drainedTasks) != 2 || drainedTasks[0].message.Text != "one" || drainedTasks[1].message.Text != "two" {
		t.Errorf("drained %+v", drainedTasks)
	}
	drainedMu.Unlock()
}

// A flush with no queued write returns at once.
func TestPersistQueueFlushWhenIdle(t *testing.T) {
	queue := newPersistQueue(func([]persistTask) error { return nil }, nil)
	queue.flush()
	queue.close()
}
