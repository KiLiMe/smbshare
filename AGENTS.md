# AGENTS.md

本文件只写**约定**和**路径**。架构、踩坑、待办一律进 `docs/`。

本仓库同时包含两层，同一个模块 `github.com/KiLiMe/smbshare`：

- **服务层**：共享本身、无界面入口 `smbd`、配置与日志；
- **界面层**：Viva 图形界面 `smbshare`、钥匙串、单实例锁、提权重启。

界面层只经服务层的公开包使用服务；服务层的包不许 import 界面库或界面包。这条边界由
`deps_test.go` 机械守住。

本仓库是**公开仓库**（MIT）：注释、文档、测试里不写真实口令与本机路径，示例一律用 `pxe`。

## 约定

1. 代码按职责分层，干净、模块化。不因为「提了个需求」就往现有结构里硬塞功能；如果找不到自然的落点、必须重构才能干净实现，先停下来说明，别动手。
2. 根目录 `AGENTS.md` 只放约定和路径；其余文档进 `docs/`。
3. `README.md` 只保留五项：项目名称、一句话简介、快速启动三步命令、依赖环境版本、许可。不写宽泛表述（「强大」「高效」「易于扩展」之类）。
4. 上游库的实测行为、错误信息原文写进 `docs/findings.md`，不要散在注释和 README 里；界面自己的踩坑进本仓 `docs/`。
5. 口令只从环境变量 `SMBSHARE_PASS`、界面输入或系统钥匙串取，绝不进命令行参数（会留在 `ps` 和 shell 历史里）；也绝不进 MCP 工具参数（会留在客户端日志和模型上下文里）。过 `secret-tool` 时只走 stdin/stdout。
6. 只读共享的修改请求要显式返回 `STATUS_ACCESS_DENIED`，文件系统层也要拒绝写入。
7. 平台差异用 build tag 分文件（`*_linux.go` / `*_other.go`），不写运行期 `runtime.GOOS` 分支。
8. 提交前 `gofmt -l .` 无输出、`go vet ./...` 与 `go test -race ./...` 通过；服务层 `GOOS=windows`、`GOOS=darwin` 交叉编译通过，界面用 `go tool viva build` 至少验证本机目标（Linux/Windows 纯 Go，macOS 在 macOS 上编）。界面改动必须用 `-capture` 截图自查版式。
9. 本地构建一律用 `./Scripts/build.sh`（`go tool viva build` 打包界面，并把 `smbd` 编进同一目录）；只改服务层时 `go build ./cmd/smbd` 就够。别用 `go build -o build/smbshare`：版本、图标与资源由 viva 在打包时按 `viva.toml` 注入。
10. 给依赖打补丁就走 `go.mod` 的 `replace` 指向 fork（`servesmb` 的补丁见 `docs/findings.md` 第 21、22、26 条），不在本仓里复制依赖源码。每个补丁都要有一条在本仓里的测试锁住它——摘掉 `replace` 该测试必红。`servesmb` 与 `viva` 的 replace 全仓库各只有一条。
11. **服务层不认识界面**：`share`/`cli`/`mcp`/`smoketest`/`settings`/`paths`/`logbook`/`priv`/`cmd/smbd` 不 import `github.com/vivaui/viva`，也不 import 界面包，也不为界面加「只给界面用」的导出。界面需要的面，就是服务层该公开的面；它不够用，说明服务层缺一个概念，在服务层补。
12. **界面用 Viva 且不碰协议**：界面包（`ui`/`secret`/`single`/`cmd/smbshare`）用 `github.com/vivaui/viva` 绘制界面，不 import SMB 库（`servesmb`、`go-smb2`），只许用服务层的公开包（`share`/`priv`/`logbook`/`settings`/`paths`），且只用 `deps_test.go` 的 `shareContract` 里列出的 `share` 符号。想加一个，先问「这该由服务层处理完再给我吗」。
13. 界面不碰配置文件：`ui.OnStarted` 只把「真的起来了」这件事交给 `cmd/smbshare/main.go`，由它决定要不要存。

## 路径

| 路径 | 职责 |
| --- | --- |
| `cmd/smbd/main.go` | 无界面入口：只把 `cli` 接到 stdin/stdout 与退出码 |
| `cmd/smbshare/main.go` | 图形界面入口：装配 `share.Server` 与 `ui`，支持 `-capture` 无头截图、`-dir`/`-addr` 等初值 |
| `cli/cli.go` | 子命令分派（`serve`/`diag`/`probe`/`mcp`/`config`/`version`）与共享参数的唯一默认值、读改写配置文件 |
| `cli/diag.go` | `diag`/`probe` 两个子命令：诊断只读参数，探测真起一次服务再自检 |
| `cli/mcp.go` | `mcp` 子命令：把起停与诊断包成 MCP 工具，会话结束自停 |
| `cli/text.go` | 诊断与探测结果的终端渲染（JSON 那份在 `diag.go`，读同一份数据） |
| `cli/config.go` | `config` 子命令：配置文件在哪、怎么来的、里面是什么 |
| `paths/paths.go` | 文件放哪：默认便携（可执行文件旁 `data/`），只读安装位置才退回用户配置目录 |
| `settings/settings.go` | 那份配置文件的读写（不含口令），原子写、保留不认识的键 |
| `mcp/mcp.go` | MCP 协议层：JSON-RPC 2.0 按行收发、方法分派 |
| `mcp/handlers.go` | `initialize`/`tools`/`resources` 的处理函数 |
| `mcp/args.go` | 工具参数的读取与 schema 构造 |
| `smoketest/smoketest.go` | 用 `go-smb2` 客户端从外面验一遍共享；不依赖 `share` |
| `share/server.go` | 生命周期 `Start`/`Stop`/`Status`、监听与会话收尾 |
| `share/options.go` | 参数归一化与校验、bind 失败翻译、`ErrPrivilegedPort` |
| `share/backend.go` | 装配 `servesmb`、NTLMv2 账号和共享 |
| `share/filesystem.go` | 共享目录边界与只读路径的大小写回退 |
| `share/log.go` | SMB 事件、带级别的日志行与序号、日志文件（`LogTo`/`LogToDefault`/`ClearLogs`/`CloseLog`） |
| `logbook/logbook.go` | 日志级别（`Debug`/`Info`/`Warn`/`Error`）与 `Tag` |
| `logbook/sink.go` | 日志落盘：单协程写、2MB 轮转 `.old`、队列满丢副本不阻塞服务 |
| `priv/priv.go` | 与平台无关的两问：`NeedsCapability`（这个地址缺不缺能力）、`Executable` |
| `priv/priv_linux.go` | 能不能绑特权端口：`CapEff` + `ip_unprivileged_port_start`，`ManualCommand`（Linux） |
| `priv/elevate_linux.go` | 低端口授权（已有能力即返回 → `pkexec setcap`），nosuid 预检、`getcap` 核对生效位（Linux） |
| `priv/port.go` | 从 `host:port` 取端口号与端口原文（`Port`/`PortText`）；跨平台 |
| `priv/priv_other.go` | 非 Linux：恒为「不用管」，只给一句提示 |
| `ui/ui.go` | Viva 界面外壳：主题、选项卡、顶栏启停、状态文字、定时刷新、启停与授权的后台入口 |
| `ui/widget.go` | 跨页控件：提示条、分节卡片、表单行与说明文字 |
| `ui/home.go` | 参数页：共享目录/名/地址/账号、只读、给 PE 的挂载示例 |
| `ui/logs.go` | 日志页：筛选/复制/清空/导出，日志行按级别着色 |
| `ui/privilege.go` | 「这个端口绑不了」那条路：提示条、pkexec 授权、授权后重启自己 |
| `ui/relaunch.go` | `handOver`：放开端口 → 放单实例锁 → 起进程 → 观察存活 |
| `ui/dumpable_linux.go` / `dumpable_other.go` | `nonDumpable`：setcap 后进程不可 dump，文件选择框要避开 XDG 门户（Linux） |
| `ui/picker_linux.go` | 文件选择框的桌面外部选择器回退：按桌面调 `kdialog`/`zenity` |
| `ui/picker_other.go` | 非 Linux 的空实现 |
| `ui/detach_linux.go` / `detach_other.go` | 重启后是否脱离会话（`Setsid`）——平台差异只有这一行 |
| `ui/view_test.go` / `ui/view_logs_test.go` | 无头驱动里的页面声明、切页与日志面板测试（Viva headless） |
| `secret/secret.go` | 口令托给系统钥匙串的接口：`Available`/`Load`/`Save`/`Remove`，`ErrUnavailable`/`ErrNotFound` |
| `secret/secret_linux.go` | 调 `secret-tool`（libsecret）；口令只经 stdin/stdout，不进 argv |
| `secret/secret_other.go` | 非 Linux 不支持：`Available() == false`，界面不画开关 |
| `single/single_linux.go` | 单实例锁（`$XDG_RUNTIME_DIR` 下 flock，写 PID） |
| `single/single_other.go` | 非 Linux 的空实现（Windows 命名互斥量未做） |
| `deps_test.go` | 两层的机械校验：import 方向（服务层不沾界面库、界面不沾 SMB 库）、`share` 合同、`mcp` 只用标准库、非入口包不直接打印、平台文件成对 |
| `.github/workflows/ci.yml` | gofmt / vet / test，smbd 交叉编译，Viva 各目标构建（macOS 在 macOS runner） |
| `Scripts/build.sh` | 本机构建：`go tool viva build` 出 `build/<os>-<arch>/smbshare`，再把 `./cmd/smbd` 编进同一目录；`--install` 装 Linux 桌面 |
| `viva.toml` | Viva 应用清单（`name`/`id`/`version`/图标/入口 `./cmd/smbshare`），`go tool viva build` 用 |
| `docs/architecture.md` | 两层的分层、`share` 合同、关键时序、平台差异文件 |
| `docs/findings.md` | 上游库与系统行为的实测记录、fork 的补丁清单 |
| `docs/running-on-445.md` | 445 的授权路径与客户端命令 |
| `docs/config.md` | 配置文件的位置判定、存什么、三个入口怎么用它 |
| `docs/development.md` | 构建、运行、MCP、测试、截图 |
| `docs/file-chooser.md` | 文件选择框：Viva 门户/外部选择器与 setcap 的互斥关系 |
| `docs/handoff-winpe.md` | 交接（历史）：WinPE 挂载卡点的证据、已证伪的假设、库 fork 的补丁清单 |
| `docs/pxeserver-integration.md` | 接入 PxeServer 的待办 |
