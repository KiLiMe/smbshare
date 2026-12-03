# 界面的分层与关键时序

本仓库是**界面层**。共享本身在 `KiLiMe/smbshare-api`：`share` 不认识 mygo，`ui` 不认识
SMB 库——两边只通过下面这份合同交互。

## 与服务层的合同

`deps_test.go` 的 `shareContract` 就是全部接触面，一个字都不多：

| 符号 | 用来做什么 |
| --- | --- |
| `share.New` | 造一个服务实例 |
| `share.Server` | 持有它，调 `Start`/`Stop`/`Status` |
| `share.Options` | 一次启动的全部输入（与界面控件一一对应） |
| `share.Status` | 内部状态的唯一真相，界面不另存一份 |
| `share.Line` | 日志页的每一行 |
| `share.ErrPrivilegedPort` | 认「这个端口现在绑不了」，走提权那条路 |

另外允许直接用服务层的 `priv`（缺不缺能力、怎么要、怎么核对）、`logbook`（级别与 `Tag`）、
`settings`（参数持久化）、`paths`（配置文件在哪）。除此之外的路都不许走。

## 分层

```
cmd/smbshare/main.go   装配：解析 flag、创建 share.Server、把 ui 与 server 接起来
ui                     界面外壳 + 两页 + 平台差异（提权、文件选择框、单实例、钥匙串）
secret                 口令托给系统钥匙串：Linux 走 secret-tool，其余平台空实现
single                 单实例锁
```

`ui` 里页面文件只读状态、调外壳的入口，不自己起协程；状态机只有「未启动 / 启动中 /
运行中」，`busy` 期间按钮禁用避免连点。「运行中」时状态行后面挂只读/可写，因为
「客户端能不能删文件」是 PXE 场景的第一问题。

界面不碰配置文件——`ui.OnStarted` 只是把「真的起来了」这件事交给 `main`，由 `main`
决定要不要存。

## 关键时序：提权后重启

能力加在文件上、只在 `exec` 时生效，当前进程拿不到，只能重新拉起自己。这条路的秩序写在
`handOver` 里，两步都不能省、也不能换顺序：

1. `srv.Stop()` 放开端口——否则新进程 bind 不上；
2. 放单实例锁；
3. 起进程，观察 `relaunchGrace` 看它有没有活下来。

锁原本只在自己正常退出时放（`OnClosed`），而这条路走的是 `os.Exit`——不放锁的话新进程
启动时先抢锁，只会看到「已有一个实例在跑」然后退出，父亲随后也交棒退出，两边都没了。

新进程的界面初值由 `relaunchArgs` 从命令行参数带回来（口令走环境变量，不进 argv）。

## 平台差异

`deps_test.go` 的 `TestPlatformFilePairs` 要求成对落地，不写运行期 `runtime.GOOS` 分支：

| 文件 | 内容 |
| --- | --- |
| `relaunch.go` | `handOver`：放开端口 → 放锁 → 起进程 → 观察存活；`relaunchArgs`/`survived` 两端共用 |
| `detach_linux.go` / `detach_other.go` | 重启后是否脱离会话（`Setsid`）——平台差异只有这一行 |
| `portal_linux.go` | `EnablePortalFileChooser`（`GTK_USE_PORTAL`）、`portalRunning`、`dumpable` |
| `portal_other.go` | 非 Linux 空实现 |
| `picker_linux.go` | `pickDirExternal`：按桌面调 `kdialog`/`zenity`，失败返回 `false` 让调用方回落 GTK |
| `picker_other.go` | 非 Linux 空实现（`handled=false`） |
| `secret/secret_linux.go` | `secret-tool`（libsecret）：`store` 口令过 stdin、`lookup` 读 stdout、`clear` 删除 |
| `secret/secret_other.go` | 非 Linux 空实现（`Available() == false`，界面不画开关） |
| `single/single_linux.go` | `Acquire` 在 `$XDG_RUNTIME_DIR` 上 flock，写 PID |
| `single/single_other.go` | 非 Linux 空实现 |

服务层那边的平台差异（`priv`）在 `smbshare-api/docs/architecture.md`。
