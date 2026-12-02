//go:build !windows

package openapp

import "os/exec"

// configure leaves the platform command as it is.
func configure(*exec.Cmd, App) {}

// openPowerShell reports that PowerShell is not offered here.
func openPowerShell(string) error { return ErrUnsupported }
