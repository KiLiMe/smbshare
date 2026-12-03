package ui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// passEnv 是口令的环境变量名：本仓唯一的「非 argv」通道（AGENTS.md 约定 5）。
const passEnv = "SMBSHARE_PASS"

// relaunchGrace 是「新进程活了这么久就算接住了」的观察窗。短得用户察觉不到，
// 又长到足以让一个注定要死的进程自己退出来。
const relaunchGrace = 1500 * time.Millisecond

// startProcess 起一个新进程，返回它。
type startProcess func() (*exec.Cmd, error)

// relaunchArgs 用同一个可执行文件、带上这份参数重新拉起自己。
//
// 能力是加在「文件」上的，当前进程拿不到，只能重启。只带 extraArgs：原来的
// -capture 之类不该跟到新进程去（否则新进程截一张图就退）。
//
// 口令走环境变量另给：表单里刚敲进去的那一份必须跟着到新进程，否则授权重启
// 之后口令框回到默认值，人以为「授权把口令弄丢了」。写环境变量不进 argv。
func relaunchArgs(extraArgs []string, pass string) startProcess {
	return func() (*exec.Cmd, error) {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		cmd := exec.Command(exe, extraArgs...)
		cmd.Env = envWithPass(os.Environ(), pass)
		if wd, err := os.Getwd(); err == nil {
			cmd.Dir = wd
		}
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		detach(cmd)
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		return cmd, nil
	}
}

// envWithPass 把口令换进环境变量列表：同名条目只留一份，空口令等于不覆盖
// （新进程会自己去看钥匙串）。
func envWithPass(env []string, pass string) []string {
	if pass == "" {
		return env
	}
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if strings.HasPrefix(kv, passEnv+"=") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, passEnv+"="+pass)
}

// handOver 是新进程接手的完整秩序：先放开端口，再放单实例锁，最后起进程并确认
// 它没立刻死。
//
// 两步都不能省，顺序也不能换：
//   - 端口没放，新进程 bind 得到 EADDRINUSE；
//   - 锁没放，新进程启动第一件事就是抢它，只会看到「已有一个实例在跑」然后退出——
//     而我们随后也交棒退出，两边都没了。锁原本只在自己退出时才放，而这条路走的是
//     os.Exit，那条路根本不执行。
func handOver(stopPort, release func(), start startProcess) error {
	if stopPort != nil {
		stopPort()
	}
	if release != nil {
		release()
	}
	cmd, err := start()
	if err != nil {
		return err
	}
	return survived(cmd, relaunchGrace)
}

// survived 等一会儿再看新进程还在不在：提前退出说明它没接住，接住之后父亲就该走了。
func survived(cmd *exec.Cmd, grace time.Duration) error {
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return fmt.Errorf("新进程启动后立刻退出（%v）", err)
	case <-time.After(grace):
		return nil
	}
}
