// Package pending holds requests waiting for the user, one at a time.
package pending

// Queue keeps one request open and the rest waiting. It is touched on the UI thread only.
type Queue[T any] struct {
	current *T
	waiting []*T
}

// Enqueue adds p behind the open request, or opens it when none waits.
func (q *Queue[T]) Enqueue(p *T) {
	if q.current == nil {
		q.current = p
		return
	}
	q.waiting = append(q.waiting, p)
}

// Remove drops p, opening the next waiting request when p was open.
func (q *Queue[T]) Remove(p *T) {
	if q.current == p {
		q.current = nil
		q.next()
		return
	}
	for i, waiting := range q.waiting {
		if waiting == p {
			q.waiting = append(q.waiting[:i], q.waiting[i+1:]...)
			return
		}
	}
}

// Take closes the open request and opens the next one.
func (q *Queue[T]) Take() *T {
	p := q.current
	q.current = nil
	q.next()
	return p
}

// Current returns the open request, or nil when none waits.
func (q *Queue[T]) Current() *T {
	return q.current
}

// next opens the first waiting request.
func (q *Queue[T]) next() {
	if q.current != nil || len(q.waiting) == 0 {
		return
	}
	q.current = q.waiting[0]
	q.waiting = q.waiting[1:]
}
