package views

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// The views package draws from props and does not import the app or its persistence.
func TestNoAppOrStoreImports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range file.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			switch path {
			case "lingzhu/internal/app", "lingzhu/internal/storage/store", "lingzhu/internal/assistant/llm":
				t.Errorf("%s imports %s", name, path)
			}
		}
	}
}
