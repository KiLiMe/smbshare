// 拆分点：「这个端口现在绑不了」那条路——提示条、pkexec 授权、授权后重启自己。
// 引用方向：本文件 → priv（判断与授权）、ui.go（post / handOver）。
//
// 绑定失败的分类在 share（listenErr 把 EACCES 包成 ErrPrivilegedPort）；这里只管
// 界面上怎么说、怎么补。

package ui

import (
	"os"

	uilite "github.com/egoist/mygo/ui"

	"github.com/KiLiMe/smbshare-api/priv"
)

// showElevate 决定画不画那条提示：需要授权、且人没把它收起来的时候画。
func (u *UI) showElevate() bool {
	return (u.needElevate || u.needCap) && !u.elevateOff
}

// elevateBanner 是「这个端口现在绑不了」时的提示条：先说清原因，再给一条一下能解决的路。
//
// 它不只出现在启动失败之后：端口是特权的、进程又没有能力，开局就看得出来，
// 先提醒比等人点一次「启动」、看一次报错更省事。
func (u *UI) elevateBanner(c *uilite.Context) {
	why := "端口 <1024 需要 CAP_NET_BIND_SERVICE，当前进程没有这个能力。"
	if u.needElevate {
		why = "端口 " + priv.PortText(u.addr) + " 是特权端口（<1024 需要 CAP_NET_BIND_SERVICE），当前用户没有监听权限。"
	}
	bg, border, fg := hintColors(hintWarn)
	uilite.Column(c).FillWidth().Padding(12).Gap(8).Radius(8).
		Background(bg).Border(1, border).Children(func() {
		uilite.Text(c, "需要授权才能监听 "+u.addr).
			FontSize(13).Bold().TextColor(fg)
		uilite.Text(c, why+"授权只做一次，程序会自己重启；重新构建之前不用再来一次。").
			FontSize(12).TextColor(fg).Wrap()
		uilite.Row(c).Gap(8).Children(func() {
			uilite.Button(c, "使用 pkexec 授权并重启").Disabled(u.busy).OnClick(u.elevate)
			uilite.Button(c, "先不授权").Disabled(u.busy).OnClick(u.dismissElevate)
		})
		if u.elevateErr != "" {
			warnText(c, u.elevateErr)
		}
	})
}

// elevate 走 pkexec（polkit）给可执行文件加能力，成功就重启自己：能力只在 exec 时生效，
// 当前进程无论如何都拿不到，重启是唯一出路。
func (u *UI) elevate() {
	u.busy, u.elevateErr = true, ""
	args := u.formArgs() // 在 UI 线程取快照，别在后台协程里读表单
	pass := u.pass       // 口令同样在这里取：新进程靠环境变量接住它
	go func() {
		exe := priv.Executable()
		if err := priv.Grant(exe); err != nil {
			u.post(func() {
				u.busy = false
				u.elevateErr = "授权失败：" + err.Error()
			})
			return
		}
		u.post(func() { u.notice = "已授权，正在重启…" })
		if err := handOver(u.srv.Stop, u.BeforeRelaunch, relaunchArgs(args, pass)); err != nil {
			u.post(func() {
				u.notice = ""
				u.busy = false
				u.elevateErr = "授权已生效，但重启没成功：" + err.Error() +
					"\n手动重开一次即可（能力已经在文件上了）：" + exe
			})
			return
		}
		os.Exit(0) // 新进程接住了，这里交棒
	}()
}

// retarget 记下新的监听地址，并按它重算「还要不要授权」、抹掉「先不授权」。
func (u *UI) retarget(addr string) {
	u.addr, u.elevateOff = addr, false
	u.needCap = priv.NeedsCapability(addr)
}

// dismissElevate 收起提示条，让表单重新可编辑（用户可能只想换个地址再试）。
func (u *UI) dismissElevate() {
	u.needElevate = false
	// 预检出来的提示条不看这个标志就会立刻回来，所以收起要留下痕迹；
	// 改地址或重新点启动都会把它清掉。
	u.elevateOff = true
	u.elevateErr = ""
	u.notice = ""
}
