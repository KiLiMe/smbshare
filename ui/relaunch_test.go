package ui

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// 重启的秩序：放开端口 → 放锁 → 起进程。顺序反了就是「授权成功后两边都没了」。
func TestHandOverOrder(t *testing.T) {
	var calls []string
	stop := func() { calls = append(calls, "stop") }
	release := func() { calls = append(calls, "release") }
	start := func() (*exec.Cmd, error) {
		calls = append(calls, "start")
		return nil, errors.New("到这里就够：后面只是等进程活下来")
	}

	err := handOver(stop, release, start)
	if err == nil {
		t.Fatal("start 报错，handOver 应当把错误带出来")
	}
	want := "stop,release,start"
	if got := strings.Join(calls, ","); got != want {
		t.Errorf("调用顺序 %q，想要 %q", got, want)
	}
}

// 没有钩子也不能崩：界面可以在没有单实例锁的平台上跑（single_other.go）。
func TestHandOverAllowsNilHooks(t *testing.T) {
	start := func() (*exec.Cmd, error) { return nil, errors.New("stop") }
	if err := handOver(nil, nil, start); err == nil {
		t.Error("start 报错时应当返回错误")
	}
}

// 起进程失败时锁已经放掉了：这是失败路径上唯一安全的次序（宁可少一层保护，
// 也不能让用户看到一个「活着但永远重启不了」的窗口）。
func TestHandOverReleasesBeforeStartFails(t *testing.T) {
	released := false
	err := handOver(nil, func() { released = true }, func() (*exec.Cmd, error) {
		return nil, errors.New("exec 失败")
	})
	if err == nil {
		t.Fatal("应当返回错误")
	}
	if !released {
		t.Error("起进程之前就该放锁")
	}
}

// 新进程立刻退出：必须报错，不能让父亲以为交棒成功然后自己也走掉。
func TestSurvivedCatchesEarlyExit(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("没有 sh：", err)
	}
	cmd := exec.Command(sh, "-c", "exit 3")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	err = survived(cmd, time.Second)
	if err == nil {
		t.Fatal("立刻退出的进程应当被抓住")
	}
	if !strings.Contains(err.Error(), "3") {
		t.Errorf("错误里要有退出码：%v", err)
	}
}

// 活过观察窗就算接住了。
func TestSurvivedAcceptsLivingProcess(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("没有 sh：", err)
	}
	cmd := exec.Command(sh, "-c", "sleep 5")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	if err := survived(cmd, 200*time.Millisecond); err != nil {
		t.Errorf("活着的进程不该报错：%v", err)
	}
}
