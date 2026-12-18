// Package subagent tracks delegated subagent conversations and background runs.
package subagent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"

	"lingzhu/internal/assistant/agent"
)

// Background tracks one delegated task running detached from its call.
type Background struct {
	ID          string
	ParentID    uint64
	Description string
	Task        string
	CallID      string
	Cancel      context.CancelFunc
	Quiet       bool
}

// Child is one subagent conversation kept by session id so a later call can continue it.
type Child struct {
	Conv     *agent.Conversation
	ParentID uint64
	Busy     bool
}

// ChildInfo is one visible child conversation and its session id.
type ChildInfo struct {
	ID   string
	Conv *agent.Conversation
}

// Outcome says how a cancel request ended.
type Outcome uint8

// Cancel outcomes.
const (
	OutcomeMissing Outcome = iota
	OutcomeCancelled
	OutcomeFinished
)

// Registry holds background runs, child conversations and remembered finished runs.
type Registry struct {
	mu         sync.Mutex
	background map[string]*Background
	children   map[string]*Child
	finished   map[string]uint64
}

// NewRegistry makes an empty subagent registry.
func NewRegistry() *Registry {
	return &Registry{}
}

// Track records a background run by id.
func (r *Registry) Track(rec *Background) {
	r.mu.Lock()
	if r.background == nil {
		r.background = map[string]*Background{}
	}
	r.background[rec.ID] = rec
	r.mu.Unlock()
}

// NewChild keeps a fresh child conversation under id, busy until its first run ends.
func (r *Registry) NewChild(parentID uint64, id string) *agent.Conversation {
	child := agent.NewConversation(0)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.children == nil {
		r.children = map[string]*Child{}
	}
	if len(r.children) >= 256 {
		for other, entry := range r.children {
			if !entry.Busy {
				delete(r.children, other)
				break
			}
		}
	}
	r.children[id] = &Child{Conv: child, ParentID: parentID, Busy: true}
	return child
}

// Take claims an idle child for its next run, or says why it cannot run.
func (r *Registry) Take(parentID uint64, id string) (*agent.Conversation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.children[id]
	if !ok || entry.ParentID != parentID {
		return nil, fmt.Errorf("unknown subagent session %q", id)
	}
	if entry.Busy {
		return nil, fmt.Errorf("subagent %s is still running", id)
	}
	entry.Busy = true
	return entry.Conv, nil
}

// FinishRun marks a child idle again once its run ends, keeping it for follow-ups.
func (r *Registry) FinishRun(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if entry := r.children[id]; entry != nil {
		entry.Busy = false
	}
}

// DropChildren forgets every subagent a deleted conversation spawned.
func (r *Registry) DropChildren(parentID uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, entry := range r.children {
		if entry.ParentID == parentID {
			delete(r.children, id)
		}
	}
}

// Child returns a child conversation under parent, or nil.
func (r *Registry) Child(parentID uint64, id string) *agent.Conversation {
	r.mu.Lock()
	defer r.mu.Unlock()
	if entry, ok := r.children[id]; ok && entry.ParentID == parentID {
		return entry.Conv
	}
	return nil
}

// ChildrenFor copies parent's child conversations.
func (r *Registry) ChildrenFor(parentID uint64) []ChildInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []ChildInfo
	for id, entry := range r.children {
		if entry.ParentID == parentID {
			out = append(out, ChildInfo{ID: id, Conv: entry.Conv})
		}
	}
	return out
}

// RunningFor reports whether a background subagent of parentID is still running.
func (r *Registry) RunningFor(parentID uint64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, rec := range r.background {
		if rec.ParentID == parentID {
			return true
		}
	}
	return false
}

// Finish removes a finished background run, remembers it, and reports whether it was quiet.
func (r *Registry) Finish(rec *Background) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.background, rec.ID)
	quiet := rec.Quiet
	if r.finished == nil {
		r.finished = map[string]uint64{}
	}
	if len(r.finished) >= 256 {
		for id := range r.finished {
			delete(r.finished, id)
			break
		}
	}
	r.finished[rec.ID] = rec.ParentID
	return quiet
}

// Cancel stops one of parentID's background subagents by id and says how it ended.
func (r *Registry) Cancel(parentID uint64, id string) Outcome {
	r.mu.Lock()
	defer r.mu.Unlock()
	if rec := r.background[id]; rec != nil && rec.ParentID == parentID {
		rec.Quiet = true
		rec.Cancel()
		return OutcomeCancelled
	}
	if entry, ok := r.children[id]; ok && entry.ParentID == parentID {
		return OutcomeFinished
	}
	if recorded, ok := r.finished[id]; ok && recorded == parentID {
		return OutcomeFinished
	}
	return OutcomeMissing
}

// QuietFor marks parent's background runs quiet and returns them for cancellation.
func (r *Registry) QuietFor(parentID uint64) []*Background {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []*Background
	for _, rec := range r.background {
		if rec.ParentID == parentID {
			rec.Quiet = true
			out = append(out, rec)
		}
	}
	return out
}

// StopAll clears background runs and returns them for cancellation.
func (r *Registry) StopAll() []*Background {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*Background, 0, len(r.background))
	for _, rec := range r.background {
		out = append(out, rec)
	}
	r.background = map[string]*Background{}
	return out
}

// NewID makes an opaque id for one subagent.
func NewID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "sub_000000000000"
	}
	return "sub_" + hex.EncodeToString(b[:])
}
