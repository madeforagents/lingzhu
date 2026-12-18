package tool

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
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

// Requests asks for an external path before reading it, then for the read itself.
func (t Read) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in readInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	info, err := env.resolve(in.Path)
	if err != nil {
		return nil, err
	}
	requests := externalRequest(info)
	return append(requests, permission.Request{
		Action:    "read",
		Resources: []string{permission.CleanResource(info.display)},
		Save:      []string{permission.CleanResource(info.abs)},
	}), nil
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
		if err != nil {
			return agent.ToolResult{}, err
		}
		out, loaded := prependNested(env, info.abs, out)
		return agent.ToolResult{Output: out, Loaded: loaded}, nil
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
	if err != nil {
		return agent.ToolResult{}, err
	}
	out, loaded := prependNested(env, info.abs, out)
	return agent.ToolResult{Output: out, Loaded: loaded}, nil
}

// prependNested puts a read subtree's own instruction files ahead of its output, the first time a run reads there.
func prependNested(env Env, path, out string) (string, []string) {
	if env.Nested == nil || out == "" {
		return out, nil
	}
	text, files := env.Nested(path)
	if text != "" {
		return text + "\n\n" + out, files
	}
	return out, nil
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
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	sample := make([]byte, 8000)
	n, readErr := file.Read(sample)
	if readErr != nil && readErr != io.EOF {
		return "", readErr
	}
	if bytes.IndexByte(sample[:n], 0) >= 0 {
		return "", fmt.Errorf("cannot read a binary file: %s", path)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	if offset < 1 {
		offset = 1
	}
	if limit <= 0 || limit > readMaxLines {
		limit = readMaxLines
	}
	reader := bufio.NewReaderSize(file, 64*1024)
	progress := newProgressThrottle(ctx)
	var b strings.Builder
	total, shown := 0, 0
	for {
		if total%256 == 0 {
			if err := ctx.Err(); err != nil {
				return "", err
			}
		}
		raw, err := reader.ReadString('\n')
		if len(raw) == 0 && err == io.EOF {
			break
		}
		total++
		line := strings.TrimSuffix(raw, "\n")
		if strings.HasSuffix(raw, "\n") {
			line = strings.TrimSuffix(line, "\r")
		}
		if total >= offset && shown < limit {
			formatted := fmt.Sprintf("%d: %s\n", total, line)
			if b.Len()+len(formatted) > readMaxBytes {
				b.WriteString("\n(output truncated; read a later section with offset)\n")
				return b.String(), nil
			}
			b.WriteString(formatted)
			progress.report(b.String)
			shown++
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	if total == 0 {
		return "", nil
	}
	if offset > total {
		return "", fmt.Errorf("offset %d is beyond the end of the file", offset)
	}
	if shown == limit && total > offset-1+shown {
		fmt.Fprintf(&b, "\n(showing %d lines of %d; continue with offset %d)\n", shown, total, offset+shown)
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
		if i%256 == 0 {
			if err := ctx.Err(); err != nil {
				return "", err
			}
		}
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
