//go:build linux

// Package single 保证同一个用户下只跑一个实例。
//
// 为什么需要：残留的进程占着 445，新窗口点启动只会看到 EADDRINUSE，报错说不到
// 点子上（端口被谁占着？）。
// 锁文件里写着占用者的 PID，普通用户用同目录的锁文件就能确认是谁。
package single

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// ErrAlreadyRunning 表示已经有实例拿着锁；用 errors.Is 判断，别比字符串。
var ErrAlreadyRunning = errors.New("已经有一个实例在运行")

// Lock 是拿到手的锁；进程退出时内核会自己释放，显式 Release 只是让文件干净。
type Lock struct {
	path string
	f    *os.File
}

// Acquire 拿一把以 name 命名的进程锁。锁放在 $XDG_RUNTIME_DIR（每个用户私有、
// 权限 0700、重启即清），拿不到就退到临时目录。
func Acquire(name string) (*Lock, error) {
	if name == "" {
		return nil, errors.New("锁需要一个名字")
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	path := filepath.Join(dir, name+".lock")

	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("打开锁文件 %s：%w", path, err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		defer f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%w（PID %s，锁文件 %s）", ErrAlreadyRunning, readPID(f), path)
		}
		return nil, fmt.Errorf("锁 %s：%w", path, err)
	}

	// 拿了锁再写 PID：先写后锁的话，两个进程会同时写进去。
	if err := f.Truncate(0); err != nil {
		f.Close()
		return nil, fmt.Errorf("写锁文件 %s：%w", path, err)
	}
	if _, err := f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0); err != nil {
		f.Close()
		return nil, fmt.Errorf("写锁文件 %s：%w", path, err)
	}
	return &Lock{path: path, f: f}, nil
}

// Release 放锁并删掉锁文件；重复调用无副作用。
func (l *Lock) Release() error {
	if l == nil || l.f == nil {
		return nil
	}
	f := l.f
	l.f = nil
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	// 删不掉不算错：锁已经放了，留个文件下次还会被复用。
	_ = os.Remove(l.path)
	return err
}

// readPID 读锁文件里记的 PID，读不出来就说明是别的程序写坏的。
func readPID(f *os.File) string {
	buf := make([]byte, 32)
	n, _ := f.ReadAt(buf, 0)
	if pid := strings.TrimSpace(string(buf[:n])); pid != "" {
		return pid
	}
	return "未知"
}
