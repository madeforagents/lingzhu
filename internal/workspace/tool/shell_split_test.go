package tool

import (
	"encoding/json"
	"strings"
	"testing"

	"lingzhu/internal/assistant/permission"
)

// Compound commands split at top-level separators only.
func TestShellSubcommands(t *testing.T) {
	got := shellSubcommands(`git status && echo "a;b|c" | head -5; FOO=1 go test ./... || true`)
	want := []string{`git status`, `echo "a;b|c"`, `head -5`, `FOO=1 go test ./...`, `true`}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("split %q, want %q", got, want)
	}
	if got := shellSavePattern("git status --porcelain"); got != "git status *" {
		t.Errorf("pattern %q", got)
	}
	if got := shellSavePattern("FOO=1 go test ./..."); got != "go test *" {
		t.Errorf("env pattern %q", got)
	}
	if got := shellSavePattern("ls"); got != "ls *" {
		t.Errorf("single pattern %q", got)
	}
}

// A compound request asks per subcommand and a saved prefix settles only its own.
func TestShellRequestsPrefix(t *testing.T) {
	env := testEnv(t)
	requests, err := (Shell{}).Requests(json.RawMessage(`{"command":"git status --porcelain && rm -rf build"}`), env)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 {
		t.Fatalf("requests %+v", requests)
	}
	req := requests[0]
	if len(req.Resources) != 2 || req.Resources[0] != "git status --porcelain" || req.Save[0] != "git status *" {
		t.Errorf("request %+v", req)
	}
	saved := []permission.Rule{{Action: "shell", Resource: "git status *", Effect: permission.Allow}}
	if got := permission.Check(nil, saved, permission.Request{Action: "shell", Resources: []string{"git status --short"}, Save: []string{"git status *"}}); got != permission.Allow {
		t.Errorf("saved prefix check = %v", got)
	}
	if got := permission.Check(nil, saved, req); got != permission.Ask {
		t.Errorf("compound with an unsaved part = %v, want ask", got)
	}
}
