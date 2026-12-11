package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

const (
	readMaxLines = 2000
	readMaxBytes = 50 * 1024
	readMaxFile  = 10 * 1024 * 1024
)

// Read reads a text file or a directory listing.
type Read struct{}

type readInput struct {
	Path   string `json:"path"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
}

func (Read) Name() string { return "read" }

func (Read) Definition() agent.ToolDef {
	return definition("read",
		"Read the contents of a file or directory. Text files come back with each line prefixed by its 1-based line number as <line>: <content> (the prefix is for reference, not file content). Image files (png, jpg, gif, webp) are shown to you as pictures. Directory entries are returned one per line. Use offset and limit to read large files or directories in sections.",
		`{"type":"object","properties":{"path":{"type":"string","description":"File or directory to read"},"offset":{"type":"integer","description":"The line or directory entry to start reading from (1-based)"},"limit":{"type":"integer","description":"The maximum number of lines or directory entries to read (defaults to and capped at 2000)"}},"required":["path"]}`)
}

// Requests reports none: reading is allowed anywhere.
func (t Read) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in readInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	info, err := env.resolve(in.Path)
	if err != nil {
		return nil, err
	}
	return []permission.Request{{
		Action:    "read",
		Resources: []string{permission.CleanResource(info.display)},
		Save:      []string{permission.CleanResource(info.abs)},
	}}, nil
}

func (t Read) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in readInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	info, err := env.resolve(in.Path)
	if err != nil {
		return agent.ToolResult{}, err
	}
	file, err := os.Stat(info.abs)
	if err != nil {
		if os.IsNotExist(err) {
			return agent.ToolResult{}, fmt.Errorf("file not found: %s", in.Path)
		}
		return agent.ToolResult{}, err
	}
	if file.IsDir() {
		out, err := readDir(ctx, info.abs, in.Offset, in.Limit)
		return agent.ToolResult{Output: prependNested(env, info.abs, out)}, err
	}
	if IsImagePath(info.abs) {
		dataURI, mime, err := EncodeImageFile(info.abs)
		if err != nil {
			return agent.ToolResult{}, err
		}
		return agent.ToolResult{
			Output: fmt.Sprintf("Image %s (%s, %d bytes as sent)", info.display, mime, len(dataURI)),
			Image:  dataURI,
		}, nil
	}
	out, err := readFile(ctx, info.abs, in.Offset, in.Limit)
	return agent.ToolResult{Output: prependNested(env, info.abs, out)}, err
}

// prependNested puts a read subtree's own instruction files ahead of its output, the first time a run reads there.
func prependNested(env Env, path, out string) string {
	if env.Nested == nil || out == "" {
		return out
	}
	if text := env.Nested(path); text != "" {
		return text + "\n\n" + out
	}
	return out
}

// readFile returns numbered lines from a text file.
func readFile(ctx context.Context, path string, offset, limit int) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.Size() > readMaxFile {
		return "", fmt.Errorf("file is too large: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sample := data
	if len(sample) > 8000 {
		sample = sample[:8000]
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return "", fmt.Errorf("cannot read a binary file: %s", path)
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return "", nil
	}
	if offset < 1 {
		offset = 1
	}
	if limit <= 0 || limit > readMaxLines {
		limit = readMaxLines
	}
	if offset > len(lines) {
		return "", fmt.Errorf("offset %d is beyond the end of the file", offset)
	}
	var b strings.Builder
	progress := newProgressThrottle(ctx)
	shown := 0
	for i := offset - 1; i < len(lines) && shown < limit; i++ {
		line := fmt.Sprintf("%d: %s\n", i+1, lines[i])
		if b.Len()+len(line) > readMaxBytes {
			b.WriteString("\n(output truncated; read a later section with offset)\n")
			return b.String(), nil
		}
		b.WriteString(line)
		progress.report(b.String)
		shown++
	}
	if shown == limit && offset-1+shown < len(lines) {
		fmt.Fprintf(&b, "\n(showing %d lines of %d; continue with offset %d)\n", shown, len(lines), offset+shown)
	}
	return b.String(), nil
}

// readDir lists a directory's entries.
func readDir(ctx context.Context, dir string, offset, limit int) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return "", nil
	}
	sort.Slice(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Name()) < strings.ToLower(entries[j].Name())
	})
	if offset < 1 {
		offset = 1
	}
	if limit <= 0 || limit > readMaxLines {
		limit = readMaxLines
	}
	if offset > len(entries) {
		return "", fmt.Errorf("offset %d is beyond the end of the directory", offset)
	}
	var b strings.Builder
	progress := newProgressThrottle(ctx)
	shown := 0
	for i := offset - 1; i < len(entries) && shown < limit; i++ {
		name := entries[i].Name()
		if entries[i].IsDir() {
			name += string(filepath.Separator)
		}
		line := name + "\n"
		if b.Len()+len(line) > readMaxBytes {
			b.WriteString("\n(output truncated; read a later section with offset)\n")
			return b.String(), nil
		}
		b.WriteString(line)
		progress.report(b.String)
		shown++
	}
	if shown == limit && offset-1+shown < len(entries) {
		fmt.Fprintf(&b, "\n(showing %d entries of %d; continue with offset %d)\n", shown, len(entries), offset+shown)
	}
	return b.String(), nil
}
