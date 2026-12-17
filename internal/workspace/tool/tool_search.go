package tool

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"lingzhu/internal/assistant/agent"
)

const (
	toolSearchDefaultLimit = 10
	toolSearchMaxLimit     = 20
)

type toolSearchInput struct {
	Query  string `json:"query"`
	Server string `json:"server"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}

type catalogEntry struct {
	server      string
	name        string
	description string
	def         agent.ToolDef
}

// toolSearchDefinition is the schema and guidance for finding and loading MCP tools on demand.
func toolSearchDefinition() agent.ToolDef {
	return definition("tool_search",
		"Find MCP tools by name, server, description or parameters. Matching tools are loaded and become callable directly on the next step, so call them by their returned name instead of guessing. MCP tools are not listed as direct tools until found.",
		`{"type":"object","properties":{"query":{"type":"string","description":"Words describing the MCP tool to find. Leave empty to list tools."},"server":{"type":"string","description":"Limit results to one MCP server."},"limit":{"type":"integer","description":"How many matches to return and load, defaults to 10, capped at 20"},"offset":{"type":"integer","description":"How many matches to skip, for paging"}}}`)
}

// SetActiveTools sets the MCP tools this runtime may call directly, as loaded by earlier turns.
func (r *Runtime) SetActiveTools(names []string) {
	r.activeMu.Lock()
	defer r.activeMu.Unlock()
	r.active = make(map[string]bool, len(names))
	for _, name := range names {
		if name = strings.TrimSpace(name); name != "" {
			r.active[name] = true
		}
	}
}

// ActiveTools returns the MCP tools this runtime has loaded, sorted.
func (r *Runtime) ActiveTools() []string {
	r.activeMu.Lock()
	out := make([]string, 0, len(r.active))
	for name := range r.active {
		out = append(out, name)
	}
	r.activeMu.Unlock()
	slices.Sort(out)
	return out
}

// isActiveTool reports whether name is an MCP tool this runtime has loaded.
func (r *Runtime) isActiveTool(name string) bool {
	r.activeMu.Lock()
	defer r.activeMu.Unlock()
	return r.active[name]
}

// activeSnapshot copies the loaded MCP tools.
func (r *Runtime) activeSnapshot() map[string]bool {
	r.activeMu.Lock()
	defer r.activeMu.Unlock()
	out := make(map[string]bool, len(r.active))
	for name, loaded := range r.active {
		if loaded {
			out[name] = true
		}
	}
	return out
}

// activateTools marks the page's MCP tools as loaded for later steps.
func (r *Runtime) activateTools(entries []catalogEntry) {
	r.activeMu.Lock()
	defer r.activeMu.Unlock()
	for _, entry := range entries {
		r.active[entry.def.Name] = true
	}
}

// mcpCatalog returns the MCP tools in a stable order, or nil in plan mode or without MCP.
func (r *Runtime) mcpCatalog() []catalogEntry {
	if r.mcp == nil || r.plan {
		return nil
	}
	refs := r.mcp.Tools()
	entries := make([]catalogEntry, 0, len(refs))
	for _, ref := range refs {
		adapter := NewMCPTool(r.mcp, ref)
		entries = append(entries, catalogEntry{
			server:      ref.Server,
			name:        ref.Name,
			description: strings.TrimSpace(ref.Tool.Description),
			def:         adapter.Definition(),
		})
	}
	slices.SortFunc(entries, func(a, b catalogEntry) int {
		if c := strings.Compare(a.server, b.server); c != 0 {
			return c
		}
		return strings.Compare(a.name, b.name)
	})
	return entries
}

// Catalog summarizes the deferred MCP tools for the prompt and their definition digests for change notices.
func (r *Runtime) Catalog() agent.ToolCatalogSnapshot {
	if r.mcp == nil || r.plan {
		return agent.ToolCatalogSnapshot{}
	}
	entries := r.mcpCatalog()
	digests := make(map[string]string, len(entries))
	var groups []agent.ToolGroup
	for i := 0; i < len(entries); {
		j := i
		for j < len(entries) && entries[j].server == entries[i].server {
			digests[entries[j].def.Name] = definitionDigest(entries[j])
			j++
		}
		groups = append(groups, agent.ToolGroup{Name: entries[i].server, Count: j - i})
		i = j
	}
	return agent.ToolCatalogSnapshot{Groups: groups, Digests: digests}
}

// definitionDigest fingerprints one deferred tool's name, server, description and schema.
func definitionDigest(entry catalogEntry) string {
	schema := entry.def.Parameters
	var compact bytes.Buffer
	if json.Compact(&compact, schema) == nil {
		schema = compact.Bytes()
	}
	sum := sha256.Sum256([]byte(entry.server + "\x00" + entry.def.Name + "\x00" + entry.def.Description + "\x00" + string(schema)))
	return hex.EncodeToString(sum[:8])
}

// executeToolSearch finds MCP tools, loads the returned page and names them for the next step.
func (r *Runtime) executeToolSearch(ctx context.Context, call agent.ToolCall) (agent.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return agent.ToolResult{}, err
	}
	if r.plan {
		return agent.ToolResult{}, fmt.Errorf("the tool_search tool is not available in plan mode")
	}
	entries := r.mcpCatalog()
	if len(entries) == 0 {
		return agent.ToolResult{}, fmt.Errorf("no MCP tools are available")
	}
	var in toolSearchInput
	if err := decode(json.RawMessage(call.Arguments), &in); err != nil {
		return agent.ToolResult{}, err
	}
	limit := in.Limit
	if limit <= 0 {
		limit = toolSearchDefaultLimit
	}
	limit = min(limit, toolSearchMaxLimit)
	offset := max(in.Offset, 0)
	matches := searchCatalog(entries, in.Query, in.Server)
	if offset >= len(matches) {
		text := "No MCP tools matched. Try different words or leave query empty to list tools."
		if len(matches) > 0 {
			text = fmt.Sprintf("No more MCP tools match (offset %d of %d).", offset, len(matches))
		}
		return r.clip(agent.ToolResult{Output: text}), nil
	}
	end := min(offset+limit, len(matches))
	page := matches[offset:end]
	r.activateTools(page)
	var b strings.Builder
	fmt.Fprintf(&b, "Loaded %d MCP tool(s); callable directly on the next step:\n", len(page))
	for _, entry := range page {
		desc := catalogFirstLine(entry.description)
		if desc == "" {
			desc = catalogFirstLine(entry.def.Description)
		}
		if desc != "" {
			fmt.Fprintf(&b, "- %s — %s\n", entry.def.Name, clipRunes(desc, 200))
		} else {
			fmt.Fprintf(&b, "- %s\n", entry.def.Name)
		}
	}
	if remaining := len(matches) - end; remaining > 0 {
		fmt.Fprintf(&b, "\n%d more match(es); call tool_search with offset %d to list them.\n", remaining, end)
	}
	return r.clip(agent.ToolResult{Output: strings.TrimSpace(b.String())}), nil
}

// catalogFirstLine returns the first non-empty line of a tool description.
func catalogFirstLine(text string) string {
	for line := range strings.SplitSeq(strings.TrimSpace(text), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

// searchCatalog ranks entries matching query and server by field-weighted word matches.
func searchCatalog(entries []catalogEntry, query, server string) []catalogEntry {
	server = strings.TrimSpace(server)
	filtered := make([]catalogEntry, 0, len(entries))
	for _, entry := range entries {
		if server != "" && !strings.EqualFold(entry.server, server) {
			continue
		}
		filtered = append(filtered, entry)
	}
	tokens := searchWords(query)
	if len(tokens) == 0 {
		return filtered
	}
	type scored struct {
		entry catalogEntry
		score float64
	}
	matches := make([]scored, 0, len(filtered))
	for _, entry := range filtered {
		if score := catalogScore(entry, tokens); score > 0 {
			matches = append(matches, scored{entry: entry, score: score})
		}
	}
	slices.SortStableFunc(matches, func(a, b scored) int {
		if a.score != b.score {
			if a.score > b.score {
				return -1
			}
			return 1
		}
		if c := strings.Compare(a.entry.server, b.entry.server); c != 0 {
			return c
		}
		return strings.Compare(a.entry.name, b.entry.name)
	})
	out := make([]catalogEntry, len(matches))
	for i, match := range matches {
		out[i] = match.entry
	}
	return out
}

// searchWords lowercases text and splits it into words.
func searchWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// catalogScore weights matches in name, server, description and parameters.
func catalogScore(entry catalogEntry, tokens []string) float64 {
	name := searchWords(entry.name + " " + entry.def.Name)
	server := searchWords(entry.server)
	description := searchWords(entry.description + " " + entry.def.Description)
	parameters := searchWords(string(entry.def.Parameters))
	score := 0.0
	for _, token := range tokens {
		if fieldMatches(name, token) {
			score += 3
		}
		if fieldMatches(server, token) {
			score += 2
		}
		if fieldMatches(description, token) {
			score += 1
		}
		if fieldMatches(parameters, token) {
			score += 0.4
		}
	}
	return score
}

// fieldMatches reports whether a token equals or prefixes a word in a field.
func fieldMatches(words []string, token string) bool {
	for _, word := range words {
		switch {
		case word == token:
			return true
		case len(token) >= 3 && strings.HasPrefix(word, token):
			return true
		case len(word) >= 3 && strings.HasPrefix(token, word):
			return true
		}
	}
	return false
}
