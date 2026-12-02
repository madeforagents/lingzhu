package openapp

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// Apps lists the applications each platform offers.
func TestApps(t *testing.T) {
	var want []App
	switch runtime.GOOS {
	case "windows":
		want = []App{VSCode, Explorer, PowerShell}
	case "darwin":
		want = []App{VSCode, Explorer}
	default:
		want = []App{VSCode, Explorer}
	}
	if got := Apps(); !slices.Equal(got, want) {
		t.Errorf("Apps() = %v, want %v", got, want)
	}
}

// Open refuses a folder that does not exist.
func TestOpenRejectsMissingWorkspace(t *testing.T) {
	err := Open(VSCode, filepath.Join(t.TempDir(), "missing"))
	if !errors.Is(err, ErrWorkspaceMissing) {
		t.Fatalf("Open error %v", err)
	}
}

// A platform command rejects an application it does not offer.
func TestCommandRejectsUnsupportedApp(t *testing.T) {
	if _, err := command(App("unknown"), t.TempDir()); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("command error %v", err)
	}
}

// dirExists accepts folders and refuses files.
func TestDirExists(t *testing.T) {
	dir := t.TempDir()
	if !dirExists(dir) {
		t.Errorf("%q is not a folder", dir)
	}
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if dirExists(file) {
		t.Errorf("%q is not a folder", file)
	}
}
