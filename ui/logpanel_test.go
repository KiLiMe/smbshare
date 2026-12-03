package ui

import (
	"testing"

	"github.com/KiLiMe/smbshare-api/logbook"
	"github.com/KiLiMe/smbshare-api/priv"
	"github.com/KiLiMe/smbshare-api/share"
)

// 授权提示条在启动之前就该出现：端口是特权的、进程又没有能力，开局就看得出，
// 没必要等人点一次「启动」、看一次报错。
func TestShowElevateFollowsAddr(t *testing.T) {
	if priv.CanBindPrivilegedPorts() {
		t.Skip("这个进程本来就能绑特权端口，三个分支都不成立")
	}
	u := New(share.New(), Defaults{Dir: t.TempDir(), Addr: ":445"})
	if !u.needCap || !u.showElevate() {
		t.Fatal("445 在这个进程里绑不了，应当提示授权")
	}

	// 换成不需要授权的端口，提示条该自己消失。
	u.retarget(":4450")
	if u.needCap || u.showElevate() {
		t.Fatal("4450 不需要能力，不该再提示")
	}

	// 手改输入框回到 445：Refresh 会重算，提示条该回来。
	u.addr = ":445"
	u.Refresh()
	if !u.showElevate() {
		t.Fatal("改回 445 之后应当重新提示")
	}
}

// 「先不授权」要真的收得起来：预检每帧都成立，不留痕迹就关不掉。
func TestDismissElevateSticks(t *testing.T) {
	if !priv.NeedsCapability(":445") {
		t.Skip("这个进程本来就能绑特权端口，无从收起")
	}
	u := New(share.New(), Defaults{Dir: t.TempDir(), Addr: ":445"})
	u.dismissElevate()
	if u.showElevate() {
		t.Fatal("点了「先不授权」提示条还在")
	}

	// 改地址等于重新考虑：收起状态要抹掉，提示条该回来。
	u.addr = ":444"
	u.Refresh()
	if u.elevateOff || !u.showElevate() {
		t.Fatal("地址变了还留着收起状态")
	}
}

// 启动失败那条路仍然要能点亮提示条：能力可能是在别的进程里加上的，
// 也可能被 nosuid 吃掉，预检说「有」而 bind 照样失败。
func TestShowElevateAfterBindFailure(t *testing.T) {
	u := &UI{}
	u.needElevate = true
	if !u.showElevate() {
		t.Fatal("启动时撞上特权端口失败，提示条要出来")
	}
}

// 筛选：警告以上只留 Warn 与 Error，两个标签上的条数各算各的。
func TestLogViewFilter(t *testing.T) {
	u := &UI{status: share.Status{
		Lines: []share.Line{
			{Seq: 1, Level: logbook.Debug, Text: "1 DEBUG 报文"},
			{Seq: 2, Level: logbook.Info, Text: "2 INFO 登录"},
			{Seq: 3, Level: logbook.Warn, Text: "3 WARN 认证失败"},
			{Seq: 4, Level: logbook.Error, Text: "4 ERROR 退出"},
		},
		LastSeq: 4,
	}}

	all, count, warn := u.logView()
	if len(all) != 4 || count != 4 || warn != 2 {
		t.Fatalf("全部 %d 条（计数 %d）、警告以上 %d 条，要的是 4、4 与 2", len(all), count, warn)
	}

	u.logFilter = 1
	warns, count, _ := u.logView()
	if count != 4 {
		t.Fatalf("筛选后「全部」计数不该变，got %d", count)
	}
	if len(warns) != 2 {
		t.Fatalf("警告以上应当剩 2 条，got %d：%v", len(warns), warns)
	}
	for _, l := range warns {
		if l.Level < logbook.Warn {
			t.Errorf("筛选漏过一条 %v：%q", l.Level, l.Text)
		}
	}

	// 空日志不该算出「有一行提示」：否则面板里会多出一行凭空的字。
	u = &UI{}
	if lines, all, warn := u.logView(); lines != nil || all != 0 || warn != 0 {
		t.Fatalf("空日志算出了 %v / %d / %d", lines, all, warn)
	}
}

// 复制与导出读的是同一份正文：两条路的内容不一致的话，人就不知道该信哪个。
func TestLogText(t *testing.T) {
	lines := []share.Line{
		{Seq: 1, Level: logbook.Info, Text: "1 INFO 甲"},
		{Seq: 2, Level: logbook.Warn, Text: "2 WARN 乙"},
	}
	if got := logText(lines); got != "1 INFO 甲\n2 WARN 乙" {
		t.Fatalf("logText = %q", got)
	}
	if got := logText(nil); got != "" {
		t.Fatalf("空日志的正文该是空串，got %q", got)
	}
}
