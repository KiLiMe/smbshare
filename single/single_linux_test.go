//go:build linux

package single

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAcquireTwice(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)

	first, err := Acquire("smbshare-test")
	if err != nil {
		t.Fatalf("第一次拿锁失败：%v", err)
	}
	defer first.Release()

	// 锁文件里得记着自己的 PID，否则「端口被谁占着」还是查不出来。
	body, err := os.ReadFile(filepath.Join(dir, "smbshare-test.lock"))
	if err != nil {
		t.Fatalf("读锁文件失败：%v", err)
	}
	if pid := strings.TrimSpace(string(body)); pid == "" {
		t.Fatal("锁文件里没有 PID")
	}

	second, err := Acquire("smbshare-test")
	if err == nil {
		second.Release()
		t.Fatal("第二次拿锁居然成功了：锁没起作用")
	}
	if !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("第二次拿锁的错误是 %v，期望 ErrAlreadyRunning", err)
	}
	if !strings.Contains(err.Error(), "smbshare-test.lock") {
		t.Errorf("错误信息里没带锁文件路径：%v", err)
	}
}

func TestReleaseAllowsReacquire(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)

	first, err := Acquire("smbshare-test")
	if err != nil {
		t.Fatalf("第一次拿锁失败：%v", err)
	}
	if err := first.Release(); err != nil {
		t.Fatalf("放锁失败：%v", err)
	}
	second, err := Acquire("smbshare-test")
	if err != nil {
		t.Fatalf("放锁之后应该能重新拿到：%v", err)
	}
	second.Release()

	// 重复放锁不该炸：defer 和手动调用撞上很常见。
	if err := second.Release(); err != nil {
		t.Errorf("重复放锁报错：%v", err)
	}
}
