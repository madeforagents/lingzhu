package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestViewBusinessBoundary keeps views and business files on their sides of the app boundary.
func TestViewBusinessBoundary(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		view := strings.HasSuffix(entry.Name(), "_view.go") || strings.HasPrefix(entry.Name(), "view_")
		for _, imp := range file.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)
			if view {
				switch {
				case strings.HasPrefix(importPath, "lingzhu/internal/storage/"),
					strings.HasPrefix(importPath, "lingzhu/internal/assistant/llm"),
					importPath == "database/sql",
					importPath == "net/http":
					t.Errorf("%s imports %s", path, importPath)
				}
				continue
			}
			switch {
			case strings.HasPrefix(importPath, "github.com/egoist/mygo/ui"),
				strings.HasPrefix(importPath, "lingzhu/internal/ui/components"),
				strings.HasPrefix(importPath, "lingzhu/internal/ui/views"):
				t.Errorf("%s imports %s", path, importPath)
			}
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if view {
				unary, ok := node.(*ast.UnaryExpr)
				if !ok || unary.Op != token.AND {
					return true
				}
				selector, ok := unary.X.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				receiver, ok := selector.X.(*ast.Ident)
				if ok && receiver.Name == "a" && selector.Sel.Name != "view" && selector.Sel.Name != "Win" {
					t.Errorf("%s exposes business state &a.%s", path, selector.Sel.Name)
				}
				return true
			}
			selector, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			receiver, ok := selector.X.(*ast.Ident)
			if ok && receiver.Name == "a" && selector.Sel.Name == "view" {
				t.Errorf("%s touches the frame state", path)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestCoreLayersStayOutOfUIAndApp keeps assistant, workspace and storage independent of the interface layers.
func TestCoreLayersStayOutOfUIAndApp(t *testing.T) {
	for _, name := range []string{"assistant", "workspace", "storage", "locales"} {
		root := filepath.Join("..", name)
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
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
					strings.HasPrefix(importPath, "lingzhu/internal/ui/"),
					importPath == "lingzhu/internal/app",
					strings.HasPrefix(importPath, "lingzhu/internal/app/"):
					t.Errorf("%s imports %s", path, importPath)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
