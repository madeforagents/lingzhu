package app

import (
	"sync"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/storage/store"
)

// persistKind names one queued database write.
type persistKind uint8

const (
	persistMessage persistKind = iota
	persistStep
	persistBarrier
)

// persistTask is one database write queued off the UI thread.
type persistTask struct {
	kind     persistKind
	convID   uint64
	position int
	message  *agent.Message
	step     *agent.Step
	store    *store.Store
	done     chan struct{}
}

// persistQueue writes snapshots in order on one worker goroutine, coalescing pending writes for the same row.
type persistQueue struct {
	mu      sync.Mutex
	wake    chan struct{}
	pending []persistTask
	started bool
	stopped bool
	wg      sync.WaitGroup
	write   func([]persistTask) error
	report  func(error)
}

// newPersistQueue makes a queue that writes batches with write and reports a failed batch with report.
func newPersistQueue(write func([]persistTask) error, report func(error)) *persistQueue {
	return &persistQueue{
		wake:   make(chan struct{}, 1),
		write:  write,
		report: report,
	}
}

// post queues a write, replacing a pending write for the same message or step.
func (q *persistQueue) post(task persistTask) bool {
	if task.kind == persistBarrier {
		return false
	}
	q.mu.Lock()
	if q.stopped {
		q.mu.Unlock()
		return false
	}
	if n := len(q.pending); n > 0 {
		if merged, ok := mergePersist(q.pending[n-1], task); ok {
			q.pending[n-1] = merged
		} else {
			q.pending = append(q.pending, task)
		}
	} else {
		q.pending = append(q.pending, task)
	}
	if !q.started {
		q.started = true
		q.wg.Add(1)
		go q.run()
	}
	q.mu.Unlock()
	q.signal()
	return true
}

// flush waits until every write queued before it has finished.
func (q *persistQueue) flush() {
	q.mu.Lock()
	if !q.started || q.stopped {
		q.mu.Unlock()
		return
	}
	done := make(chan struct{})
	q.pending = append(q.pending, persistTask{kind: persistBarrier, done: done})
	q.mu.Unlock()
	q.signal()
	<-done
}

// close stops taking writes and waits until queued writes finish.
func (q *persistQueue) close() {
	q.mu.Lock()
	q.stopped = true
	started := q.started
	q.mu.Unlock()
	if !started {
		return
	}
	q.signal()
	q.wg.Wait()
}

func (q *persistQueue) signal() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *persistQueue) run() {
	defer q.wg.Done()
	for {
		q.mu.Lock()
		for len(q.pending) == 0 && !q.stopped {
			q.mu.Unlock()
			<-q.wake
			q.mu.Lock()
		}
		if len(q.pending) == 0 && q.stopped {
			q.mu.Unlock()
			return
		}
		batch := q.pending
		q.pending = nil
		q.mu.Unlock()
		q.writeBatch(batch)
	}
}

// writeBatch writes tasks up to each barrier, reporting a failed batch once.
func (q *persistQueue) writeBatch(batch []persistTask) {
	var writes []persistTask
	flush := func() {
		if len(writes) == 0 {
			return
		}
		if err := q.write(writes); err != nil && q.report != nil {
			q.report(err)
		}
		writes = nil
	}
	for _, task := range batch {
		if task.kind == persistBarrier {
			flush()
			close(task.done)
			continue
		}
		writes = append(writes, task)
	}
	flush()
}

func mergePersist(current, next persistTask) (persistTask, bool) {
	if current.kind != next.kind || current.convID != next.convID || current.store != next.store {
		return persistTask{}, false
	}
	switch current.kind {
	case persistMessage:
		if current.position != next.position {
			return persistTask{}, false
		}
		return next, true
	case persistStep:
		if current.step == nil || next.step == nil || current.step.ID != next.step.ID {
			return persistTask{}, false
		}
		return next, true
	}
	return persistTask{}, false
}

// flushPersist waits for queued snapshot writes before a destructive database change.
func (a *App) flushPersist() {
	if a.persist != nil {
		a.persist.flush()
	}
}

// writePersistBatch writes queued snapshots in one transaction per store.
func (a *App) writePersistBatch(tasks []persistTask) error {
	for len(tasks) > 0 {
		st := tasks[0].store
		var messages []store.MessageSnapshot
		var steps []store.StepSnapshot
		n := 0
		for n < len(tasks) && tasks[n].store == st {
			task := tasks[n]
			switch task.kind {
			case persistMessage:
				messages = append(messages, store.MessageSnapshot{ConversationID: task.convID, Position: task.position, Message: task.message})
			case persistStep:
				steps = append(steps, store.StepSnapshot{ConversationID: task.convID, Step: task.step})
			}
			n++
		}
		if st != nil {
			if err := st.SaveSnapshots(messages, steps); err != nil {
				return err
			}
		}
		tasks = tasks[n:]
	}
	return nil
}

// reportPersistError shows a failed background save in the sidebar on the UI thread.
func (a *App) reportPersistError(err error) {
	a.postEvent(persistFailedEvent{err: err})
}
