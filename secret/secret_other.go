//go:build !linux

package secret

// 非 Linux 平台：还没有实现，Open 返回一个 Available() == false 的空壳，
// 界面据此不画「记住口令」——不假装支持，也不报错挡住启动。
//
// 两份没做的实现都记在 docs/findings.md：
//   - Windows 走 DPAPI（CryptProtectData），不需要额外进程，但要自己绑 crypt32，
//     还要决定密文放哪；
//   - macOS 只能调 security，而 security add-generic-password 的口令必须写在
//     argv 里（`-w`），与本仓「口令不进 argv」的约定直接冲突，要用就别无选择。
func Open(string) Store { return unsupportedStore{} }

type unsupportedStore struct{}

func (unsupportedStore) Available() bool             { return false }
func (unsupportedStore) Load(string) (string, error) { return "", ErrUnavailable }
func (unsupportedStore) Save(string, string) error   { return ErrUnavailable }
func (unsupportedStore) Remove(string) error         { return ErrUnavailable }
