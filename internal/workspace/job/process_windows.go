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

// terminate ends a command's process tree now; Windows has no signal a console command catches.
func terminate(cmd *exec.Cmd) {
	kill(cmd)
}

// kill stops the command's process tree now.
func kill(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	args := []string{"/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F"}
	kill := exec.Command("taskkill", args...)
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = kill.Run()
}
