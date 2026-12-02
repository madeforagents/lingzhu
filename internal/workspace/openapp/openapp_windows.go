//go:build windows

package openapp

import (
	"errors"
	"os/exec"
	"syscall"
	"unsafe"
)

// configure hides the console a command would open, leaving GUI windows as they are.
func configure(cmd *exec.Cmd, app App) {
	if app == Explorer {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

// shellExecuteW calls ShellExecuteW from shell32.dll.
var shellExecuteW = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")

// openPowerShell opens a visible PowerShell window in dir through the shell.
func openPowerShell(dir string) error {
	return shellExecutePowerShell("-NoExit -NoLogo", dir)
}

// shellExecutePowerShell runs powershell.exe with params in dir through the shell.
func shellExecutePowerShell(params, dir string) error {
	exe, err := exec.LookPath("powershell")
	if err != nil {
		return ErrNotInstalled
	}
	verb, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	args, err := syscall.UTF16PtrFromString(params)
	if err != nil {
		return err
	}
	cwd, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	const swShowNormal = 1
	ret, _, _ := shellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		uintptr(unsafe.Pointer(args)),
		uintptr(unsafe.Pointer(cwd)),
		swShowNormal,
	)
	if ret <= 32 {
		return errors.New("could not open PowerShell")
	}
	return nil
}
