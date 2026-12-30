// 拆分点：参数页（共享目录、共享名、监听地址、账号、只读）与给 PE 的挂载示例。
// 引用方向：本文件 → widget.go（卡片与表单行）、privilege.go（授权提示条）。

package ui

import (
	"net"
	"strings"

	"github.com/vivaui/viva/app"
	vui "github.com/vivaui/viva/ui"
)

// home 是「主页」：日常要改的都在这一页，起停与状态留在顶栏。
func (u *UI) home() {
	if u.showElevate() {
		u.elevateBanner()
	}
	// 没权限监听时整块表单变灰/禁用，让人一眼看出「不是这里能解决的」，
	// 视线自然落到上面的提示条。
	disabled := u.needElevate
	section("共享", func() {
		// 目录这一栏带按钮，比别的栏宽：单独排，不塞进 row。
		vui.Column().Gap(4).Children(func() {
			vui.Text("共享目录").FontSize(12).Color(mutedColor)
			vui.Row().Gap(8).Children(func() {
				vui.TextField(&u.dir, "共享目录", "").Height(32).Grow(1).Disabled(disabled)
				if vui.Button("选择…").Disabled(disabled).Clicked() {
					u.pickDir()
				}
			})
		})
		row(sf("共享名", &u.name, disabled), sf("监听地址", &u.addr, disabled))
		// 回环地址和其它端口 PE 都连不上，而客户端那边只会「正在尝试连接」到超时，
		// 不报任何跟地址有关的话（现场踩过一次：照抄了本机自测的 127.0.0.1:4455）。
		if hint := addrHint(u.addr); hint != "" {
			warnText(hint)
		}
		row(sf("用户名", &u.user, disabled), passFieldFn("口令", &u.pass, disabled))
		// 口令每次开窗都要重输，所以给个「记住」；它不在配置文件里，
		// 只把开关记在配置里，口令交给系统钥匙串（secret）。
		if u.secrets != nil {
			vui.Checkbox(&u.remember, "记住口令（存进系统钥匙串；勾了才存）").Disabled(disabled)
		}
		vui.Checkbox(&u.readOnly, "只读共享（客户端不能写/删/改名；PXE 场景建议勾上）").Disabled(disabled)
	})
	section("客户端挂载", func() {
		muted(u.hintText())
	})
}

// hintText 是给 WinPE 的挂载命令示例：这台机器的地址由用户自己换。
func (u *UI) hintText() string {
	user := u.user
	if user == "" {
		user = "guest"
	}
	name := u.name
	if name == "" {
		name = "pxe"
	}
	return "WinPE 侧：net use Z: \\\\<本机IP>\\" + name + " /user:" + user + " <口令>"
}

// addrHint 提醒填了「PE 连不到」的监听地址，只提示不改值。
//
// 回环地址只有本机能连；Windows 的 net use 也无法在 UNC 里写端口，所以只能是 445。
// 这两种情况下客户端只会「正在尝试连接」到超时，报不出跟地址有关的话。
func addrHint(addr string) string {
	host, port, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return "" // 格式不对由 share 的校验报错，这里不抢
	}
	if host == "localhost" {
		return "这个地址只有本机能连；PE 那边要用 0.0.0.0:445（或留空表示全部网卡）"
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return "这个地址只有本机能连；PE 那边要用 0.0.0.0:445（或留空表示全部网卡）"
	}
	if port != "445" {
		return "Windows 的 net use 不能在 UNC 里写端口，PE 只能连 445；自测可以用 ./smbclient -p " + port
	}
	return ""
}

// pickDir 用系统对话框挑目录。
//
// 平时交给 viva 的选择器（XDG 门户优先，门户不在就退 zenity/kdialog）；但带文件能力
// （setcap）运行时进程是 non-dumpable，门户会拒绝它，这时先用桌面的外部选择器
// （picker_linux.go），避开 portal 路径。用户取消时保持原值。
func (u *UI) pickDir() {
	const title = "选择要共享的目录"
	if nonDumpable() {
		if p, handled := pickDirExternal(title, u.dir); handled {
			if p != "" {
				u.dir = p
			}
			return
		}
	}
	path, err := app.OpenDirectory(app.OpenDirectoryOptions{Title: title, InitialDirectory: u.dir})
	if err != nil || path == "" {
		return
	}
	u.dir = path
}
