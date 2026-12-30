package ui_test

import (
	"strings"
	"testing"

	vapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	vui "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"github.com/KiLiMe/smbshare/share"
	"github.com/KiLiMe/smbshare/ui"
)

// openSession 在无头驱动里声明同一份页面，不开真窗口。
func openSession(t *testing.T, u *ui.UI) *headless.Session {
	t.Helper()
	theme := ui.AppTheme()
	page := vui.NewPage(vui.PageConfig{View: u.View, Theme: &theme})
	session, err := headless.Open(desktop.Configure(page, vapp.Config{
		Title: "SMB 共享", Width: 800, Height: 760, MinWidth: 640, MinHeight: 700,
	}), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatalf("无头会话：%v", err)
	}
	t.Cleanup(session.Close)
	if err := session.Frame(); err != nil {
		t.Fatalf("首帧：%v", err)
	}
	return session
}

func textsContain(texts []string, want string) bool {
	for _, got := range texts {
		if strings.Contains(got, want) {
			return true
		}
	}
	return false
}

// 参数页与日志页都能声明出来、切得过去；正文是界面自己画的，不是空壳。
func TestViewRendersAndSwitchesTabs(t *testing.T) {
	u := ui.New(share.New(), ui.Defaults{Dir: t.TempDir(), Name: "pxe", Addr: "0.0.0.0:4450", User: "pxe", Pass: "pxe"})
	session := openSession(t, u)

	if texts := session.Texts(); !textsContain(texts, "共享目录") || !textsContain(texts, "客户端挂载") {
		t.Fatalf("参数页缺内容：%v", texts)
	}
	if !textsContain(session.Texts(), "客户端不能写/删/改名") {
		t.Fatalf("只读说明没画出来：%v", session.Texts())
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
		t.Fatalf("参数页版式有问题：%v", problems)
	}

	if err := session.ClickLabel("日志"); err != nil {
		t.Fatalf("切到日志页：%v", err)
	}
	if err := session.Frame(); err != nil {
		t.Fatalf("切页后重画：%v", err)
	}
	if texts := session.Texts(); !textsContain(texts, "还没有日志") || !textsContain(texts, "导出…") {
		t.Fatalf("日志页缺内容：%v", texts)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
		t.Fatalf("日志页版式有问题：%v", problems)
	}
}
