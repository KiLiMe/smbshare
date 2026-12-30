// 拆分点：参数页（共享目录、共享名、监听地址、账号、只读）与给 PE 的挂载示例。
// 引用方向：本文件 → widget.go（卡片与表单行）、privilege.go（授权提示条）。

package ui

import (
	"net"
	"strings"

	"github.com/egoist/mygo"
	uilite "github.com/egoist/mygo/ui"
)

// home 是「主页」：日常要改的都在这一页，起停与状态留在顶栏。
func (u *UI) home(c *uilite.Context) {
	if u.showElevate() {
		u.elevateBanner(c)
	}
	// 没权限监听时整块表单变灰（Disabled 会连子元素一起降到半透明），
	// 让人一眼看出「不是这里能解决的」，视线自然落到上面的提示条。
	uilite.Column(c).Gap(12).Disabled(u.needElevate).Children(func() {
		section(c, "共享", func() {
			// 目录这一栏带按钮，比别的栏宽：单独排，不塞进 row。
			uilite.Column(c).Gap(4).Children(func() {
				uilite.Text(c, "共享目录").FontSize(12).TextColor(uilite.Hex("#6b7280"))
				uilite.Row(c).Gap(8).Children(func() {
					uilite.TextInput(c, &u.dir).Height(32).Grow(1)
					uilite.Button(c, "选择…").OnClick(u.pickDir)
				})
			})
			row(c, sf(c, "共享名", &u.name), sf(c, "监听地址", &u.addr))
			// 回环地址和其它端口 PE 都连不上，而客户端那边只会「正在尝试连接」到超时，
			// 不报任何跟地址有关的话（现场踩过一次：照抄了本机自测的 127.0.0.1:4455）。
			if hint := addrHint(u.addr); hint != "" {
				warnText(c, hint)
			}
			row(c, sf(c, "用户名", &u.user), passFieldFn(c, "口令", &u.pass))
			// 口令每次开窗都要重输，所以给个「记住」；它不在配置文件里，
			// 只把开关记在配置里，口令交给系统钥匙串（secret）。
			if u.secrets != nil {
				uilite.Checkbox(c, &u.remember, "记住口令（存进系统钥匙串；勾了才存）")
			}
			uilite.Checkbox(c, &u.readOnly, "只读共享（客户端不能写/删/改名；PXE 场景建议勾上）")
		})
		section(c, "客户端挂载", func() {
			muted(c, u.hintText())
		})
	})
}

// passFieldFn 是 row 里的一栏口令输入。
func passFieldFn(c *uilite.Context, label string, v *string) func() {
	return func() { passField(c, label, v) }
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

// pickDir 用系统对话框挑目录：先试桌面自带的命令行选择器（见 picker_linux.go），
// 没有就回落到 mygo 的 GTK 对话框。用户取消时保持原值。
func (u *UI) pickDir() {
	if p, handled := pickDirExternal("选择要共享的目录", u.dir); handled {
		if p != "" {
			u.dir = p
		}
		return
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title: "选择要共享的目录", DefaultPath: u.dir, Directory: true,
	})
	if err != nil || len(paths) == 0 {
		return
	}
	u.dir = paths[0]
}
