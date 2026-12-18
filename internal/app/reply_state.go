package app

// replyState is one request's reply lifecycle: idle, sending, or answered.
type replyState uint8

const (
	replyIdle replyState = iota
	replySending
	replyDone
)

// replyGate lets one reply start, ignoring repeats until it settles.
type replyGate struct {
	state   replyState
	attempt uint64
}

// begin claims the reply and returns its attempt, or false when it already started.
func (g *replyGate) begin() (uint64, bool) {
	if g.state != replyIdle {
		return 0, false
	}
	g.attempt++
	g.state = replySending
	return g.attempt, true
}

// finish marks the claimed reply answered.
func (g *replyGate) finish(attempt uint64) bool {
	if g.state != replySending || g.attempt != attempt {
		return false
	}
	g.state = replyDone
	return true
}
