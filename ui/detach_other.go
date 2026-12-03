//go:build !linux

package ui

import "os/exec"

// detach 在非 Linux 上不做处理：Windows 没有会话这层概念，启动的进程本身就是
// 独立窗口；macOS 用 root 跑整个程序，不涉及这里的重启。
func detach(*exec.Cmd) {}
