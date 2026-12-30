# 构建、运行与测试

## 构建

```bash
go build -o smbd ./cmd/smbd  # 只编无界面入口
./Scripts/build.sh          # 本机可用的便携目录：build/<os>-<arch>/ 下的 smbshare 与 smbd
./Scripts/build.sh --test   # 编译前先跑 gofmt -l、go vet、go test -race
./Scripts/build.sh --clean  # 先删掉 build/ 下的产物（data/ 留着）
./Scripts/build.sh --install # 再装到本机 Linux 桌面（下面的「装到本机」）
```

带图标的界面版走 `go tool mygo build` 而不是 `go build`：图标、版本、资源都是 mygo 在打包时
注入的，`go build` 带不上，本地跑出来的东西要和发版的一致。mygo 会把 `.deb`/`.rpm`/压缩包/
`PKGBUILD`/`install.sh` 一起写在产物旁边——那些是发版用的，脚本删掉，只留 `.mygo-files`
列的几样，外加同目录的 `smbd`。

`smbd` 就在本仓库的 `./cmd/smbd`，脚本把它和界面版编进同一目录——便携规则是「配置在可执行
文件旁的 `data/`」，两个程序同目录才共用界面里存的那份参数。

要发版才直接跑 `go tool mygo build`（包和安装器都在 `build/<os>-<arch>/` 里）。

## 装到本机（Linux 桌面）

```bash
./Scripts/build.sh --install
```

装到 `~/.local/opt/smbshare`（`smbshare`、`smbd`、图标、`data/`）与
`${XDG_DATA_HOME:-~/.local/share}/applications/smbshare.desktop`，不写 `/usr`、不 sudo。

- 拷哪些文件以 mygo 写在产物旁的 `.mygo-files` 为准，只多一个 `smbd`；两个程序必须同目录。
- `data/` 只在缺席时建出来，**升级不覆盖**：界面里存的参数在里面。
- 菜单项的 `Exec`/`Icon` 改成绝对路径——mygo 原版按名字调，只在它自己那个目录里解析得到。
- 拷文件是「写 `.new` 再 `mv`」覆盖，正在跑的实例占着旧二进制也不会 ETXTBSY。

445 的授权脚本不做：装上的是另一份文件，之前 `setcap` 的能力不会跟过来。装完它会打印
该执行的 `pkexec setcap cap_net_bind_service=+ep ~/.local/opt/smbshare/smbshare`，以及
「带能力就用不了门户」的提醒（`docs/file-chooser.md`）。

## 运行

```bash
B=build/$(go env GOOS)-$(go env GOARCH)
$B/smbshare                      # 界面里填目录/共享名/用户名/口令/地址
SMBSHARE_PASS=pxe $B/smbd -dir ~/share -addr :4450 -user pxe   # 同目录的无界面版
SMBSHARE_PASS=pxe $B/smbd -dir ~/share -writable    # 默认只读
```

`smbd` 不给子命令、直接写参数等价于 `serve`；下面几个子命令给终端、脚本和 AI 用：

```bash
./smbd help                  # 全部子命令
./smbd version

# 只检查参数与环境，不启动任何东西。退出码 0 = 全过，1 = 有失败项。
SMBSHARE_PASS=pxe ./smbd diag -dir ~/share -addr :4450
./smbd diag -dir ~/share -addr :4450 -json     # 同一份数据的 JSON 形态

# 真起一次服务，用 go-smb2 客户端从外面验：连接、认证、挂载、列目录、读文件、
# 写权限（只读共享验拒绝）、错误口令被拒。验完自停。
SMBSHARE_PASS=pxe ./smbd probe -dir ~/share -addr :4450
SMBSHARE_PASS=pxe ./smbd probe -dir ~/share -addr :4450 -writable

# 作为 MCP 服务端运行，供 AI 客户端接（JSON-RPC 走 stdin/stdout）。
SMBSHARE_PASS=pxe ./smbd mcp -dir ~/share -addr :4450

# 配置文件在哪、怎么定的、里面是什么（不跑任何东西）。
./smbd config
./smbd config -json
```

口令只从 `SMBSHARE_PASS` 取，不进 `argv`（会留在 `ps` 和 shell 历史里）。`-pass` 这个 flag
是给老脚本留的，新写的别用。

**默认便携**：可执行文件旁边建一个 `data/`，配置就存在那儿（`docs/config.md`）。
调参时想回到「不读也不写配置」的老行为，加 `-no-config`。测试和 CI 用
`SMBSHARE_DATA=$(mktemp -d)` 站在临时目录上，不去碰开发机上真实的那份。

**`diag` 与 `probe` 的分工**：`diag` 只答「按这组参数现在能不能起」，不产生副作用
（端口探测会短暂绑一下随即放开）；`probe` 会真起服务，因此能答「客户端到底能不能用」。
`Start` 返回 nil 只证明端口在监听，证明不了认证和只读拒绝——那正是 `probe` 存在的理由。

## AI 客户端接 MCP

`smbd mcp` 是一个 stdio MCP 服务端，工具如下：

| 工具 | 作用 |
| --- | --- |
| `smbd_status` | 状态 + 逐项自检（目录、共享名、用户名、地址、口令、端口）。先调它 |
| `smbd_start` | 启动共享；参数缺省时用启动本进程时的命令行取值 |
| `smbd_stop` | 停掉并释放端口；本来没跑也返回成功 |
| `smbd_probe` | 端到端探测；共享没在跑就自己起一个、验完停掉 |
| `smbd_logs` | 最近 N 行日志（缺省 40，范围 1..500） |

两条不能靠约定、只能靠实现的规矩：

- **口令不进工具参数**。只从启动本进程的 `SMBSHARE_PASS` 读；没有时 `smbd_start`
  失败并说清怎么补。工具参数会进客户端日志和模型上下文，那比 `argv` 更糟。
- **共享由 MCP 进程持有**，会话结束（stdin 关闭）就停。它不是一个常驻服务。

`smbd_probe` 在只读共享上会故意写一个探测文件，用来验「写入被拒」；可写共享上写完
立即删掉。目录里因此可能出现又消失的 `smoketest-probe.txt`。

MCP 客户端配置大致是：

```json
{
  "mcpServers": {
    "smbd": {
      "command": "/绝对路径/smbd",
      "args": ["mcp", "-dir", "/home/you/share", "-addr", ":4450"],
      "env": { "SMBSHARE_PASS": "pxe" }
    }
  }
}
```

## 测试

```bash
gofmt -l .                # 必须无输出
go vet ./...
go test -race ./...       # 真起服务 + go-smb2 客户端挂载
GOOS=windows go build ./...
GOOS=darwin go build ./...
```

`go test ./...` 里除了功能测试，还有 `deps_test.go` 的机械校验：服务层不 import mygo 与
界面包、界面不沾 SMB 库且只用服务层公开包、只用 `shareContract` 里的 `share` 符号、
叶子层不反向依赖 `share`/`priv`、非入口包不直接往控制台打印、平台差异文件必须成对、
`mcp` 只许用标准库。分层规则写在那里，改规则就改它，别只在 review 里靠眼力。

`go.mod` 里两条 `replace`（`servesmb`、`mygo`）各指向自己的 fork，全仓库各只有一处；
补丁的实测记录见 `docs/findings.md`，每条补丁都有本仓测试锁住。

## 无头截图

界面改动可以用 `-capture` 自查版式（窗口起来 2 秒后截图退出）：

```bash
XDG_RUNTIME_DIR=/run/user/1000 $B/smbshare -capture /tmp/shot.png
```

## 手工验证共享

```bash
smbclient //127.0.0.1/pxe -p 4450 -U 'pxe%pxe' -c 'ls; get hello.txt'
```
