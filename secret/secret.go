// Package secret 把口令托给系统钥匙串，省掉每次开窗口重输一遍。
//
// 为什么不是写进配置文件：那份 JSON 是给人看、给人改的（见 settings），
// 任何能读它的进程都能拿到口令；钥匙串至少有「按会话解锁」这一层。
// 口令只经 stdin/stdout 过手，绝不出现在 argv 里（AGENTS.md 约定 5）。
//
// 平台差异走 build tag（约定 7）：Linux 有实现，其余平台 Open 返回一个
// Available() == false 的空壳，界面据此不画「记住口令」这个开关。
package secret

import "errors"

// ErrUnavailable 表示这台机器上没有可用的钥匙串（没装 libsecret、
// 没有会话总线、或本平台还没实现）。界面见到它就不提供「记住口令」。
var ErrUnavailable = errors.New("这台机器上没有可用的系统钥匙串")

// ErrNotFound 表示钥匙串里没有这条记录。第一次运行就是这种情形。
var ErrNotFound = errors.New("钥匙串里没有这条记录")

// Store 是钥匙串的最小接口：按账户存取一条口令。
//
// account 是钥匙串里的条目名，本仓用 NTLM 用户名（同一个用户换个共享名
// 不必重存）。service 在 Open 时定死，用来把本程序与别的程序隔开。
type Store interface {
	// Available 说这台机器现在能不能存。界面只在 true 时才画开关。
	Available() bool
	// Load 取口令；没有这条记录时返回 ErrNotFound。
	Load(account string) (string, error)
	// Save 写入或覆盖口令。
	Save(account, pass string) error
	// Remove 删掉口令；本来就没有不算错。
	Remove(account string) error
}
