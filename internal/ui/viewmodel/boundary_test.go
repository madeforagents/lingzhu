package viewmodel

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// The viewmodel package stays free of the UI and of the app's composition root.
func TestNoUIOrAppImports(t *testing.T) {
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
			if path == "github.com/egoist/mygo/ui" || path == "lingzhu/internal/ui/components" || path == "lingzhu/internal/ui/views" || path == "lingzhu/internal/app" {
				t.Errorf("%s imports %s", name, path)
			}
		}
	}
}
