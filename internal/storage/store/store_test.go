package store

import (
	"testing"
)

// An empty directory has no data directory to open.
func TestOpenWithoutDir(t *testing.T) {
	if _, err := Open(""); err == nil {
		t.Error("no error for an empty directory")
	}
}
