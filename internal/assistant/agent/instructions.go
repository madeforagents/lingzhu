package agent

import (
	"maps"
	"sort"
)

// observeInstructions records a snapshot and names the files that differ from the conversation's baseline. The first snapshot is the baseline and is not a change, as at the start of a session.
func (conv *Conversation) observeInstructions(snapshot InstructionSnapshot) (InstructionChange, bool) {
	if snapshot.Digests == nil {
		return InstructionChange{}, false
	}
	if conv.InstructionDigests == nil {
		conv.InstructionDigests = cloneDigests(snapshot.Digests)
		return InstructionChange{}, false
	}
	var change InstructionChange
	change.Added, change.Changed, change.Removed = diffDigests(conv.InstructionDigests, snapshot.Digests)
	if change.Empty() {
		return change, false
	}
	conv.InstructionDigests = cloneDigests(snapshot.Digests)
	return change, true
}

// diffDigests names the keys added, changed and removed between two digest snapshots.
func diffDigests(previous, next map[string]string) (added, changed, removed []string) {
	for key, digest := range next {
		old, ok := previous[key]
		switch {
		case !ok:
			added = append(added, key)
		case old != digest:
			changed = append(changed, key)
		}
	}
	for key := range previous {
		if _, ok := next[key]; !ok {
			removed = append(removed, key)
		}
	}
	sort.Strings(added)
	sort.Strings(changed)
	sort.Strings(removed)
	return added, changed, removed
}

func cloneDigests(digests map[string]string) map[string]string {
	if digests == nil {
		return nil
	}
	copied := make(map[string]string, len(digests))
	maps.Copy(copied, digests)
	return copied
}
