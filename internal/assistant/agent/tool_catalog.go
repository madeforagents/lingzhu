package agent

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
	change.Added, change.Changed, change.Removed = diffDigests(conv.ToolDigests, snapshot.Digests)
	if change.Empty() {
		return change, false
	}
	conv.ToolDigests = cloneDigests(snapshot.Digests)
	return change, true
}
