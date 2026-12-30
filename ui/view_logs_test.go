package ui

import (
	"strings"
	"testing"

	vapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	vui "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"github.com/KiLiMe/smbshare/logbook"
	"github.com/KiLiMe/smbshare/share"
)

// 日志页有内容时也要能声明、能选中（TextSelectionArea）、版式不越界。
func TestLogPageRendersLines(t *testing.T) {
	u := &UI{
		tab: tabLogs,
		status: share.Status{
			Lines: []share.Line{
				{Seq: 1, Level: logbook.Info, Text: "12:00:00 INFO 监听 0.0.0.0:4450"},
				{Seq: 2, Level: logbook.Warn, Text: "12:00:01 WARN 认证失败"},
			},
			LastSeq: 2,
		},
	}
	theme := AppTheme()
	page := vui.NewPage(vui.PageConfig{View: u.View, Theme: &theme})
	session, err := headless.Open(desktop.Configure(page, vapp.Config{
		Title: "SMB 共享", Width: 800, Height: 760, MinWidth: 640, MinHeight: 700,
	}), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatalf("无头会话：%v", err)
	}
	defer session.Close()
	if err := session.Frame(); err != nil {
		t.Fatalf("首帧：%v", err)
	}
	joined := strings.Join(session.Texts(), "\n")
	if !strings.Contains(joined, "WARN 认证失败") || !strings.Contains(joined, "全部 2") {
		t.Fatalf("日志页没画出日志或计数：%s", joined)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
		t.Fatalf("日志页版式有问题：%v", problems)
	}
}
