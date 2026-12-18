package instructions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Nested brings the instruction files between the workspace and a read target, leaving the workspace's own file to the snapshot.
func TestNestedChain(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("AGENTS.md", "root rules")
	write("sub/AGENTS.md", "sub rules")
	write("sub/deep/AGENTS.md", "deep rules")
	write("sub/deep/file.go", "package deep\n")

	cache := NewCache("")
	defer cache.Close()
	text := cache.Nested(dir, filepath.Join(dir, "sub", "deep", "file.go"))
	if !strings.Contains(text, "sub rules") || !strings.Contains(text, "deep rules") {
		t.Errorf("nested %q", text)
	}
	_, files := cache.NestedWithFiles(dir, filepath.Join(dir, "sub", "deep", "file.go"))
	if len(files) != 2 || !strings.HasSuffix(files[0], filepath.Join("sub", "AGENTS.md")) || !strings.HasSuffix(files[1], filepath.Join("sub", "deep", "AGENTS.md")) {
		t.Errorf("nested files %q", files)
	}
	if strings.Contains(text, "root rules") {
		t.Errorf("workspace file repeated in nested %q", text)
	}
	if got := cache.Nested(dir, filepath.Join(dir, "top.go")); got != "" {
		t.Errorf("nested at the workspace root %q", got)
	}
	outside := filepath.Join(t.TempDir(), "elsewhere.go")
	if got := cache.Nested(dir, outside); got != "" {
		t.Errorf("nested outside the workspace %q", got)
	}
}
