// Package openapp opens workspace folders in desktop applications.
package openapp

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// App identifies a desktop application that can open a workspace folder.
type App string

const (
	// VSCode opens the folder in Visual Studio Code.
	VSCode App = "vscode"
	// Explorer shows the folder in the platform's file manager.
	Explorer App = "explorer"
	// PowerShell opens a PowerShell session in the folder.
	PowerShell App = "powershell"
)

var (
	// ErrWorkspaceMissing reports a folder that does not exist.
	ErrWorkspaceMissing = errors.New("workspace does not exist")
	// ErrUnsupported reports an application this platform does not offer.
	ErrUnsupported = errors.New("application is not supported")
	// ErrNotInstalled reports an application the platform does not have.
	ErrNotInstalled = errors.New("application is not installed")
)

// Apps returns the desktop applications supported on this platform.
func Apps() []App {
	switch runtime.GOOS {
	case "windows":
		return []App{VSCode, Explorer, PowerShell}
	case "darwin":
		return []App{VSCode, Explorer}
	default:
		return []App{VSCode, Explorer}
	}
}

// Open starts app in dir and reports a launch failure without waiting for the app to exit.
func Open(app App, dir string) error {
	if !dirExists(dir) {
		return ErrWorkspaceMissing
	}
	dir = filepath.Clean(dir)
	if app == PowerShell {
		return openPowerShell(dir)
	}
	cmd, err := command(app, dir)
	if err != nil {
		return err
	}
	configure(cmd, app)
	if runtime.GOOS == "darwin" || (runtime.GOOS == "windows" && app == VSCode) {
		return cmd.Run()
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// command builds the platform command that opens dir in app.
func command(app App, dir string) (*exec.Cmd, error) {
	switch runtime.GOOS {
	case "windows":
		return windowsCommand(app, dir)
	case "darwin":
		return darwinCommand(app, dir)
	default:
		return linuxCommand(app, dir)
	}
}

// windowsCommand builds the command that opens dir in app on Windows.
func windowsCommand(app App, dir string) (*exec.Cmd, error) {
	switch app {
	case VSCode:
		if _, err := exec.LookPath("code"); err != nil {
			return nil, ErrNotInstalled
		}
		return exec.Command("cmd", "/C", "code", dir), nil
	case Explorer:
		return exec.Command("explorer", dir), nil
	default:
		return nil, ErrUnsupported
	}
}

// darwinCommand builds the command that opens dir in app on macOS.
func darwinCommand(app App, dir string) (*exec.Cmd, error) {
	switch app {
	case VSCode:
		return exec.Command("open", "-a", "Visual Studio Code", dir), nil
	case Explorer:
		return exec.Command("open", dir), nil
	default:
		return nil, ErrUnsupported
	}
}

// linuxCommand builds the command that opens dir in app on Linux.
func linuxCommand(app App, dir string) (*exec.Cmd, error) {
	switch app {
	case VSCode:
		return exec.Command("code", dir), nil
	case Explorer:
		return exec.Command("xdg-open", dir), nil
	default:
		return nil, ErrUnsupported
	}
}

// dirExists reports whether dir is an existing folder.
func dirExists(dir string) bool {
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}
