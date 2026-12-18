package app

import "testing"

// A reply gate lets one reply start and ignores repeats after it settles.
func TestReplyGate(t *testing.T) {
	var gate replyGate
	attempt, ok := gate.begin()
	if !ok || attempt != 1 {
		t.Fatalf("begin %d %v", attempt, ok)
	}
	if _, ok := gate.begin(); ok {
		t.Error("a sending reply started twice")
	}
	if gate.finish(attempt + 1) {
		t.Error("a wrong attempt finished the reply")
	}
	if !gate.finish(attempt) {
		t.Error("the reply did not finish")
	}
	if _, ok := gate.begin(); ok {
		t.Error("a finished reply started again")
	}
}
