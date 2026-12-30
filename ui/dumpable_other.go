//go:build !linux

package ui

// nonDumpable 只在 Linux 上成立：Windows/macOS 的文件对话框是系统原生控件，
// 不存在 XDG 门户与 setcap 互斥这回事。
func nonDumpable() bool { return false }
