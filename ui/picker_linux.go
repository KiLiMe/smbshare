//go:build linux

package ui

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

// pickerTimeout 是外部选择器的上限：用户走开不点的时候别把界面卡在 busy 上。
const pickerTimeout = 10 * time.Minute

// desktopPickers 把桌面映射到它原生的选择器程序。
// Qt 桌面（KDE、LXQt）用 kdialog，GTK 桌面（GNOME、XFCE…）用 zenity，画出来各自成套。
var desktopPickers = []struct {
	bin    string
	tokens []string
}{
	{"kdialog", []string{"KDE", "LXQT", "DDE", "DEEPIN", "UKUI"}},
	{"zenity", []string{"GNOME", "UNITY", "XFCE", "CINNAMON", "MATE", "BUDGIE", "PANTHEON", "LXDE", "ELEMENTARY"}},
}

// desktopPicker 返回这块桌面该用的外部选择器；不认识就返回空串。
// desktop 一般是 XDG_CURRENT_DESKTOP，形如 "KDE" 或 "ubuntu:GNOME"。
func desktopPicker(desktop string) string {
	for _, token := range splitDesktop(desktop) {
		for _, entry := range desktopPickers {
			for _, name := range entry.tokens {
				if token == name {
					return entry.bin
				}
			}
		}
	}
	return ""
}

// splitDesktop 把 "ubuntu:GNOME" 拆成 ["UBUNTU" "GNOME"]，统一大写后比对。
// Cinnamon 一类桌面报的是 "X-Cinnamon"，去掉前缀才认得出来。
func splitDesktop(desktop string) []string {
	out := make([]string, 0, 2)
	for _, token := range strings.Split(desktop, ":") {
		token = strings.ToUpper(strings.TrimSpace(token))
		token = strings.TrimPrefix(token, "X-")
		if token != "" {
			out = append(out, token)
		}
	}
	return out
}

// pickerArgs 拼命令行：kdialog 的目录是位置参数，zenity 用 --option=值。
func pickerArgs(bin, title, start string) []string {
	if bin == "kdialog" {
		args := []string{"--title", title, "--getexistingdirectory"}
		if start != "" {
			args = append(args, start)
		}
		return args
	}
	args := []string{"--file-selection", "--directory", "--title=" + title}
	if start != "" {
		args = append(args, "--filename="+start)
	}
	return args
}

// currentDesktop 读当前桌面：少数 KDE 会话里 XDG_CURRENT_DESKTOP 是空的。
func currentDesktop() string {
	if d := os.Getenv("XDG_CURRENT_DESKTOP"); d != "" {
		return d
	}
	if os.Getenv("KDE_FULL_SESSION") != "" {
		return "KDE"
	}
	return ""
}

// pickDirExternal 是选择框的第二层：用桌面对应的外部选择器选目录。
//
// 三层阶梯里的位置（越前面越像「系统自己的东西」）：
//  1. XDG 门户（portal_linux.go，靠 GTK_USE_PORTAL）——最原生，但带文件能力的进程
//     会被门户拒服务，只在普通进程时可用；
//  2. 这里——kdialog / zenity，外部进程，有没有能力都正常；
//  3. mygo 的 GTK 对话框（ui.go 的 pickDir）——兜底，永远能用。
//
// handled=false 表示这台机器上没有能用的外部选择器（桌面不认识，或程序没装），
// 调用方应回落到第 3 层；handled=true 时 path 为空即「用户取消」。
func pickDirExternal(title, start string) (path string, handled bool) {
	bin := desktopPicker(currentDesktop())
	if _, err := exec.LookPath(bin); bin == "" || err != nil {
		return "", false
	}

	ctx, cancel := context.WithTimeout(context.Background(), pickerTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, pickerArgs(bin, title, start)...).Output()
	if err != nil {
		// 非零退出＝用户取消；超时＝同样按取消算。别让内建对话框再弹一次。
		return "", true
	}
	return strings.TrimSpace(string(out)), true
}
