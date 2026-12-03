//go:build linux

package secret

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Open 返回 Linux 上的实现：Secret Service（GNOME Keyring、KWallet 都提供它），
// 通过 libsecret 的命令行前端 secret-tool 访问。
//
// 为什么走命令行而不是直接说 D-Bus：Secret Service 的报文一层套一层，
// 接上 D-Bus 得引一个依赖，而 libsecret 的 CLI 早就把这些处理完了；
// 本仓的 picker（kdialog/zenity）、提权（sudo/pkexec）也是这么办事的。
// 代价是要装 libsecret-tools：没装就 Available() == false，界面不画开关。
const (
	toolPath  = "secret-tool"
	toolLabel = "smbshare 的口令"
	// callTimeout 是单次调用的上限：钥匙串锁着的时候，命令行那边会一直等人
	// 去解锁，不设上限界面就一直转。
	callTimeout = 30 * time.Second
	// attrService/attrAccount 是 Secret Service 的检索属性名。
	attrService = "service"
	attrAccount = "account"
)

type linuxStore struct{ service string }

// Open 见 secret_other.go 的同名说明：两个平台各自返回各自能用的实现。
func Open(service string) Store { return &linuxStore{service: service} }

func (s *linuxStore) Available() bool {
	if _, err := exec.LookPath(toolPath); err != nil {
		return false
	}
	return sessionBus() != ""
}

// sessionBus 说会话总线在不在。secret-tool 自己也认 XDG_RUNTIME_DIR/bus，
// 所以这里只判定「能连上总线」这回事，不改环境变量。
func sessionBus() string {
	if addr := os.Getenv("DBUS_SESSION_BUS_ADDRESS"); addr != "" {
		return addr
	}
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		if _, err := os.Stat(dir + "/bus"); err == nil {
			return "unix:path=" + dir + "/bus"
		}
	}
	return ""
}

func (s *linuxStore) Load(account string) (string, error) {
	out, code, err := s.run(nil, "lookup", attrService, s.service, attrAccount, account)
	if err != nil {
		return "", err
	}
	if code != 0 {
		// secret-tool 找不到时以 1 退出、什么都不输出；这里不区分其它退出码，
		// 一律当作「没有」——口令取不到不是错，界面照旧让人手输。
		return "", ErrNotFound
	}
	// lookup 会补一个换行，口令本身不该带它。
	return strings.TrimRight(out, "\n"), nil
}

func (s *linuxStore) Save(account, pass string) error {
	if pass == "" {
		return s.Remove(account)
	}
	// 口令从 stdin 进去：写在 argv 里就是给 ps 看。
	_, code, err := s.run(strings.NewReader(pass), "store", "--label", toolLabel,
		attrService, s.service, attrAccount, account)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("secret-tool store 退出码 %d", code)
	}
	return nil
}

func (s *linuxStore) Remove(account string) error {
	_, code, err := s.run(nil, "clear", attrService, s.service, attrAccount, account)
	if err != nil {
		return err
	}
	// 本来就没有这条记录时 clear 也返回非零：删不存在的东西不算错。
	if code != 0 && code != 1 {
		return fmt.Errorf("secret-tool clear 退出码 %d", code)
	}
	return nil
}

// run 调一次 secret-tool，返回 stdout 与退出码。
//
// 退出码与错误分开返回：非零里既有「没有这条记录」这种正常情形，也有「命令没了」
// 这种该说出来的情形，混在一个 error 里就没法分辨了。
func (s *linuxStore) run(stdin io.Reader, args ...string) (string, int, error) {
	if _, err := exec.LookPath(toolPath); err != nil {
		return "", 0, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, toolPath, args...)
	cmd.Stdin = stdin
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return out.String(), exitErr.ExitCode(), nil
		}
		if ctx.Err() != nil {
			return "", 0, fmt.Errorf("钥匙串 %s 没有回应（%s）：可能锁着", toolPath, callTimeout)
		}
		return "", 0, fmt.Errorf("调 %s 失败：%w", toolPath, err)
	}
	return out.String(), 0, nil
}
