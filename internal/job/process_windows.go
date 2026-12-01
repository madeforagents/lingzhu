//go:build windows

package job

import (
	"os/exec"
	"strconv"
	"syscall"
)

// createNewProcessGroup starts the command as its own process group.
const createNewProcessGroup = 0x00000200

// configure puts the command in its own process group, so its children stop with it.
func configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup}
}

// terminate asks the command's process tree to close.
func terminate(cmd *exec.Cmd) {
	taskkill(cmd, false)
}

// kill stops the command's process tree now.
func kill(cmd *exec.Cmd) {
	taskkill(cmd, true)
}

// taskkill ends a process and its children.
func taskkill(cmd *exec.Cmd, force bool) {
	if cmd.Process == nil {
		return
	}
	args := []string{"/PID", strconv.Itoa(cmd.Process.Pid), "/T"}
	if force {
		args = append(args, "/F")
	}
	kill := exec.Command("taskkill", args...)
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = kill.Run()
}
