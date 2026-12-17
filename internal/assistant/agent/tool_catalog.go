package agent

import "sort"

// observeToolCatalog records a catalog snapshot and names the deferred tools that differ from the conversation's baseline.
func (conv *Conversation) observeToolCatalog(snapshot ToolCatalogSnapshot) (ToolCatalogChange, bool) {
	if snapshot.Digests == nil {
		return ToolCatalogChange{}, false
	}
	if conv.ToolDigests == nil {
		conv.ToolDigests = cloneDigests(snapshot.Digests)
		return ToolCatalogChange{}, false
	}
	var change ToolCatalogChange
	for name, digest := range snapshot.Digests {
		previous, ok := conv.ToolDigests[name]
		switch {
		case !ok:
			change.Added = append(change.Added, name)
		case previous != digest:
			change.Changed = append(change.Changed, name)
		}
	}
	for name := range conv.ToolDigests {
		if _, ok := snapshot.Digests[name]; !ok {
			change.Removed = append(change.Removed, name)
		}
	}
	if change.Empty() {
		return change, false
	}
	sort.Strings(change.Added)
	sort.Strings(change.Changed)
	sort.Strings(change.Removed)
	conv.ToolDigests = cloneDigests(snapshot.Digests)
	return change, true
}
