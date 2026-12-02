package app

import (
	"sync"
	"time"
)

// postFor returns how a conversation's replies reach the view. Nothing reaches a closed app, so a reply that lands after the window went away cannot touch the state.
func (a *App) postFor() func(func()) {
	update := a.post()
	if update == nil {
		return nil
	}
	return coalescePost(func(f func()) {
		update(func() {
			if a.closed {
				return
			}
			f()
		})
	}, 16*time.Millisecond)
}

// coalescePost batches a burst of callbacks into one update on the UI thread.
func coalescePost(update func(func()), delay time.Duration) func(func()) {
	var mu sync.Mutex
	var pending []func()
	var timer *time.Timer
	var flushing bool
	var flush func()
	flush = func() {
		mu.Lock()
		batch := pending
		pending = nil
		timer = nil
		flushing = true
		mu.Unlock()
		update(func() {
			for _, callback := range batch {
				callback()
			}
		})
		mu.Lock()
		flushing = false
		if len(pending) > 0 {
			timer = time.AfterFunc(delay, flush)
		}
		mu.Unlock()
	}
	return func(f func()) {
		mu.Lock()
		pending = append(pending, f)
		if timer == nil && !flushing {
			timer = time.AfterFunc(delay, flush)
		}
		mu.Unlock()
	}
}

// post returns how a reply reaches the view: through the window when there is one, and at once in tests.
func (a *App) post() func(func()) {
	if a.Win == nil {
		return nil
	}
	return a.Win.Update
}

// invalidate asks for a frame when a window is open and the app has not closed.
func (a *App) invalidate() {
	if a.Win != nil && !a.closed {
		a.Win.Invalidate()
	}
}

// update runs f on the UI thread, or at once when there is no window.
func (a *App) update(f func()) {
	if a.closed {
		return
	}
	if a.Win == nil {
		f()
		return
	}
	a.Win.Update(f)
}
