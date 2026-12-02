package components

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoBusinessImports keeps components limited to presentation and interaction.
func TestNoBusinessImports(t *testing.T) {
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
			case strings.HasPrefix(importPath, "lingzhu/internal/app"),
				strings.HasPrefix(importPath, "lingzhu/internal/assistant/"),
				strings.HasPrefix(importPath, "lingzhu/internal/storage/"),
				strings.HasPrefix(importPath, "lingzhu/internal/workspace/"):
				t.Errorf("%s imports %s", path, importPath)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
