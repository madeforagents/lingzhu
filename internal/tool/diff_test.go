package tool

import (
	"strings"
	"testing"
)

// DiffStats reads a diff's file and its added and removed lines.
func TestDiffStats(t *testing.T) {
	path, additions, deletions := DiffStats("--- a/main.go\n+++ b/main.go\n@@ -1 +1 @@\n-old\n+new\n")
	if path != "main.go" || additions != 1 || deletions != 1 {
		t.Errorf("path %q, +%d, -%d", path, additions, deletions)
	}
}

// DiffLines drops only the diff's own file headers, not changed lines that
// happen to begin with dashes or pluses.
func TestDiffLinesKeepsChangedDashes(t *testing.T) {
	lines := DiffLines("--- a/x\n+++ b/x\n@@ -1 +1 @@\n--- old comment\n+++ new comment\n")
	if len(lines) != 3 || lines[1] != "--- old comment" || lines[2] != "+++ new comment" {
		t.Errorf("lines %q", lines)
	}
}

// A diff longer than the bound is cut, with a marker where it stopped.
func TestDiffLinesBound(t *testing.T) {
	var b strings.Builder
	b.WriteString("--- a/x\n+++ b/x\n")
	for i := 0; i < diffMaxLines+10; i++ {
		b.WriteString("+line\n")
	}
	lines := DiffLines(b.String())
	if len(lines) != diffMaxLines+1 || lines[len(lines)-1] != "…" {
		t.Errorf("%d lines, last %q", len(lines), lines[len(lines)-1])
	}
}

// ShellExit reads the exit code a shell result appended to its output.
func TestShellExit(t *testing.T) {
	if code, ok := ShellExit("out\n(exit code 2)\n"); !ok || code != 2 {
		t.Errorf("exit %d, %v", code, ok)
	}
	if _, ok := ShellExit("all good\n"); ok {
		t.Error("read an exit code from a successful command")
	}
}

// A timed-out shell result is told apart from a successful one.
func TestShellTimedOut(t *testing.T) {
	if !ShellTimedOut("out\n(command timed out after 2m0s)") {
		t.Error("missed a timeout")
	}
	if !ShellTimedOut("out\n(command timed out after 2m0s)\n") {
		t.Error("missed a timeout with a trailing line break")
	}
	if ShellTimedOut("out\n(exit code 1)") {
		t.Error("read a timeout from a failed command")
	}
	// A command whose own output mentions the marker is not a timeout.
	if ShellTimedOut("grep: (command timed out after 2m0s)\nmore output\n") {
		t.Error("read a timeout from command output")
	}
}
