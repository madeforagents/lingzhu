package instructions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Instructions come from the global file and from every project directory
// between the workspace and the root, nearest first.
func TestDiscoverScope(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	global := t.TempDir()
	writeFile(t, filepath.Join(global, "AGENTS.md"), "global")
	writeFile(t, filepath.Join(root, "AGENTS.md"), "root")
	sub := filepath.Join(root, "sub")
	writeFile(t, filepath.Join(sub, "CLAUDE.md"), "sub")
	workspace := filepath.Join(sub, "project")
	writeFile(t, filepath.Join(workspace, "AGENTS.md"), "project")

	snapshot := Discover(workspace, global, t.TempDir())
	want := "global\n\nproject\n\nsub\n\nroot"
	var got []string
	for _, line := range strings.Split(snapshot.Text, "\n") {
		switch line {
		case "global", "project", "sub", "root":
			got = append(got, line)
		}
	}
	if strings.Join(got, " ") != strings.ReplaceAll(want, "\n\n", " ") {
		t.Fatalf("order %v, want %q\n%s", got, want, snapshot.Text)
	}
	if len(snapshot.Digests) != 4 {
		t.Errorf("digests %v", snapshot.Digests)
	}
}

// AGENTS.md stands in for CLAUDE.md in the same directory.
func TestDiscoverPrefersAgents(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".git"), "")
	writeFile(t, filepath.Join(dir, "AGENTS.md"), "agents")
	writeFile(t, filepath.Join(dir, "CLAUDE.md"), "claude")

	snapshot := Discover(dir, "", "")
	if !strings.Contains(snapshot.Text, "agents") || strings.Contains(snapshot.Text, "claude") {
		t.Errorf("instructions %q", snapshot.Text)
	}
}

// The global AGENTS.md falls back to ~/.claude/CLAUDE.md.
func TestDiscoverGlobalFallback(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".claude", "CLAUDE.md"), "home")

	snapshot := Discover("", t.TempDir(), home)
	if !strings.Contains(snapshot.Text, "home") {
		t.Errorf("instructions %q", snapshot.Text)
	}
}

// A refresh sees a file written after the first snapshot.
func TestCacheRefresh(t *testing.T) {
	workspace := t.TempDir()
	writeFile(t, filepath.Join(workspace, ".git"), "")
	cache := NewCache("")
	t.Cleanup(cache.Close)

	if got := cache.Snapshot(workspace); got.Text != "" {
		t.Fatalf("initial instructions %q", got.Text)
	}
	writeFile(t, filepath.Join(workspace, "AGENTS.md"), "changed")
	cache.Refresh(workspace)
	if got := cache.Snapshot(workspace); !strings.Contains(got.Text, "changed") {
		t.Errorf("refreshed instructions %q", got.Text)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
