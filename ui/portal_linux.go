//go:build linux

package ui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// EnablePortalFileChooser 让 GTK 的文件选择框走 XDG 门户
// （org.freedesktop.portal.FileChooser），而不是 GTK 自己画的那个。
//
// mygo 用的是 gtk_file_chooser_native_new，GTK3 对它的处理是：设了 GTK_USE_PORTAL=1
// 就转手给门户（KDE 上是 Plasma 自己的对话框，和系统其余部分一套观感），否则回落到
// 内置的 GTK 对话框。
//
// 只在门户真的在跑的时候设：门户没起来时留着这个变量，点「选择…」会变成没反应。
// 返回值是给日志用的一句说明，空表示没动。
func EnablePortalFileChooser() string {
	if v := os.Getenv("GTK_USE_PORTAL"); v != "" {
		return "沿用环境变量 GTK_USE_PORTAL=" + v
	}
	// 门户会用 /proc/<pid>/root 判断「这进程是不是我的」，而带文件能力的进程
	// （setcap 之后就是这个样子）对同用户也不可读——实测 prctl(PR_SET_DUMPABLE, 1)
	// 能改回标志位，但仍被 cap_ptrace_access_check 拦住。这种情况下门户会回
	// AccessDenied / "Could not register app ID"，选择框根本弹不出来，宁可不切。
	if d := dumpable(); d != 1 {
		return fmt.Sprintf("进程是 non-dumpable（dumpable=%d，多半是带 cap_net_bind_service 运行），门户会拒绝它，文件选择框仍用 GTK 自带的", d)
	}
	if !portalRunning() {
		return ""
	}
	// 必须先于 GTK 初始化：GTK 是在 gtk_init 时读这个变量的。
	_ = os.Setenv("GTK_USE_PORTAL", "1")
	return "文件选择框走 XDG 门户（org.freedesktop.portal.FileChooser）"
}

// portalRunning 问 D-Bus「org.freedesktop.portal.Desktop 这个总线名有人在用吗」。
// busctl 是 systemd 带的，gdbus 是 glib 带的，一般至少有一个。
func portalRunning() bool {
	if _, err := exec.LookPath("busctl"); err == nil {
		return exec.Command("busctl", "--user", "status", "org.freedesktop.portal.Desktop").Run() == nil
	}
	if _, err := exec.LookPath("gdbus"); err == nil {
		out, err := exec.Command("gdbus", "call", "--session",
			"--dest", "org.freedesktop.DBus", "--object-path", "/org/freedesktop/DBus",
			"--method", "org.freedesktop.DBus.NameHasOwner",
			"org.freedesktop.portal.Desktop").Output()
		return err == nil && strings.Contains(string(out), "true")
	}
	return false
}

// PR_GET_DUMPABLE
const prGetDumpable = 3

// dumpable 读 PR_GET_DUMPABLE：1 = 普通进程，2 = 带能力/提权过的进程，
// 0 = 已被显式关掉。
func dumpable() int {
	r, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prGetDumpable, 0, 0)
	if errno != 0 {
		return -1
	}
	return int(r)
}
