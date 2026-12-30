//go:build linux

package ui

import "syscall"

// prGetDumpable 是 PR_GET_DUMPABLE 的常量。
const prGetDumpable = 3

// nonDumpable 报告当前进程是不是不可 dump。
//
// 带文件能力（setcap =ep 之后）的进程是 non-dumpable（2），XDG 门户会用
// /proc/<pid>/root 认进程，对同用户也读不到，FileChooser 请求会被拒。
// 这种情况下选择框要避开 viva 的 portal 路径，先走桌面的外部选择器
// （见 picker_linux.go 与 docs/file-chooser.md）。
func nonDumpable() bool {
	r, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prGetDumpable, 0, 0)
	if errno != 0 {
		return false
	}
	return int(r) != 1
}
