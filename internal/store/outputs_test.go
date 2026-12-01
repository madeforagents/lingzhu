package store

import (
	"testing"
	"time"
)

// A kept output is read back by its id, and a cleanup drops only the old ones.
func TestOutputRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	id, err := s.SaveOutput("full output")
	if err != nil {
		t.Fatal(err)
	}
	text, ok, err := s.LoadOutput(id)
	if err != nil || !ok || text != "full output" {
		t.Fatalf("output %q %v %v", text, ok, err)
	}
	if _, ok, err := s.LoadOutput("missing"); err != nil || ok {
		t.Errorf("missing output %v %v", ok, err)
	}
	if err := s.CleanupOutputs(time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.LoadOutput(id); err != nil || ok {
		t.Errorf("output outlived its cleanup: %v %v", ok, err)
	}
}

// A state value survives a database round trip.
func TestStateRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, ok, err := s.LoadState("windowStates"); err != nil || ok {
		t.Fatalf("state before saving: %v %v", ok, err)
	}
	if err := s.SaveState("windowStates", `{"main":{}}`); err != nil {
		t.Fatal(err)
	}
	value, ok, err := s.LoadState("windowStates")
	if err != nil || !ok || value != `{"main":{}}` {
		t.Fatalf("state %q %v %v", value, ok, err)
	}
	if err := s.SaveState("windowStates", `{"main":{"x":1}}`); err != nil {
		t.Fatal(err)
	}
	if value, _, _ := s.LoadState("windowStates"); value != `{"main":{"x":1}}` {
		t.Errorf("state was not replaced: %q", value)
	}
}
