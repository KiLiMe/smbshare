//go:build !linux

package ui

// EnablePortalFileChooser 只在 Linux 上有意义：Windows/macOS 的文件对话框本来就是
// 系统原生控件，不存在「门户」这一层。
func EnablePortalFileChooser() string { return "" }
