package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

// Patch applies a multi-file patch in the Begin Patch format.
type Patch struct{}

type patchInput struct {
	PatchText string `json:"patchText"`
}

const (
	patchBegin   = "*** Begin Patch"
	patchEnd     = "*** End Patch"
	patchAdd     = "*** Add File: "
	patchDelete  = "*** Delete File: "
	patchUpdate  = "*** Update File: "
	patchMove    = "*** Move to: "
	patchEOFMark = "*** End of File"
)

func (Patch) Name() string { return "patch" }

func (Patch) Definition() agent.ToolDef {
	return definition("patch",
		"Apply a multi-file patch in one call. The patch text starts with `*** Begin Patch` and ends with `*** End Patch`. Each file operation starts with `*** Add File: <path>` (every following line prefixed with `+`), `*** Delete File: <path>` (nothing follows), or `*** Update File: <path>`, optionally followed by `*** Move to: <path>` to rename it, then `@@ [context]` hunks whose lines start with a space (unchanged context), `-` (removed) or `+` (added). One patch can add, update, delete or move several files at once.",
		`{"type":"object","properties":{"patchText":{"type":"string","description":"The full patch text describing add, update, and delete operations"}},"required":["patchText"]}`)
}

func (t Patch) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in patchInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	infos, err := patchTargets(in.PatchText, env)
	if err != nil {
		return nil, err
	}
	var requests []permission.Request
	resources := make([]string, 0, len(infos))
	save := make([]string, 0, len(infos))
	for _, info := range infos {
		requests = append(requests, externalRequest(info)...)
		resources = append(resources, permission.CleanResource(info.display))
		save = append(save, permission.CleanResource(info.abs))
	}
	return append(requests, permission.Request{
		Action:    "edit",
		Resources: resources,
		Save:      save,
	}), nil
}

func (t Patch) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in patchInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	if strings.TrimSpace(in.PatchText) == "" {
		return agent.ToolResult{}, fmt.Errorf("patchText is required")
	}
	hunks, err := parsePatchText(in.PatchText)
	if err != nil {
		return agent.ToolResult{}, fmt.Errorf("patch verification failed: %w", err)
	}
	if len(hunks) == 0 {
		return agent.ToolResult{}, fmt.Errorf("patch rejected: empty patch")
	}
	paths := make([]string, 0, len(hunks)*2)
	for _, hunk := range hunks {
		info, err := env.resolve(hunk.path)
		if err != nil {
			return agent.ToolResult{}, err
		}
		paths = append(paths, info.abs)
		if hunk.movePath != "" {
			moveInfo, err := env.resolve(hunk.movePath)
			if err != nil {
				return agent.ToolResult{}, err
			}
			paths = append(paths, moveInfo.abs)
		}
	}
	unlock := lockPatchPaths(paths)
	defer unlock()
	if err := ctx.Err(); err != nil {
		return agent.ToolResult{}, err
	}
	states := map[string]*patchState{}
	var order []*patchState
	load := func(info toolPath) (*patchState, error) {
		if state, ok := states[info.abs]; ok {
			return state, nil
		}
		state, err := loadPatchState(info)
		if err != nil {
			return nil, err
		}
		states[info.abs] = state
		order = append(order, state)
		return state, nil
	}
	var changes []patchChange
	for _, hunk := range hunks {
		info, err := env.resolve(hunk.path)
		if err != nil {
			return agent.ToolResult{}, err
		}
		state, err := load(info)
		if err != nil {
			return agent.ToolResult{}, err
		}
		change, err := applyPatchHunk(hunk, info, state, load, env)
		if err != nil {
			return agent.ToolResult{}, err
		}
		changes = append(changes, change)
	}
	for _, state := range order {
		if err := env.backupFile(state.info.abs, state.diskExists, state.diskPerm, state.diskContent); err != nil {
			return agent.ToolResult{}, err
		}
	}
	var diffs []string
	var out strings.Builder
	out.WriteString("Success. Updated the following files:")
	for _, change := range changes {
		after := ""
		if change.dest.exists {
			after = change.dest.finalText()
		}
		if diff := UnifiedDiff(change.display, change.before, after); diff != "" {
			diffs = append(diffs, diff)
		}
		fmt.Fprintf(&out, "\n%c %s", change.status, change.display)
	}
	joined := strings.Join(diffs, "\n")
	reportDiff(ctx, joined)
	for _, state := range order {
		if err := writePatchState(state); err != nil {
			return agent.ToolResult{}, err
		}
	}
	return agent.ToolResult{Output: out.String(), Diff: joined}, nil
}

// patchTargets resolves every path a patch touches, in order and without repeats.
func patchTargets(patchText string, env Env) ([]toolPath, error) {
	hunks, err := parsePatchText(patchText)
	if err != nil {
		return nil, fmt.Errorf("patch verification failed: %w", err)
	}
	var infos []toolPath
	seen := map[string]bool{}
	add := func(path string) error {
		info, err := env.resolve(path)
		if err != nil {
			return err
		}
		if !seen[info.abs] {
			seen[info.abs] = true
			infos = append(infos, info)
		}
		return nil
	}
	for _, hunk := range hunks {
		if err := add(hunk.path); err != nil {
			return nil, err
		}
		if hunk.movePath != "" {
			if err := add(hunk.movePath); err != nil {
				return nil, err
			}
		}
	}
	return infos, nil
}

// patchState is one file's on-disk original and in-memory result while a patch is prepared.
type patchState struct {
	info        toolPath
	exists      bool
	content     string
	crlf        bool
	mode        os.FileMode
	diskExists  bool
	diskContent string
	diskPerm    os.FileMode
}

// finalText is the text to write for this state, formatted and in its line endings.
func (s *patchState) finalText() string {
	text := formatGoSource(s.info.abs, s.content)
	if s.crlf {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	return text
}

// loadPatchState reads a file's original state for patching.
func loadPatchState(info toolPath) (*patchState, error) {
	state := &patchState{info: info, mode: 0o644, diskPerm: 0o644}
	stat, err := os.Stat(info.abs)
	if err != nil {
		if os.IsNotExist(err) {
			return state, nil
		}
		return nil, err
	}
	if stat.IsDir() {
		return nil, fmt.Errorf("patch verification failed: path is a directory: %s", info.display)
	}
	if stat.Size() > editMaxFile {
		return nil, fmt.Errorf("patch verification failed: file is too large to patch: %s", info.display)
	}
	data, err := os.ReadFile(info.abs)
	if err != nil {
		return nil, err
	}
	state.exists = true
	state.diskExists = true
	state.mode = stat.Mode().Perm()
	state.diskPerm = stat.Mode().Perm()
	state.diskContent = string(data)
	state.crlf = strings.Contains(state.diskContent, "\r\n")
	state.content = strings.ReplaceAll(state.diskContent, "\r\n", "\n")
	return state, nil
}

// writePatchState puts one prepared file on disk, or removes it when the patch deleted it.
func writePatchState(state *patchState) error {
	if !state.exists {
		if state.diskExists {
			if err := os.Remove(state.info.abs); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("failed to delete %s: %w", state.info.display, err)
			}
		}
		return nil
	}
	text := state.finalText()
	if state.diskExists && text == state.diskContent {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(state.info.abs), 0o755); err != nil {
		return err
	}
	if err := writeFileAtomic(state.info.abs, []byte(text), state.mode); err != nil {
		return fmt.Errorf("failed to write %s: %w", state.info.display, err)
	}
	return nil
}

// patchChange is one hunk's effect, for the diffs and the summary lines.
type patchChange struct {
	status  byte
	display string
	before  string
	dest    *patchState
}

// applyPatchHunk applies one hunk to the in-memory states and records its change.
func applyPatchHunk(hunk patchHunk, info toolPath, state *patchState, load func(toolPath) (*patchState, error), env Env) (patchChange, error) {
	switch hunk.kind {
	case "add":
		before := ""
		if state.exists {
			before = state.content
		}
		state.exists = true
		state.content = hunk.contents
		state.crlf = false
		return patchChange{status: 'A', display: info.display, before: before, dest: state}, nil
	case "delete":
		if !state.exists {
			return patchChange{}, fmt.Errorf("patch verification failed: failed to delete %s: file does not exist", info.display)
		}
		change := patchChange{status: 'D', display: info.display, before: state.content, dest: state}
		state.exists = false
		state.content = ""
		return change, nil
	default:
		if !state.exists {
			return patchChange{}, fmt.Errorf("patch verification failed: failed to read file to update %s: file does not exist", info.display)
		}
		next, err := derivePatchContent(info.display, hunk.chunks, state.content)
		if err != nil {
			return patchChange{}, fmt.Errorf("patch verification failed: %w", err)
		}
		before := state.content
		if hunk.movePath == "" {
			state.content = next
			return patchChange{status: 'M', display: info.display, before: before, dest: state}, nil
		}
		moveInfo, err := env.resolve(hunk.movePath)
		if err != nil {
			return patchChange{}, err
		}
		dest, err := load(moveInfo)
		if err != nil {
			return patchChange{}, err
		}
		if samePatchPath(state.info.abs, dest.info.abs) {
			state.content = next
			return patchChange{status: 'M', display: info.display, before: before, dest: state}, nil
		}
		if !dest.diskExists {
			dest.mode = state.mode
		}
		dest.exists = true
		dest.content = next
		dest.crlf = state.crlf
		state.exists = false
		state.content = ""
		return patchChange{status: 'M', display: moveInfo.display, before: before, dest: dest}, nil
	}
}

// samePatchPath reports whether two paths name the same file, as a case-only rename does.
func samePatchPath(a, b string) bool {
	if a == b {
		return true
	}
	if strings.EqualFold(a, b) {
		return true
	}
	left, err := os.Stat(a)
	if err != nil {
		return false
	}
	right, err := os.Stat(b)
	return err == nil && os.SameFile(left, right)
}

// lockPatchPaths locks every path a patch touches, in sorted order so concurrent patches cannot deadlock.
func lockPatchPaths(paths []string) func() {
	seen := map[string]bool{}
	keys := make([]string, 0, len(paths))
	for _, path := range paths {
		key := filepath.Clean(path)
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	unlocks := make([]func(), 0, len(keys))
	for _, key := range keys {
		unlocks = append(unlocks, lockPath(key))
	}
	return func() {
		for _, unlock := range slices.Backward(unlocks) {
			unlock()
		}
	}
}
