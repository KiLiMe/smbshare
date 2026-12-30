//go:build !linux

package ui

// pickDirExternal 在非 Linux 上不用外部选择器：Windows/macOS 的 mygo 对话框
// 本来就是系统原生控件，再套一层命令行程序只会更难看。
func pickDirExternal(string, string) (string, bool) { return "", false }
