package viewmodel

import (
	"slices"
	"strings"

	"lingzhu/internal/assistant/agent"
)

// Projection keeps a conversation's rows and mutable message views between updates.
type Projection struct {
	initialized bool
	layout      uint64
	rows        []Row
	views       map[uint64]*Message
	shapes      map[uint64]uint64
	sources     map[uint64]*agent.Message
}

// Update brings the projection up to date with conv and reports its rows, the message IDs whose views changed, and whether the rows were rebuilt.
func (p *Projection) Update(conv *agent.Conversation, separate bool) (rows []Row, changed []uint64, structural bool) {
	if p.views == nil {
		p.views = map[uint64]*Message{}
		p.shapes = map[uint64]uint64{}
		p.sources = map[uint64]*agent.Message{}
	}
	views := make([]*Message, len(conv.Messages))
	shapes := make([]uint64, len(conv.Messages))
	present := make(map[uint64]bool, len(conv.Messages))
	fromView := conv.IsView()
	for i, message := range conv.Messages {
		id := message.ID
		present[id] = true
		view := p.views[id]
		if view != nil && fromView && p.sources[id] == message {
			views[i] = view
			shapes[i] = p.shapes[id]
			continue
		}
		if view == nil {
			view = &Message{ID: id}
			p.views[id] = view
		}
		modified := syncMessage(view, message)
		shape := messageShape(message)
		prev, known := p.shapes[id]
		shapeChanged := !known || prev != shape
		if shapeChanged {
			p.shapes[id] = shape
		}
		p.sources[id] = message
		if modified || shapeChanged {
			changed = append(changed, id)
		}
		views[i] = view
		shapes[i] = shape
	}
	if len(p.views) != len(present) {
		for id := range p.views {
			if !present[id] {
				delete(p.views, id)
				delete(p.shapes, id)
				delete(p.sources, id)
			}
		}
	}
	layout := projectionLayout(conv, separate, shapes)
	structural = !p.initialized || layout != p.layout
	if structural {
		p.rows = buildRows(conv, separate, views)
		p.layout = layout
		p.initialized = true
	}
	return p.rows, changed, structural
}

// rowHasher mixes strings and integers into one stable shape hash.
type rowHasher uint64

func newRowHasher() rowHasher {
	return rowHasher(14695981039346656037)
}

func (h *rowHasher) add(value uint64) {
	*h ^= rowHasher(value)
	*h *= 1099511628211
}

func (h *rowHasher) str(value string) {
	for i := 0; i < len(value); i++ {
		h.add(uint64(value[i]))
	}
	h.add(0)
}

func (h *rowHasher) flag(value bool) {
	if value {
		h.add(1)
	}
}

// messageRowShape hashes the fixed content a message row draws.
func messageRowShape(view *Message) uint64 {
	h := newRowHasher()
	h.str(view.Role)
	h.flag(view.Done)
	h.str(view.Err)
	h.str(view.CostLabel)
	if strings.TrimSpace(view.Text) != "" {
		h.add(5)
	}
	if view.Role != RoleAssistant {
		h.str(view.Text)
	}
	h.add(uint64(len(view.Parts)))
	for i := range view.Parts {
		h.add(partShape(&view.Parts[i]))
	}
	return uint64(h)
}

// partShape hashes the fixed fields of a part, leaving streamed prose to message revisions.
func partShape(part *Part) uint64 {
	h := newRowHasher()
	h.str(part.Type)
	h.str(part.Status)
	h.str(part.Tool)
	h.str(part.ToolCallID)
	h.str(part.Input)
	h.str(part.Output)
	h.str(part.Diff)
	h.str(part.Error)
	h.str(part.ErrorKind)
	h.str(part.OutputID)
	h.str(part.Outcome)
	h.str(part.Image)
	h.add(uint64(len(part.Images)))
	for _, image := range part.Images {
		h.str(image)
	}
	h.add(uint64(len(part.Loaded)))
	for _, path := range part.Loaded {
		h.str(path)
	}
	h.flag(part.Truncated)
	h.add(uint64(part.StartedAt))
	h.add(uint64(part.CompletedAt))
	if part.Type == PartText || part.Type == PartReasoning {
		if strings.TrimSpace(part.Text) != "" {
			h.add(8)
		}
	} else {
		h.str(part.Text)
	}
	return uint64(h)
}

// activityRowShape hashes the parts an activity row draws.
func activityRowShape(parts []PartRef) uint64 {
	h := newRowHasher()
	for _, ref := range parts {
		h.add(partShape(ref.Part))
	}
	return uint64(h)
}

// syncMessage updates view in place from message and reports whether any displayed value changed.
func syncMessage(view *Message, m *agent.Message) bool {
	changed := false
	role := viewRole(m.Role)
	if view.Role != role {
		view.Role = role
		changed = true
	}
	if view.Text != m.Text {
		view.Text = m.Text
		changed = true
	}
	if view.Done != m.Done {
		view.Done = m.Done
		changed = true
	}
	if view.Err != m.Err {
		view.Err = m.Err
		changed = true
	}
	if interrupted := messageInterrupted(m); view.Interrupted != interrupted {
		view.Interrupted = interrupted
		changed = true
	}
	if cost := MessageCostLabel(m); view.CostLabel != cost {
		view.CostLabel = cost
		changed = true
	}
	if len(view.Parts) != len(m.Parts) {
		view.Parts = make([]Part, len(m.Parts))
		for i := range m.Parts {
			view.Parts[i] = viewPart(m.Parts[i])
		}
		changed = true
	} else {
		for i := range m.Parts {
			part := viewPart(m.Parts[i])
			if !samePart(view.Parts[i], part) {
				view.Parts[i] = part
				changed = true
			}
		}
	}
	var notice *Part
	for i := range view.Parts {
		if view.Parts[i].Type == PartNotice {
			notice = &view.Parts[i]
			break
		}
	}
	view.Notice = notice
	return changed
}

// samePart reports whether two read-only parts hold the same displayed values.
func samePart(a, b Part) bool {
	return a.Type == b.Type && a.Text == b.Text && a.Status == b.Status &&
		a.ToolCallID == b.ToolCallID && a.Tool == b.Tool && a.Input == b.Input &&
		a.Output == b.Output && a.Error == b.Error && a.ErrorKind == b.ErrorKind &&
		a.Diff == b.Diff && a.OutputID == b.OutputID && a.Truncated == b.Truncated &&
		a.Outcome == b.Outcome && a.Image == b.Image && slices.Equal(a.Images, b.Images) &&
		slices.Equal(a.Loaded, b.Loaded) && a.StartedAt == b.StartedAt && a.CompletedAt == b.CompletedAt
}

// messageShape hashes the fields that rows draw statically, leaving streamed prose to message revisions.
func messageShape(m *agent.Message) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	mix := func(value uint64) {
		h ^= value
		h *= prime64
	}
	mixString := func(value string) {
		for i := 0; i < len(value); i++ {
			mix(uint64(value[i]))
		}
		mix(0)
	}
	mix(m.ID)
	mixString(string(m.Role))
	if m.Done {
		mix(3)
	}
	mixString(m.Err)
	mixString(MessageCostLabel(m))
	if m.Meta != nil {
		if m.Meta.Retry != nil {
			mix(uint64(m.Meta.Retry.Attempt))
		}
		if m.Meta.Error != nil {
			mixString(m.Meta.Error.Kind)
		}
	}
	if strings.TrimSpace(m.Text) != "" {
		mix(5)
	}
	if m.Role != agent.RoleAssistant {
		mixString(m.Text)
	}
	if len(m.ToolCalls) > 0 {
		mix(6)
	}
	mix(uint64(len(m.Parts)))
	for i := range m.Parts {
		part := &m.Parts[i]
		mix(uint64(partKind(part.Type)))
		mix(uint64(partStatus(part.Status)))
		mixString(part.Tool)
		mixString(part.ToolCallID)
		mixString(part.Input)
		mixString(part.Output)
		mixString(part.Diff)
		mixString(part.Error)
		mixString(part.ErrorKind)
		mixString(part.OutputID)
		mixString(part.Outcome)
		mixString(part.Image)
		mix(uint64(len(part.Images)))
		for _, image := range part.Images {
			mixString(image)
		}
		mix(uint64(len(part.Loaded)))
		for _, path := range part.Loaded {
			mixString(path)
		}
		if part.Truncated {
			mix(7)
		}
		mix(uint64(part.StartedAt))
		mix(uint64(part.CompletedAt))
		if part.Type == agent.PartText || part.Type == agent.PartReasoning {
			if strings.TrimSpace(part.Text) != "" {
				mix(8)
			}
		} else {
			mixString(part.Text)
		}
	}
	return h
}

// projectionLayout hashes the row structure around the message shapes.
func projectionLayout(conv *agent.Conversation, separate bool, shapes []uint64) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	mix := func(value uint64) {
		h ^= value
		h *= prime64
	}
	mixString := func(value string) {
		for i := 0; i < len(value); i++ {
			mix(uint64(value[i]))
		}
		mix(0)
	}
	if separate {
		mix(9)
	}
	if conv.Busy() {
		mix(6)
	}
	if conv.Compacting {
		mix(4)
	}
	if strings.TrimSpace(conv.Summary) != "" {
		mix(1)
	}
	mixString(conv.Summary)
	mix(conv.SummaryCutoff)
	mix(uint64(conv.ContextTokens))
	mix(uint64(len(conv.Messages)))
	for i, message := range conv.Messages {
		mix(message.ID)
		mix(shapes[i])
	}
	return h
}
