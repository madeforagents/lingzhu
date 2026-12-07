package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The view reads signals only where bindings follow them, and writes them in handlers.
func TestViewReactiveHealth(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	tt.Type("hello")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Errorf("signals read outside a binding: %v", reads)
	}
	if writes := tt.OwnedWrites(); len(writes) > 0 {
		t.Errorf("signals written outside a handler: %v", writes)
	}
	if effects := tt.StaticEffects(); len(effects) > 0 {
		t.Errorf("effects that never run again: %v", effects)
	}
}
