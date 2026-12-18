package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo/ui"
)

// testImageDataURI makes a tiny PNG data URI for read image tests.
func testImageDataURI(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.Set(x, y, color.RGBA{R: 200, G: 60, B: 40, A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

// openDisclosure clicks a disclosure by its accessible name.
func openDisclosure(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleDisclosure, name)
	if !ok {
		t.Fatalf("no disclosure %q in %q", name, tt.Texts())
	}
	tt.ClickAt(info.Bounds.Center())
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
}

// Tool rows show read offsets and limits, grep arguments and match counts.
func TestToolRowsShowArgsAndMatches(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"pkg/main.go","offset":11,"limit":20}`, Output: "x"},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "grep", Input: `{"path":"internal","pattern":"func main","include":"*.go"}`, Output: "Found 3 matches\ninternal/a.go:\n  Line 1: x"},
		},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	openDisclosure(t, tt, a.text.ToolGroupRead()+" 1 file, 1 search")
	for _, want := range []string{"main.go", "offset=11", "limit=20", "internal", "pattern=func main", "include=*.go", "3 matches"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if tt.HasText("internal/a.go:") {
		t.Errorf("grep raw output shows in %q", tt.Texts())
	}
	if err := tt.Click("3 matches"); err == nil {
		tt.Frame()
		if tt.HasText("internal/a.go:") {
			t.Errorf("clicking the match count opened grep output in %q", tt.Texts())
		}
	}
}

// Search rows show the directory relative to the workspace, with pattern always an argument and count as a tag.
func TestGrepDirectoryAndTag(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Temporary = false
	conv.Workspace = `D:\work\repo`
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{Type: agent.PartTool, Status: agent.PartDone, Tool: "grep", Input: `{"pattern":"needle"}`, Output: "Found 2 matches\nx"}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	openDisclosure(t, tt, a.text.ToolGroupExplore()+" 1 search")
	for _, want := range []string{"/", "pattern=needle", "2 matches"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if _, ok := tt.Find("2 matches"); !ok {
		t.Errorf("match tag missing in %q", tt.Texts())
	}
	conv.Messages[0].Parts[0].Input = `{"path":"pkg/sub","pattern":"needle"}`
	a.touch()
	tt.Frame()
	if !tt.HasText("pkg/sub") {
		t.Errorf("relative directory missing in %q", tt.Texts())
	}
}

// Consecutive plain reads share one line with their offset and limit arguments.
func TestReadsShareOneLine(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go","offset":11}`, Output: "a"},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go","limit":20}`, Output: "b"},
		},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	openDisclosure(t, tt, a.text.ToolGroupRead()+" 2 files")
	merged := false
	for _, text := range tt.Texts() {
		if strings.Contains(text, "a.go") && strings.Contains(text, "offset=11") && strings.Contains(text, "b.go") && strings.Contains(text, "limit=20") {
			merged = true
			break
		}
	}
	if !merged {
		t.Errorf("reads did not share one line in %q", tt.Texts())
	}
}

// A separate read row draws its merged read line directly without a summary group.
func TestReadsShareOneLineSeparate(t *testing.T) {
	a := New()
	a.useLanguage("en")
	a.timelineStyle = timelineSeparate
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "a"},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"b.go"}`, Output: "b"},
		},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("a.go") || !tt.HasText("b.go") {
		t.Fatalf("merged read row missing in %q", tt.Texts())
	}
	if tt.HasText(a.text.ToolGroupRead() + " 2 files") {
		t.Errorf("separate read row kept its old summary in %q", tt.Texts())
	}
}

// A long merged read line wraps on press and collapses again on a second press.
func TestLongReadGroupWraps(t *testing.T) {
	a := New()
	a.useLanguage("en")
	a.timelineStyle = timelineSeparate
	conv := a.current()
	conv.Temporary = false
	var parts []agent.Part
	for i := range 6 {
		path := fmt.Sprintf("very_long_file_name_number_%d.go", i)
		parts = append(parts, agent.Part{
			Type: agent.PartTool, Status: agent.PartDone, Tool: "read",
			Input: fmt.Sprintf(`{"path":"%s","offset":100,"limit":200}`, path), Output: "x",
		})
	}
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleAssistant, Done: true, Parts: parts}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	tt.Frame()
	var disclosure ui.AccessInfo
	found := false
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleDisclosure && strings.HasPrefix(info.Name, a.text.ToolRead()+" ") {
			disclosure = info
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("no read disclosure in %q", tt.Texts())
	}
	before := disclosure.Bounds.H
	tt.ClickAt(disclosure.Bounds.Center())
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleDisclosure && strings.HasPrefix(info.Name, a.text.ToolRead()+" ") {
			disclosure = info
			break
		}
	}
	if disclosure.Bounds.H <= before+4 {
		t.Errorf("long read row height %.1f did not grow from %.1f when opened", disclosure.Bounds.H, before)
	}
}

// Loaded instruction files show under a read row and keep it out of a merged read line.
func TestReadLoadedRow(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Temporary = false
	conv.Workspace = `D:\work\repo`
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"pkg/file.go"}`, Output: "x", Loaded: []string{`D:\work\repo\pkg\AGENTS.md`}},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "read", Input: `{"path":"a.go"}`, Output: "y"},
		},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	openDisclosure(t, tt, a.text.ToolGroupRead()+" 2 files")
	if !tt.HasText(a.text.ToolLoaded()) {
		t.Fatalf("no loaded row in %q", tt.Texts())
	}
	if !tt.HasText("pkg/AGENTS.md") {
		t.Errorf("loaded path missing in %q", tt.Texts())
	}
	foundA := false
	for _, text := range tt.Texts() {
		if strings.Contains(text, "a.go") {
			foundA = true
		}
	}
	if !foundA {
		t.Errorf("plain read missing beside loaded read in %q", tt.Texts())
	}
}

// An image returned by read shows as a thumbnail under its row.
func TestReadImageGallery(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{
			Type: agent.PartTool, Status: agent.PartDone, Tool: "read",
			Input: `{"path":"pics/cat.png"}`, Output: "Image pics/cat.png (image/png, 60 bytes as sent)",
			Image: testImageDataURI(t),
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	openDisclosure(t, tt, a.text.ToolGroupRead()+" 1 file")
	if _, ok := tt.AccessByRole(ui.RoleImage, a.text.ImageLabel()); !ok {
		t.Errorf("no read image in %q", tt.Texts())
	}
}

// Web fetch shows a clickable link and web search lists its links behind a more control.
func TestWebToolsLinks(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Temporary = false
	var links strings.Builder
	for i := range 12 {
		links.WriteString("result https://example.com/page")
		links.WriteString(string(rune('a' + i)))
		links.WriteString("\n")
	}
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "webfetch", Input: `{"url":"https://example.org/docs"}`, Output: "page text"},
		},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	openDisclosure(t, tt, a.text.ToolGroupExplore()+" 1 page")
	if !tt.HasText("https://example.org/docs") {
		t.Fatalf("no fetch link in %q", tt.Texts())
	}
	if err := tt.Click("https://example.org/docs"); err != nil {
		t.Fatal(err)
	}
	if urls := tt.OpenedURLs(); len(urls) == 0 || urls[len(urls)-1] != "https://example.org/docs" {
		t.Errorf("opened URLs %q", urls)
	}

	search := New()
	search.useLanguage("en")
	sconv := search.current()
	sconv.Temporary = false
	sconv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "websearch", Input: `{"query":"go"}`, Output: links.String()},
		},
	}}
	stt := ui.NewTester(search.View, 1000, 700)
	stt.Frame()
	openDisclosure(t, stt, search.text.ToolGroupExplore()+" 1 web search")
	openDisclosure(t, stt, search.text.ToolWebSearch()+" go")
	if !stt.HasText("https://example.com/pagea") || stt.HasText("https://example.com/pagek") {
		t.Fatalf("search links visible before more in %q", stt.Texts())
	}
	if err := stt.Click("+2 more"); err != nil {
		t.Fatal(err)
	}
	stt.Frame()
	if !stt.HasText("https://example.com/pagek") {
		t.Errorf("more search links did not appear in %q", stt.Texts())
	}
}

// A skill call reads "Loaded <name> skill" without opening its raw output.
func TestSkillLoadedRow(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{Type: agent.PartTool, Status: agent.PartDone, Tool: "skill", Input: `{"id":"release-notes"}`, Output: "secret instructions"}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	openDisclosure(t, tt, a.text.ToolGroupExplore()+" 1 skill")
	for _, want := range []string{a.text.ToolLoaded(), "release-notes", a.text.ToolLoadedKind()} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if tt.HasText("secret instructions") {
		t.Errorf("skill body shows in %q", tt.Texts())
	}
}

// Opening a shell moves its command into the console and strips ANSI escapes from output.
func TestShellConsole(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{Type: agent.PartTool, Status: agent.PartDone, Tool: "shell", Input: `{"command":"echo hi"}`, Output: "\x1b[32mhello\x1b[0m\n"}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	openDisclosure(t, tt, a.text.ToolGroupShell()+" 1 command")
	openDisclosure(t, tt, a.text.ToolShell()+" echo hi")
	if !tt.HasText("echo hi") || !tt.HasText("hello") {
		t.Fatalf("console content missing in %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.ContainsRune(text, '\x1b') {
			t.Errorf("ANSI escape left in %q", text)
		}
	}
	if err := tt.Hover("hello"); err != nil {
		t.Fatal(err)
	}
	var copyRects []ui.Rect
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == a.text.Copy() {
			copyRects = append(copyRects, info.Bounds)
		}
	}
	if len(copyRects) < 2 {
		t.Fatalf("%d copy buttons in the console, want command and output", len(copyRects))
	}
	tt.ClickAt(copyRects[0].Center())
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, a.text.Copied()); !ok {
		t.Errorf("command copy control did not report copied in %q", tt.Texts())
	}
	if err := tt.Hover("hello"); err != nil {
		t.Fatal(err)
	}
	tt.ClickAt(copyRects[len(copyRects)-1].Center())
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, a.text.Copied()); !ok {
		t.Errorf("output copy control did not report copied in %q", tt.Texts())
	}
}

// A large shell output shows a size card with an excerpt while its command stays in the trigger.
func TestShellLargeOutputCard(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Temporary = false
	output := strings.Repeat("line of output\n", 700)
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{Type: agent.PartTool, Status: agent.PartDone, Tool: "shell", Input: `{"command":"long-command"}`, Output: output}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	openDisclosure(t, tt, a.text.ToolGroupShell()+" 1 command")
	openDisclosure(t, tt, a.text.ToolShell()+" long-command")
	if !tt.HasText(a.text.ToolOutputTooLarge(viewmodel.ByteSize(len(output)))) {
		t.Errorf("no large output label in %q", tt.Texts())
	}
	if !tt.HasText("long-command") {
		t.Errorf("command disappeared from the large shell row in %q", tt.Texts())
	}
}

// A write change draws a file card with its Created badge and diff.
func TestFileCardCreated(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{
			Type: agent.PartTool, Status: agent.PartDone, Tool: "write", ToolCallID: "c1",
			Input:  `{"path":"pkg/new.go","content":"package pkg\n"}`,
			Output: "Created file successfully: pkg/new.go",
			Diff:   "--- a/pkg/new.go\n+++ b/pkg/new.go\n@@ -0,0 +1,2 @@\n+package pkg\n+var x = 1\n",
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	openDisclosure(t, tt, a.text.ToolGroupEdit()+" new.go")
	if !tt.HasText("pkg/new.go") || !tt.HasText(a.text.ToolFileCreated()) {
		t.Fatalf("file card header missing in %q", tt.Texts())
	}
	openDisclosure(t, tt, "pkg/new.go")
	if !tt.HasText("package pkg") || !tt.HasText("var x = 1") {
		t.Errorf("diff missing in %q", tt.Texts())
	}
}

// Separate file changes draw a card per file, including Deleted files.
func TestFileCardsSeparate(t *testing.T) {
	a := New()
	a.useLanguage("en")
	a.timelineStyle = timelineSeparate
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{
			Type: agent.PartTool, Status: agent.PartDone, Tool: "patch", ToolCallID: "c1",
			Input:  `{"patchText":"..."}`,
			Output: "Success. Updated the following files:\nM a.go\nD b.go",
			Diff:   "--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-old\n+new\n--- a/b.go\n+++ b/b.go\n@@ -1 +0,0 @@\n-bye\n",
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("a.go") || !tt.HasText("b.go") || !tt.HasText(a.text.ToolFileDeleted()) {
		t.Fatalf("file cards missing in %q", tt.Texts())
	}
	if tt.HasText("old") || tt.HasText("bye") {
		t.Fatalf("diffs show while cards are closed in %q", tt.Texts())
	}
	openDisclosure(t, tt, "a.go")
	if !tt.HasText("old") || !tt.HasText("new") {
		t.Errorf("a.go diff missing in %q", tt.Texts())
	}
	if tt.HasText("bye") {
		t.Errorf("b.go diff opened with a.go in %q", tt.Texts())
	}
}

// Word and syntax highlighting keep multibyte diff lines intact.
func TestFileCardUnicodeDiff(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{
			Type: agent.PartTool, Status: agent.PartDone, Tool: "edit", ToolCallID: "c1",
			Input: `{"path":"main.go"}`,
			Diff:  "--- a/main.go\n+++ b/main.go\n@@ -1 +1 @@\n-你好世界\n+你好地球\n",
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	openDisclosure(t, tt, a.text.ToolGroupEdit()+" main.go")
	openDisclosure(t, tt, "main.go")
	if !tt.HasText("你好世界") || !tt.HasText("你好地球") {
		t.Errorf("unicode diff lines missing in %q", tt.Texts())
	}
}

// Long unchanged runs in a file card fold behind a clickable count.
func TestFileCardFoldsContext(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Temporary = false
	var diff strings.Builder
	diff.WriteString("--- a/main.go\n+++ b/main.go\n@@ -1,12 +1,12 @@\n")
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&diff, " line%02d\n", i)
	}
	diff.WriteString("-old\n+new\n")
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{
			Type: agent.PartTool, Status: agent.PartDone, Tool: "edit", ToolCallID: "c1",
			Input: `{"path":"main.go"}`,
			Diff:  diff.String(),
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	openDisclosure(t, tt, a.text.ToolGroupEdit()+" main.go")
	openDisclosure(t, tt, "main.go")
	label := a.text.DiffUnchangedLines(6)
	if !tt.HasText(label) {
		t.Fatalf("no folded context row in %q", tt.Texts())
	}
	if tt.HasExactText("line05") {
		t.Fatalf("hidden context line shows before expanding in %q", tt.Texts())
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasExactText("line05") {
		t.Errorf("context line did not reveal in %q", tt.Texts())
	}
}

// A group label too wide for its row hides trailing clauses behind a +N count.
func TestGroupLabelOverflow(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Temporary = false
	var parts []agent.Part
	for i := range 12 {
		name := "a_very_long_custom_tool_name_" + string(rune('a'+i))
		parts = append(parts, agent.Part{Type: agent.PartTool, Status: agent.PartDone, Tool: name, Output: "x"})
	}
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleAssistant, Done: true, Parts: parts}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	tt.Frame()
	found := false
	for _, text := range tt.Texts() {
		if len(text) > 1 && text[0] == '+' && strings.Trim(text[1:], "0123456789") == "" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("no +N overflow count in %q", tt.Texts())
	}
	if !tt.HasText("a_very_long_custom_tool_name_a") {
		t.Errorf("first clause missing in %q", tt.Texts())
	}
}
