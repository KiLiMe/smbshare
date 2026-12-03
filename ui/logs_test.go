package ui

import (
	"strings"
	"testing"

	"github.com/KiLiMe/smbshare-api/share"
)

// 缓冲滚出旧行时，顶部那行提示要说清「只显示最近多少行」。
// 旧文案是「省略 N 行」，N 是开机以来滚出去的总条数（PE 侧一次复制就能到 100 万），
// 读起来像丢了数据，实际缓冲本来就是定长的。
func TestRenderLogsHeaderSaysRecentOnly(t *testing.T) {
	st := share.Status{
		Lines: []share.Line{
			{Seq: 1001, Text: "13:13:54 DEBUG 收到 请求 READ mid=1"},
			{Seq: 1002, Text: "13:13:54 DEBUG 发出 应答 READ mid=1 STATUS_SUCCESS"},
		},
		LastSeq: 1002,
	}
	u := &UI{status: st}
	got, _, _ := u.logView()
	if len(got) != 3 {
		t.Fatalf("应当是一行提示加两行日志，got %v", got)
	}
	if !strings.Contains(got[0].Text, "只显示最近 2 行") {
		t.Errorf("提示要说明只显示最近多少行，got %q", got[0].Text)
	}
	if strings.Contains(got[0].Text, "省略") {
		t.Errorf("别再写「省略」，那个数不是本次丢的，got %q", got[0].Text)
	}
}

// 一行都没被裁掉时不该多出那行提示。
func TestRenderLogsWithoutDroppedLines(t *testing.T) {
	st := share.Status{Lines: []share.Line{{Seq: 1, Text: "12:00:00 INFO 监听"}}, LastSeq: 1}
	u := &UI{status: st}
	got, _, _ := u.logView()
	if len(got) != 1 || got[0].Text != "12:00:00 INFO 监听" {
		t.Fatalf("got %v", got)
	}
}
