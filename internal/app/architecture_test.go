package app

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestViewBusinessBoundary keeps the view files and the business files on their sides: views may import the UI, business files may not, and only views touch the frame state.
func TestViewBusinessBoundary(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		view := strings.HasSuffix(name, "_view.go") || strings.HasPrefix(name, "view_")
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range file.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			if view {
				switch path {
				case "lingzhu/internal/storage/store", "lingzhu/internal/assistant/llm", "database/sql", "net/http":
					t.Errorf("%s imports %s", name, path)
				}
				continue
			}
			switch path {
			case "github.com/egoist/mygo/ui", "lingzhu/internal/ui/components", "lingzhu/internal/ui/views":
				t.Errorf("%s imports %s", name, path)
			}
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if view {
			for _, banned := range []string{"a.store.", "a.jobs.", "a.lister."} {
				if strings.Contains(string(data), banned) {
					t.Errorf("%s calls %s", name, strings.TrimSuffix(banned, "."))
				}
			}
			continue
		}
		if strings.Contains(string(data), "a.view.") {
			t.Errorf("%s touches the frame state", name)
		}
	}
}
