package pending

import "testing"

// A queue opens one request at a time and opens the next when the open one is taken.
func TestQueueOrder(t *testing.T) {
	var q Queue[string]
	first, second := "first", "second"
	q.Enqueue(&first)
	q.Enqueue(&second)
	if q.Current() != &first {
		t.Fatalf("current %v", q.Current())
	}
	if got := q.Take(); got != &first {
		t.Fatalf("took %v", got)
	}
	if q.Current() != &second {
		t.Fatalf("next %v", q.Current())
	}
	q.Remove(&second)
	if q.Current() != nil {
		t.Fatalf("current %v after remove", q.Current())
	}
}
