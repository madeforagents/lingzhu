package viewmodel

import "path/filepath"

// WorkspaceName returns the folder name shown for a workspace path.
func WorkspaceName(path string) string {
	clean := filepath.Clean(path)
	name := filepath.Base(clean)
	if name == "" || name == "." || name == string(filepath.Separator) {
		return clean
	}
	return name
}
