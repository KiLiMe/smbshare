package ui

import (
	"testing"

	"github.com/KiLiMe/smbshare-api/share"
	"github.com/KiLiMe/smbshare-ui/secret"
)

// fakeStore 是钥匙串的替身：Load 返回预设值，记下被存/删过的账户。
type fakeStore struct {
	pass      string
	loadErr   error
	available bool
	saved     []string
	removed   []string
}

func (f *fakeStore) Available() bool { return f.available }
func (f *fakeStore) Load(string) (string, error) {
	if f.loadErr != nil {
		return "", f.loadErr
	}
	if f.pass == "" {
		return "", secret.ErrNotFound
	}
	return f.pass, nil
}
func (f *fakeStore) Save(account, pass string) error {
	f.saved = append(f.saved, account+"="+pass)
	return nil
}
func (f *fakeStore) Remove(account string) error {
	f.removed = append(f.removed, account)
	return nil
}

// 钥匙串不可用时装配进来的 store 要被丢掉：否则界面会画一个点了没反应的开关。
func TestUnavailableStoreIsDropped(t *testing.T) {
	u := New(share.New(), Defaults{Secrets: &fakeStore{available: false}, Remember: true})
	if u.secrets != nil {
		t.Error("不可用的钥匙串不该保留")
	}
	if u.Remember() {
		t.Error("没有钥匙串时「记住口令」必须为 false，否则配置里会记下一个做不到的承诺")
	}
}

// 没有装配钥匙串时同样不该报「记住」。
func TestRememberWithoutStore(t *testing.T) {
	if New(share.New(), Defaults{Remember: true}).Remember() {
		t.Error("没有钥匙串却在配置里说记住了")
	}
}

// 可用且勾着，才轮到配置文件记这个开关。
func TestRememberWithStore(t *testing.T) {
	u := New(share.New(), Defaults{Secrets: &fakeStore{available: true}, Remember: true})
	if !u.Remember() {
		t.Fatal("钥匙串可用且勾着，Remember() 应当为 true")
	}
	u.remember = false
	if u.Remember() {
		t.Fatal("取消勾选后不该再记")
	}
}

// 环境变量给的口令优先：这时候不该去读钥匙串。
func TestRestoreSkippedWhenPassFromEnv(t *testing.T) {
	store := &fakeStore{available: true, pass: "from-keyring"}
	u := New(share.New(), Defaults{Secrets: store, Remember: true, Pass: "from-env"})
	u.RestoreSavedPass() // u.Win 为 nil，post 会就地执行；口令来自环境变量时压根不该调 Load
	if u.pass != "from-env" {
		t.Errorf("pass = %q，想要 from-env", u.pass)
	}
}

// 取不到就当没存过，口令框留默认值——不报错、不阻启动。
func TestRestoreIgnoresMissing(t *testing.T) {
	store := &fakeStore{available: true, loadErr: secret.ErrNotFound}
	u := New(share.New(), Defaults{Secrets: store, Remember: true})
	u.RestoreSavedPass() // Load 报 ErrNotFound，口令框应保持默认值
	if u.pass != "pxe" {
		t.Errorf("pass = %q，想要默认的 pxe", u.pass)
	}
}

// 人在读取返回前已经改过输入框了：以人的为准。
func TestRestoreDoesNotClobberTyping(t *testing.T) {
	if got, ok := restorePass("typed", "pxe", "from-keyring"); ok || got != "typed" {
		t.Errorf("got %q %v，想要原样保留 typed", got, ok)
	}
	if got, ok := restorePass("pxe", "pxe", "from-keyring"); !ok || got != "from-keyring" {
		t.Errorf("got %q %v，想要填 from-keyring", got, ok)
	}
}
