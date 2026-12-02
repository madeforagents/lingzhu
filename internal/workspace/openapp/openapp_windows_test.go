//go:build windows

package openapp

import (
	"os/exec"
	"testing"
)

// Console commands keep their console hidden.
func TestConfigureHidesConsole(t *testing.T) {
	cmd := exec.Command("cmd")
	configure(cmd, VSCode)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.HideWindow {
		t.Errorf("SysProcAttr %+v", cmd.SysProcAttr)
	}
}

// Explorer opens its folder window visibly.
func TestConfigureLeavesExplorerVisible(t *testing.T) {
	cmd := exec.Command("explorer")
	configure(cmd, Explorer)
	if cmd.SysProcAttr != nil && cmd.SysProcAttr.HideWindow {
		t.Errorf("SysProcAttr %+v", cmd.SysProcAttr)
	}
}
