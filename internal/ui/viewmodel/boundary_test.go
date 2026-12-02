package viewmodel

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoUIOrAppImports keeps viewmodel independent of the UI and composition root.
func TestNoUIOrAppImports(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range file.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)
			switch {
			case strings.HasPrefix(importPath, "github.com/egoist/mygo/ui"),
				strings.HasPrefix(importPath, "lingzhu/internal/ui/components"),
				strings.HasPrefix(importPath, "lingzhu/internal/ui/views"),
				strings.HasPrefix(importPath, "lingzhu/internal/app"):
				t.Errorf("%s imports %s", path, importPath)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
