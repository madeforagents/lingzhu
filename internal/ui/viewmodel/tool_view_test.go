package viewmodel

import (
	"strings"
	"testing"

	"lingzhu/internal/locales"
)

// ToolMetaFor reads a row's arguments and search counts from its call and output.
func TestToolMetaFor(t *testing.T) {
	text := locales.In("en")
	read := ToolMetaForRoot("read", `{"path":"pkg/main.go","offset":11,"limit":20}`, "x", "", text)
	if read.Summary != "main.go" || len(read.Args) != 2 || read.Args[0] != "offset=11" || read.Args[1] != "limit=20" {
		t.Errorf("read meta %+v", read)
	}
	grep := ToolMetaForRoot("grep", `{"path":"internal","pattern":"func main","include":"*.go"}`, "Found 3 matches\ninternal/a.go:\n  Line 1: x", "", text)
	if grep.Summary != "internal" || grep.Matches != 3 || len(grep.Args) != 2 || grep.Args[0] != "pattern=func main" || grep.Args[1] != "include=*.go" {
		t.Errorf("grep meta %+v", grep)
	}
	rooted := ToolMetaForRoot("grep", `{"pattern":"needle"}`, "Found 1 match\nx", `D:\work\repo`, text)
	if rooted.Summary != "/" || len(rooted.Args) != 1 || rooted.Args[0] != "pattern=needle" {
		t.Errorf("rooted grep meta %+v", rooted)
	}
	if got := DirectoryLabel(`D:\work\repo\pkg`, `D:\work\repo`); got != "pkg" {
		t.Errorf("directory %q", got)
	}
	if got := RelativePathLabel(`D:\work\repo\pkg\AGENTS.md`, `D:\work\repo`); got != "pkg/AGENTS.md" {
		t.Errorf("relative file %q", got)
	}
	glob := ToolMetaForRoot("glob", `{"pattern":"**/*.go"}`, "a.go\nb.go", "", text)
	if glob.Summary != "/" || glob.Matches != 2 || len(glob.Args) != 1 || glob.Args[0] != "pattern=**/*.go" {
		t.Errorf("glob meta %+v", glob)
	}
	fetch := ToolMetaForRoot("webfetch", `{"url":"https://example.com/docs"}`, "", "", text)
	if fetch.Link != "https://example.com/docs" || fetch.Label != "Fetch" {
		t.Errorf("fetch meta %+v", fetch)
	}
	skill := ToolMetaForRoot("skill", `{"id":"release-notes"}`, "", "", text)
	if skill.Skill != "release-notes" {
		t.Errorf("skill meta %+v", skill)
	}
}

// WebLinks lists unique http links and trims sentence punctuation.
func TestWebLinks(t *testing.T) {
	out := "1. [A](https://example.com/a)\n   snippet\n2. [B](https://example.com/b).\nSee also https://example.com/a and (https://example.org/c)."
	got := WebLinks(out)
	want := []string{"https://example.com/a", "https://example.com/b", "https://example.org/c"}
	if len(got) != len(want) {
		t.Fatalf("links %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("link %d %q, want %q", i, got[i], want[i])
		}
	}
}

// CleanTerminalText strips ANSI escapes and normalizes line endings.
func TestCleanTerminalText(t *testing.T) {
	got := CleanTerminalText("\x1b[31mred\x1b[0m\r\nline2\rline3\n\n")
	if got != "red\nline2\nline3" {
		t.Errorf("clean %q", got)
	}
	if got := CleanTerminalText("a\x1b]0;title\x07b\x1b[1;32mgreen\x1b[0m"); got != "abgreen" {
		t.Errorf("osc %q", got)
	}
	if !ShellLargeOutput(strings.Repeat("x", 9*1024)) {
		t.Error("large output was not detected")
	}
}

// ParseFileChanges splits multi-file diffs and finds created and deleted files.
func TestParseFileChanges(t *testing.T) {
	diff := "--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-old\n+new\n--- a/b.go\n+++ b/b.go\n@@ -1 +1 @@\n-x\n+y\n"
	changes := ParseFileChanges("patch", "", diff, "Success. Updated the following files:\nM a.go\nM b.go")
	if len(changes) != 2 || changes[0].Path != "a.go" || changes[1].Path != "b.go" {
		t.Fatalf("changes %+v", changes)
	}
	created := ParseFileChanges("write", `{"path":"new.go"}`, "--- a/new.go\n+++ b/new.go\n@@ -0,0 +1 @@\n+hi\n", "Created file successfully: new.go")
	if len(created) != 1 || created[0].Kind != FileCreated || created[0].Additions != 1 {
		t.Errorf("created %+v", created)
	}
	deleted := ParseFileChanges("patch", "", "--- a/old.go\n+++ b/old.go\n@@ -1 +0,0 @@\n-bye\n", "Success. Updated the following files:\nD old.go")
	if len(deleted) != 1 || deleted[0].Kind != FileDeleted || deleted[0].Deletions != 1 {
		t.Errorf("deleted %+v", deleted)
	}
	added := ParseFileChanges("patch", "", "--- a/new.go\n+++ b/new.go\n@@ -0,0 +1 @@\n+hi\n", "Success. Updated the following files:\nA new.go")
	if len(added) != 1 || added[0].Kind != FileCreated || added[0].Additions != 1 {
		t.Errorf("added %+v", added)
	}
}

// WordDiff finds the changed runs inside a replaced line.
func TestWordDiff(t *testing.T) {
	oldParts, newParts := WordDiff("go test ./old", "go test ./new")
	var oldText, newText string
	var oldChanged, newChanged string
	for _, p := range oldParts {
		oldText += p.Text
		if p.Changed {
			oldChanged += p.Text
		}
	}
	for _, p := range newParts {
		newText += p.Text
		if p.Changed {
			newChanged += p.Text
		}
	}
	if oldText != "go test ./old" || newText != "go test ./new" {
		t.Fatalf("parts %q / %q", oldText, newText)
	}
	if !strings.Contains(oldChanged, "old") || !strings.Contains(newChanged, "new") || strings.Contains(newChanged, "go test") {
		t.Errorf("changed runs %q / %q", oldChanged, newChanged)
	}
}

// LabelForTools follows OpenCode's activity categories and names.
func TestLabelForTools(t *testing.T) {
	text := locales.In("en")
	tools := []PartRef{
		{Part: &Part{Type: PartTool, Tool: "edit", Input: `{"path":"a.go"}`}},
		{Part: &Part{Type: PartTool, Tool: "write", Input: `{"path":"pkg/b.go"}`}},
		{Part: &Part{Type: PartTool, Tool: "read", Input: `{"path":"r1.go"}`}},
		{Part: &Part{Type: PartTool, Tool: "read", Input: `{"path":"r2.go"}`}},
		{Part: &Part{Type: PartTool, Tool: "grep", Input: `{"pattern":"x"}`}},
		{Part: &Part{Type: PartTool, Tool: "shell", Input: `{"command":"ls"}`}},
		{Part: &Part{Type: PartTool, Tool: "websearch", Input: `{"query":"go"}`}},
		{Part: &Part{Type: PartTool, Tool: "webfetch", Input: `{"url":"https://example.com"}`}},
		{Part: &Part{Type: PartTool, Tool: "skill", Input: `{"id":"notes"}`}},
		{Part: &Part{Type: PartTool, Tool: "question", Input: `{}`}},
	}
	label := ToolGroupLabel(tools, text)
	want := "Edited a.go, b.go · Ran 1 command · Used Ask · Read 2 files, 1 search, 1 web search, 1 page, 1 skill"
	if label != want {
		t.Errorf("label %q, want %q", label, want)
	}
	model := LabelForTools(tools, text)
	if model.Text != want || len(model.Cars) != 4 {
		t.Errorf("model %+v", model)
	}
	more := []PartRef{
		{Part: &Part{Type: PartTool, Tool: "edit", Input: `{"path":"a.go"}`}},
		{Part: &Part{Type: PartTool, Tool: "edit", Input: `{"path":"b.go"}`}},
		{Part: &Part{Type: PartTool, Tool: "edit", Input: `{"path":"c.go"}`}},
	}
	if got := ToolGroupLabel(more, text); got != "Edited 3 files" {
		t.Errorf("edit count %q", got)
	}
	pending := []PartRef{{Part: &Part{Type: PartTool, Tool: "read", Status: PartStreaming, Input: `{"path"`}}}
	if got := ToolGroupLabel(pending, text); got != "Read" {
		t.Errorf("pending read %q", got)
	}
}
