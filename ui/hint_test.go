package ui

import (
	"strings"
	"testing"
)

// 监听地址的提示只负责两件 PE 侧根本连不上的事：回环地址、非 445 端口。
// 其余情况必须闭嘴，别在正常配置上挂一行红字。
func TestAddrHint(t *testing.T) {
	cases := []struct {
		addr string
		want string
	}{
		{"127.0.0.1:4455", "只有本机"},
		{"127.0.0.1:445", "只有本机"},
		{"localhost:445", "只有本机"},
		{"[::1]:445", "只有本机"},
		{"127.0.0.1:4455 ", "只有本机"}, // 前后空格不算错
		{"0.0.0.0:4455", "端口"},
		{"192.168.5.1:446", "端口"},
		{":446", "端口"},
		{":445", ""},
		{"0.0.0.0:445", ""},
		{"192.168.5.1:445", ""},
		{"", ""},        // 空值交给 share 的校验去报
		{"garbage", ""}, // 同上
	}
	for _, c := range cases {
		got := addrHint(c.addr)
		switch {
		case c.want == "" && got != "":
			t.Errorf("addrHint(%q) = %q，不该提示", c.addr, got)
		case c.want != "" && got == "":
			t.Errorf("addrHint(%q) 没提示，应当含 %q", c.addr, c.want)
		case c.want != "" && !strings.Contains(got, c.want):
			t.Errorf("addrHint(%q) = %q，应当含 %q", c.addr, got, c.want)
		}
	}
}
