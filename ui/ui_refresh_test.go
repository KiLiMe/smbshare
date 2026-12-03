package ui_test

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/KiLiMe/smbshare-api/share"
	"github.com/KiLiMe/smbshare-ui/ui"
)

// Refresh 的返回值决定要不要重画：报错了要么面板永不更新，要么每半秒整页重建。
func TestRefreshOnlyReportsChanges(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("取空闲端口：%v", err)
	}
	addr := l.Addr().String()
	_ = l.Close()

	srv := share.New()
	u := ui.New(srv, ui.Defaults{Dir: dir, Name: "pxe", Addr: addr, User: "pxe", Pass: "pxe"})
	if err := srv.Start(share.Options{
		Dir: dir, Share: "pxe", Addr: addr, User: "pxe", Pass: "pxe", ReadOnly: true,
	}); err != nil {
		t.Fatalf("启动失败：%v", err)
	}
	t.Cleanup(srv.Stop)

	if !u.Refresh() {
		t.Fatal("服务刚起来，界面应当报告有变化")
	}
	if u.Refresh() {
		t.Fatal("什么都没变却报了变化：这样每半秒都要整页重画")
	}

	// 连上就断开：服务端要记「接入」和「没发数据」，界面得跟着报变化。
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("连一下：%v", err)
	}
	_ = conn.Close()

	deadline := time.Now().Add(3 * time.Second)
	for {
		if u.Refresh() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("客户端连过之后界面仍没报告变化：日志面板不会刷新")
		}
		time.Sleep(50 * time.Millisecond)
	}
}
