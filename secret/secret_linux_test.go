package secret

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeTool 在临时目录里放一个假 secret-tool，并把它放到 PATH 最前面。
//
// 状态落在 $FAKE_STATE 里：store 把 stdin 写进 secret，lookup 吐出来，
// clear 删掉；每次调用的 argv 记进 argv.log（用来断言口令没上命令行）。
func fakeTool(t *testing.T) (state string) {
	t.Helper()
	dir := t.TempDir()
	state = filepath.Join(dir, "state")
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
state="${FAKE_STATE:?}"
printf '%s\n' "$*" >> "$state/argv.log"
case "$1" in
store)
  cat > "$state/secret"
  exit 0
  ;;
lookup)
  if [ -f "$state/secret" ]; then
    cat "$state/secret"
    printf '\n'
    exit 0
  fi
  exit 1
  ;;
clear)
  rm -f "$state/secret"
  exit 0
  ;;
*)
  exit 2
  ;;
esac
`
	bin := filepath.Join(dir, "secret-tool")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_STATE", state)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/dev/null")
	return state
}

// 存进去能取回来，而且口令只走 stdin：argv 里出现一次就等于交给了 ps 和 shell 历史。
func TestSaveAndLoadKeepsPassOffArgv(t *testing.T) {
	state := fakeTool(t)
	s := Open("smbshare")
	if !s.Available() {
		t.Fatal("PATH 里有 secret-tool、有会话总线，应当可用")
	}
	if err := s.Save("mk", "s3cret-口令"); err != nil {
		t.Fatalf("存失败：%v", err)
	}
	got, err := s.Load("mk")
	if err != nil {
		t.Fatalf("取失败：%v", err)
	}
	if got != "s3cret-口令" {
		t.Errorf("got %q，want %q", got, "s3cret-口令")
	}
	argv, err := os.ReadFile(filepath.Join(state, "argv.log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(argv), "s3cret-口令") {
		t.Errorf("口令出现在了命令行参数里：\n%s", argv)
	}
	if !strings.Contains(string(argv), "service smbshare account mk") {
		t.Errorf("检索属性没带上，别的程序会跟本程序串：\n%s", argv)
	}
}

// 钥匙串里没有这条记录时返回 ErrNotFound，界面据此照旧让人手输，不该弹错。
func TestLoadMissingIsNotFound(t *testing.T) {
	fakeTool(t)
	if _, err := Open("smbshare").Load("mk"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v，want ErrNotFound", err)
	}
}

// 删掉之后取不到；删一个本来就没有的也不算错。
func TestRemoveDeletesAndToleratesMissing(t *testing.T) {
	fakeTool(t)
	s := Open("smbshare")
	if err := s.Save("mk", "x"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("mk"); err != nil {
		t.Fatalf("删失败：%v", err)
	}
	if _, err := s.Load("mk"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("删掉之后还取得回来：%v", err)
	}
	if err := s.Remove("mk"); err != nil {
		t.Fatalf("删不存在的记录报错了：%v", err)
	}
}

// 空口令等于「没存」：把空串写进钥匙串，下次开窗会以为已经记住了。
func TestSaveEmptyRemoves(t *testing.T) {
	state := fakeTool(t)
	s := Open("smbshare")
	if err := s.Save("mk", "x"); err != nil {
		t.Fatal(err)
	}
	if err := s.Save("mk", ""); err != nil {
		t.Fatalf("存空口令不该报错：%v", err)
	}
	if _, err := os.Stat(filepath.Join(state, "secret")); !os.IsNotExist(err) {
		t.Fatalf("空口令应当把条目删掉，got %v", err)
	}
}

// 没装 libsecret-tools 的机器上要说「不可用」，而不是每次启动弹一堆错。
func TestUnavailableWithoutTool(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // 空目录：找不到 secret-tool
	s := Open("smbshare")
	if s.Available() {
		t.Fatal("PATH 里没有 secret-tool，不该报可用")
	}
	if _, err := s.Load("mk"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("got %v，want ErrUnavailable", err)
	}
	if err := s.Save("mk", "x"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("got %v，want ErrUnavailable", err)
	}
}

// 没有会话总线时也不能算可用：secret-tool 装了但没人应答，存了也是白存。
func TestUnavailableWithoutSessionBus(t *testing.T) {
	fakeTool(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir()) // 里面没有 bus 这个 socket
	if Open("smbshare").Available() {
		t.Fatal("没有会话总线，不该报可用")
	}
}
