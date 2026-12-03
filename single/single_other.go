//go:build !linux

package single

import "errors"

// ErrAlreadyRunning 表示已经有实例拿着锁；用 errors.Is 判断，别比字符串。
var ErrAlreadyRunning = errors.New("已经有一个实例在运行")

// Lock 是非 Linux 上的空实现。
type Lock struct{}

// Acquire 在非 Linux 上不拦：Windows 的等价物是命名互斥量（CreateMutexW），
// Windows 上的单实例锁还没做——那边的端口不吃 445 权限，重复启动的代价小得多。
func Acquire(string) (*Lock, error) { return &Lock{}, nil }

// Release 什么也不做。
func (l *Lock) Release() error { return nil }
