package app

import (
	"testing"

	"github.com/egoist/mygo"
)

// The window states are kept in the database, so the app's data is one file.
func TestWindowStatesInStore(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	states, err := a.LoadWindowStates()
	if err != nil || len(states) != 0 {
		t.Fatalf("states before saving: %v %v", states, err)
	}
	want := map[string]mygo.WindowState{"main": {X: 10, Y: 20, Width: 1000, Height: 700}}
	if err := a.SaveWindowStates(want); err != nil {
		t.Fatal(err)
	}
	got, err := a.LoadWindowStates()
	if err != nil {
		t.Fatal(err)
	}
	if got["main"] != want["main"] {
		t.Errorf("state %+v, want %+v", got["main"], want["main"])
	}
}

// Without a database the window states are not kept, and the window opens with its options.
func TestWindowStatesWithoutStore(t *testing.T) {
	a := New()
	if _, err := a.LoadWindowStates(); err == nil {
		t.Error("a window state was read without a store")
	}
	if err := a.SaveWindowStates(map[string]mygo.WindowState{"main": {Width: 1}}); err == nil {
		t.Error("a window state was saved without a store")
	}
}
