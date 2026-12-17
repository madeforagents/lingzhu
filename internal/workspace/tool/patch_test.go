package tool

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"
)

// A patch adds, updates and deletes files in one call, backing each one up first.
func TestPatchAddUpdateDelete(t *testing.T) {
	env := testEnv(t)
	backups := map[string]bool{}
	env.Backup = func(path string, existed bool, _ os.FileMode, _ string) error {
		backups[path] = existed
		return nil
	}
	patch := "*** Begin Patch\n" +
		"*** Add File: pkg/new.txt\n" +
		"+one\n" +
		"+two\n" +
		"*** Update File: pkg/note.md\n" +
		"@@\n" +
		" # Notes\n" +
		" \n" +
		"-Add things here.\n" +
		"+Add things.\n" +
		"*** Delete File: pkg/util.go\n" +
		"*** End Patch"
	result := runTool(t, Patch{}, env, patchInput{PatchText: patch})
	for _, want := range []string{"A pkg/new.txt", "M pkg/note.md", "D pkg/util.go"} {
		if !strings.Contains(result.Output, want) {
			t.Errorf("output %q missing %q", result.Output, want)
		}
	}
	if !strings.Contains(result.Diff, "+++ b/pkg/new.txt") || !strings.Contains(result.Diff, "+++ b/pkg/note.md") {
		t.Errorf("diff %q", result.Diff)
	}
	if data, err := os.ReadFile(filepath.Join(env.Workspace, "pkg", "new.txt")); err != nil || string(data) != "one\ntwo\n" {
		t.Errorf("new.txt %q err %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(env.Workspace, "pkg", "note.md")); err != nil || string(data) != "# Notes\n\nAdd things.\n" {
		t.Errorf("note.md %q err %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(env.Workspace, "pkg", "util.go")); !os.IsNotExist(err) {
		t.Errorf("util.go still exists err %v", err)
	}
	if backups[filepath.Join(env.Workspace, "pkg", "new.txt")] {
		t.Error("backup for the added file claims it existed")
	}
	if !backups[filepath.Join(env.Workspace, "pkg", "note.md")] || !backups[filepath.Join(env.Workspace, "pkg", "util.go")] {
		t.Errorf("backups %v", backups)
	}
}

// An update with a move renames the file and changes its content.
func TestPatchMove(t *testing.T) {
	env := testEnv(t)
	patch := "*** Begin Patch\n" +
		"*** Update File: main.go\n" +
		"*** Move to: renamed.go\n" +
		"@@\n" +
		"-\tprintln(\"hi\")\n" +
		"+\tprintln(\"bye\")\n" +
		"*** End Patch"
	result := runTool(t, Patch{}, env, patchInput{PatchText: patch})
	if !strings.Contains(result.Output, "M renamed.go") {
		t.Errorf("output %q", result.Output)
	}
	data, err := os.ReadFile(filepath.Join(env.Workspace, "renamed.go"))
	if err != nil || !strings.Contains(string(data), `println("bye")`) {
		t.Errorf("renamed.go %q err %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(env.Workspace, "main.go")); !os.IsNotExist(err) {
		t.Errorf("main.go still exists err %v", err)
	}
}

// A patch that does not verify changes nothing, even its earlier hunks.
func TestPatchVerificationIsAtomic(t *testing.T) {
	env := testEnv(t)
	patch := "*** Begin Patch\n" +
		"*** Add File: pkg/added.txt\n" +
		"+added\n" +
		"*** Update File: pkg/note.md\n" +
		"@@\n" +
		"-no such line\n" +
		"+replacement\n" +
		"*** End Patch"
	_, err := (Patch{}).Run(context.Background(), patchJSON(t, patch), env)
	if err == nil || !strings.Contains(err.Error(), "patch verification failed") {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(filepath.Join(env.Workspace, "pkg", "added.txt")); !os.IsNotExist(err) {
		t.Errorf("added.txt was created err %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(env.Workspace, "pkg", "note.md")); err != nil || string(data) != "# Notes\n\nAdd things here.\n" {
		t.Errorf("note.md changed: %q err %v", data, err)
	}
}

// Malformed patches are refused before anything is asked or written.
func TestPatchMalformed(t *testing.T) {
	env := testEnv(t)
	cases := map[string]string{
		"no begin":  "*** Add File: x.txt\n+x\n*** End Patch",
		"no end":    "*** Begin Patch\n*** Add File: x.txt\n+x",
		"empty":     "*** Begin Patch\n*** End Patch",
		"bad add":   "*** Begin Patch\n*** Add File: x.txt\nnot prefixed\n*** End Patch",
		"bad hunk":  "*** Begin Patch\n*** Frobnicate: x.txt\n*** End Patch",
		"missing":   "*** Begin Patch\n*** Update File: missing.txt\n@@\n-old\n+new\n*** End Patch",
		"delmissed": "*** Begin Patch\n*** Delete File: missing.txt\n*** End Patch",
	}
	for name, patch := range cases {
		if _, err := (Patch{}).Run(context.Background(), patchJSON(t, patch), env); err == nil {
			t.Errorf("%s: patch ran", name)
		}
	}
	if _, err := (Patch{}).Run(context.Background(), patchJSON(t, ""), env); err == nil {
		t.Error("empty patchText ran")
	}
}

// Requests name every touched file under the edit action, asking first outside the workspace.
func TestPatchRequests(t *testing.T) {
	env := testEnv(t)
	patch := "*** Begin Patch\n*** Add File: pkg/new.txt\n+x\n*** Update File: pkg/note.md\n@@\n-Add things here.\n+Add things.\n*** End Patch"
	requests, err := (Patch{}).Requests(patchJSON(t, patch), env)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0].Action != "edit" || len(requests[0].Resources) != 2 {
		t.Fatalf("requests %+v", requests)
	}
	outside := "*** Begin Patch\n*** Add File: ../outside.txt\n+x\n*** End Patch"
	requests, err = (Patch{}).Requests(patchJSON(t, outside), env)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 || requests[0].Action != "external_directory" || requests[1].Action != "edit" {
		t.Fatalf("outside requests %+v", requests)
	}
}

// Plan mode neither offers nor runs the patch tool.
func TestPatchPlanMode(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	runtime.SetPlanMode(true)
	for _, def := range runtime.Tools() {
		if def.Name == "patch" {
			t.Fatal("plan mode offers patch")
		}
	}
	patch := "*** Begin Patch\n*** Add File: x.txt\n+x\n*** End Patch"
	_, err := runtime.Execute(context.Background(), agent.ToolCall{Name: "patch", Arguments: patchArguments(t, patch)})
	if err == nil || !strings.Contains(err.Error(), "plan mode") {
		t.Errorf("plan patch err %v", err)
	}
}

// patchJSON marshals one patch call the way the model sends it.
func patchJSON(t *testing.T, patch string) []byte {
	t.Helper()
	data, err := json.Marshal(patchInput{PatchText: patch})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// patchArguments is patchJSON as a tool call argument string.
func patchArguments(t *testing.T, patch string) string {
	t.Helper()
	return string(patchJSON(t, patch))
}
