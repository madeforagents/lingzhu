package app

import (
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
