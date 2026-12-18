package app

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A burst of progress callbacks shares one UI update without losing work.
func TestCoalescePost(t *testing.T) {
	updates := make(chan struct{}, 4)
	post := coalescePost(func(f func()) {
		f()
		updates <- struct{}{}
	}, 5*time.Millisecond)
	calls := 0
	post(func() { calls++ })
	post(func() { calls++ })
	select {
	case <-updates:
	case <-time.After(time.Second):
		t.Fatal("no coalesced update")
	}
	if calls != 2 {
		t.Fatalf("callbacks %d, want 2", calls)
	}
	select {
	case <-updates:
		t.Fatal("the burst produced more than one update")
	case <-time.After(20 * time.Millisecond):
	}
}

// Background events coalesce adjacent updates for the same row and apply in order.
func TestEventQueueCoalesces(t *testing.T) {
	var mu sync.Mutex
	var applied []queuedTestEvent
	done := make(chan struct{})
	queue := newEventQueue(5*time.Millisecond, func(batch []appEvent, settled func()) {
		defer settled()
		mu.Lock()
		for _, event := range batch {
			event.apply(nil)
			if e, ok := event.(queuedTestEvent); ok {
				applied = append(applied, e)
			}
		}
		mu.Unlock()
		close(done)
	})
	recorder := &testEventRecorder{}
	queue.post(queuedTestEvent{key: "a", value: 1, recorder: recorder})
	queue.post(queuedTestEvent{key: "a", value: 2, recorder: recorder})
	queue.post(queuedTestEvent{key: "b", value: 5, recorder: recorder})
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("no coalesced event batch")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(applied) != 2 || applied[0].key != "a" || applied[0].value != 3 || applied[1].key != "b" || applied[1].value != 5 {
		t.Fatalf("applied %+v", applied)
	}
}

type testEventRecorder struct{}

type queuedTestEvent struct {
	key      string
	value    int
	recorder *testEventRecorder
}

func (e queuedTestEvent) apply(*App) viewScope { return 0 }
func (e queuedTestEvent) merge(next appEvent) (appEvent, bool) {
	n, ok := next.(queuedTestEvent)
	if !ok || n.key != e.key || n.recorder != e.recorder {
		return nil, false
	}
	return queuedTestEvent{key: e.key, value: e.value + n.value, recorder: e.recorder}, true
}

// Background event batches wait for an earlier batch to finish its update.
func TestEventQueuePreservesBatchOrder(t *testing.T) {
	entered := make(chan int, 2)
	finished := make(chan int, 2)
	release := make(chan struct{})
	var batches atomic.Int32
	queue := newEventQueue(5*time.Millisecond, func(batch []appEvent, settled func()) {
		n := int(batches.Add(1))
		entered <- n
		if n == 1 {
			<-release
		}
		settled()
		finished <- n
	})
	defer queue.stop()
	queue.post(queuedTestEvent{key: "one"})
	select {
	case n := <-entered:
		if n != 1 {
			t.Fatalf("batch %d started first", n)
		}
	case <-time.After(time.Second):
		t.Fatal("first batch did not start")
	}
	queue.post(queuedTestEvent{key: "two"})
	select {
	case n := <-entered:
		t.Fatalf("batch %d started before the first finished", n)
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	select {
	case n := <-entered:
		if n != 2 {
			t.Fatalf("second batch is %d", n)
		}
	case <-time.After(time.Second):
		t.Fatal("the second batch did not start")
	}
	for want := 1; want <= 2; want++ {
		select {
		case got := <-finished:
			if got != want {
				t.Fatalf("finished batch %d, want %d", got, want)
			}
		case <-time.After(time.Second):
			t.Fatal("a batch did not finish")
		}
	}
}

// Without a window, background events apply at once and in order.
func TestPostEventRunsWithoutWindow(t *testing.T) {
	a := New()
	var applied []int
	a.postEvent(funcTestEvent(func(*App) { applied = append(applied, 1) }))
	a.postEvent(funcTestEvent(func(*App) { applied = append(applied, 2) }))
	if len(applied) != 2 || applied[0] != 1 || applied[1] != 2 {
		t.Fatalf("applied %v", applied)
	}
}

// A closed app drops background events.
func TestPostEventDropsWhenClosed(t *testing.T) {
	a := New()
	a.closed = true
	called := false
	a.postEvent(funcTestEvent(func(*App) { called = true }))
	if called {
		t.Fatal("closed app applied an event")
	}
}

// Stopping the queue drops events that were still waiting.
func TestEventQueueStopDropsPending(t *testing.T) {
	delivered := make(chan struct{}, 1)
	queue := newEventQueue(5*time.Millisecond, func(_ []appEvent, settled func()) {
		settled()
		delivered <- struct{}{}
	})
	queue.post(queuedTestEvent{key: "one"})
	queue.stop()
	queue.post(queuedTestEvent{key: "two"})
	select {
	case <-delivered:
		t.Fatal("stopped queue delivered an event")
	case <-time.After(30 * time.Millisecond):
	}
}

type funcTestEvent func(*App)

func (e funcTestEvent) apply(a *App) viewScope {
	e(a)
	return 0
}

// A later batch cannot submit before an earlier batch finishes its update.
func TestCoalescePostPreservesBatchOrder(t *testing.T) {
	entered := make(chan int, 2)
	order := make(chan int, 2)
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	var batch atomic.Int32
	post := coalescePost(func(f func()) {
		f()
		n := int(batch.Add(1))
		entered <- n
		if n == 1 {
			<-release
		}
		order <- n
	}, 5*time.Millisecond)
	post(func() {})
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("first batch did not start")
	}
	post(func() {})
	select {
	case n := <-entered:
		t.Fatalf("batch %d started before the first update finished", n)
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	select {
	case n := <-entered:
		if n != 2 {
			t.Fatalf("second batch is %d", n)
		}
	case <-time.After(time.Second):
		t.Fatal("second batch did not start")
	}
	for want := 1; want <= 2; want++ {
		select {
		case got := <-order:
			if got != want {
				t.Fatalf("update order %d, want %d", got, want)
			}
		case <-time.After(time.Second):
			t.Fatal("an update did not finish")
		}
	}
}
