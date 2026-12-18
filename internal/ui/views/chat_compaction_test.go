package views

import (
	"testing"
	"time"
)

// The compaction light travels in over the first 70% of its cycle and rests out of sight after.
func TestCompactionSweepEnvelope(t *testing.T) {
	if got := compactionLight(0); got != 0 {
		t.Errorf("light at start %v", got)
	}
	if got := compactionLight(0.3); got <= 0.2 {
		t.Errorf("light mid-cycle %v", got)
	}
	if got := compactionLight(0.7); got != 0 {
		t.Errorf("light after cycle %v", got)
	}
	if compactionTravel(0) != 0 || compactionTravel(compactionRamp) != 1 {
		t.Errorf("travel runs %v to %v", compactionTravel(0), compactionTravel(compactionRamp))
	}
	if compactionTravel(0.35/compactionRamp) < compactionTravel(0.2/compactionRamp) {
		t.Error("travel went backward")
	}
}

// The label glint warms as the lights land, peaking at 57% of the cycle.
func TestCompactionGlintEnvelope(t *testing.T) {
	if compactionGlint(0.4) != 0 || compactionGlint(0.9) != 0 {
		t.Error("glint shows away from the landing")
	}
	peak := compactionGlint(0.57)
	if peak < 0.74 || peak > 0.76 {
		t.Errorf("glint peak %v", peak)
	}
	if compactionGlint(0.53) <= 0 || compactionGlint(0.7) <= 0 {
		t.Error("glint does not rise and fall")
	}
}

// The cycle phase wraps cleanly around its period.
func TestCompactionCyclePhase(t *testing.T) {
	start := time.Unix(100, 0)
	if got := compactionCyclePhase(start, start); got != 0 {
		t.Errorf("phase at start %v", got)
	}
	half := start.Add(time.Duration(compactionCycle / 2 * float64(time.Second)))
	if got := compactionCyclePhase(half, start); got < 0.49 || got > 0.51 {
		t.Errorf("phase halfway %v", got)
	}
	later := start.Add(time.Duration(compactionCycle * 2.25 * float64(time.Second)))
	if got := compactionCyclePhase(later, start); got < 0.24 || got > 0.26 {
		t.Errorf("phase wrapped %v", got)
	}
}
