//go:build linux

package ui

import (
	"os/exec"
	"syscall"
)

// detach 让新进程脱离当前会话：关掉终端不会把新窗口一起带走。
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
