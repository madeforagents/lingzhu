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
	for path, digest := range snapshot.Digests {
		previous, ok := conv.InstructionDigests[path]
		switch {
		case !ok:
			change.Added = append(change.Added, path)
		case previous != digest:
			change.Changed = append(change.Changed, path)
		}
	}
	for path := range conv.InstructionDigests {
		if _, ok := snapshot.Digests[path]; !ok {
			change.Removed = append(change.Removed, path)
		}
	}
	if change.Empty() {
		return change, false
	}
	sort.Strings(change.Added)
	sort.Strings(change.Changed)
	sort.Strings(change.Removed)
	conv.InstructionDigests = cloneDigests(snapshot.Digests)
	return change, true
}

func cloneDigests(digests map[string]string) map[string]string {
	if digests == nil {
		return nil
	}
	copied := make(map[string]string, len(digests))
	maps.Copy(copied, digests)
	return copied
}
