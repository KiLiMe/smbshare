# AGENTS.md

本文件只写**约定**和**路径**。架构、踩坑、待办一律进 `docs/`。

本仓库是**界面层**：窗口、参数页、日志页、提权重启、单实例锁、系统钥匙串。共享本身在
`KiLiMe/smbshare-api`——这里站在它的公开包之上，不许自己起服务、不许碰协议。

## 约定

1. 代码按职责分层，干净、模块化。不因为「提了个需求」就往现有结构里硬塞功能；如果找不到自然的落点、必须重构才能干净实现，先停下来说明，别动手。
2. 根目录 `AGENTS.md` 只放约定和路径；其余文档进 `docs/`。
3. `README.md` 只保留五项：项目名称、一句话简介、快速启动三步命令、依赖环境版本、许可。不写宽泛表述（「强大」「高效」「易于扩展」之类）。
4. 上游库的实测行为、错误信息原文写进服务层仓库的 `docs/findings.md`，不要散在注释和 README 里；界面自己的踩坑进本仓 `docs/`。
5. 口令只从环境变量 `SMBSHARE_PASS`、界面输入或系统钥匙串取，绝不进命令行参数（会留在 `ps` 和 shell 历史里）。过 `secret-tool` 时只走 stdin/stdout。
6. **界面不 import SMB 库**：`github.com/3xport/servesmb`、`github.com/hirochachacha/go-smb2` 一次都不许出现。要用共享的能力，找服务层要——它不够，就去 `smbshare-api` 补一个概念，别在这里绕过去。
7. 界面只用服务层合同里的那几个符号（`deps_test.go` 的 `shareContract`：`New`/`Server`/`Options`/`Status`/`Line`/`ErrPrivilegedPort`）。想加一个，先问「这该由服务层处理完再给我吗」。
8. 提权、文件选择框这类平台差异用 build tag 分文件（`*_linux.go` / `*_other.go`），不写运行期 `runtime.GOOS` 分支。
9. 提交前 `gofmt -l .` 无输出、`go vet ./...` 与 `go test -race ./...` 通过，且 `GOOS=windows`、`GOOS=darwin` 交叉编译通过。界面改动必须用 `-capture` 截图自查版式。
10. 本地构建一律用 `./Scripts/build.sh`，产物是 `build/<os>-<arch>/` 下的便携目录（`smbshare` + 同目录的 `smbd`）。别用 `go build -o build/smbshare`：图标、版本与资源由 mygo 在打包时注入，`go build` 带不上。
11. 跨仓开发时本仓 `go.mod` 用 `replace github.com/KiLiMe/smbshare-api => ../smbshare-api`，require 写真实 tag；CI 会 `go mod edit -dropreplace` 再 `go mod tidy` 走真版本。别在有 replace 的情况下提交 `go.sum` 之外的手工校验和，也别指望目录 replace 的校验和能通过 CI。
12. 服务层有改动时：先改 `smbshare-api`、在那边跑它的测试、打 tag、再回来升这里 `go.mod` 的 require 版本。别在本仓里复制服务层源码。
13. 本仓 `go.mod` 必须写 `replace github.com/3xport/servesmb => github.com/KiLiMe/servesmb <版本>`，且与 `smbshare-api/go.mod` 里那条一致：replace 只对主模块生效，漏了就会退回收到的上游原版（症状是 `ServeConn` 之类不存在）。`deps_test.go` 的 `TestServesmbReplaceMatches` 守着这条。

## 路径

| 路径 | 职责 |
| --- | --- |
| `cmd/smbshare/main.go` | 图形界面入口：装配 `share.Server` 与 `ui`，支持 `-capture` 截图、`-dir`/`-addr` 等初值 |
| `ui/ui.go` | 界面外壳：选项卡、顶栏启停、状态文字、定时刷新、启停与授权的后台入口 |
| `ui/widget.go` | 跨页控件：提示条、分节卡片、表单行与说明文字 |
| `ui/home.go` | 参数页：共享目录/名/地址/账号、只读、给 PE 的挂载示例 |
| `ui/logs.go` | 日志页：筛选/复制/清空/导出，日志行按级别着色 |
| `ui/privilege.go` | 「这个端口绑不了」那条路：提示条、pkexec 授权、授权后重启自己 |
| `ui/relaunch.go` | `handOver`：放开端口 → 放单实例锁 → 起进程 → 观察存活 |
| `ui/portal_linux.go` | 文件选择框走 XDG 门户的条件判断（Linux） |
| `ui/portal_other.go` | 非 Linux 的空实现 |
| `ui/picker_linux.go` | 文件选择框第二层：按桌面调 `kdialog`/`zenity` |
| `ui/picker_other.go` | 非 Linux 的空实现 |
| `ui/detach_linux.go` / `detach_other.go` | 重启后是否脱离会话（`Setsid`）——平台差异只有这一行 |
| `secret/secret.go` | 口令托给系统钥匙串的接口：`Available`/`Load`/`Save`/`Remove`，`ErrUnavailable`/`ErrNotFound` |
| `secret/secret_linux.go` | 调 `secret-tool`（libsecret）；口令只经 stdin/stdout，不进 argv |
| `secret/secret_other.go` | 非 Linux 不支持：`Available() == false`，界面不画开关 |
| `single/single_linux.go` | 单实例锁（`$XDG_RUNTIME_DIR` 下 flock，写 PID） |
| `single/single_other.go` | 非 Linux 的空实现（Windows 命名互斥量未做） |
| `deps_test.go` | 分层的机械校验：界面不沾 SMB 库、只用 share 合同内的符号、非入口包不直接打印、平台文件成对 |
| `.github/workflows/ci.yml` | gofmt / vet / test，以及 Windows 交叉编译 |
| `Scripts/build.sh` | 本机构建：`go tool mygo build` 出 `build/<os>-<arch>/`，删掉包只留可运行的那一份，再把服务层的 `smbd` 编进同一目录 |
| `mygo.json` | 打包配置（图标、版本、入口 `./cmd/smbshare`），`go tool mygo build` 用 |
| `docs/architecture.md` | 界面的分层、关键时序、与服务层的合同 |
| `docs/development.md` | 构建、运行、截图、跨仓开发 |
| `docs/file-chooser.md` | 文件选择框的三层阶梯，门户与 setcap 的互斥关系 |
| `docs/handoff-winpe.md` | 交接：WinPE 挂载卡点的证据、已证伪的假设、库 fork 的补丁清单 |
