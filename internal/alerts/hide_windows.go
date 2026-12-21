//go:build windows

package alerts

import (
	"os/exec"
	"syscall"
)

// hideWindow stops PowerShell flashing a console window (CREATE_NO_WINDOW).
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
