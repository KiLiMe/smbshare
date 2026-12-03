# 构建、运行与测试

## 构建

```bash
./Scripts/build.sh          # 本机可用的便携目录：build/<os>-<arch>/ 下的 smbshare 与 smbd
./Scripts/build.sh --test   # 编译前先跑 gofmt -l、go vet、go test -race
./Scripts/build.sh --clean  # 先删掉 build/ 下的产物（data/ 留着）
./Scripts/build.sh --install # 再装到本机 Linux 桌面（下面的「装到本机」）
```

构建走 `go tool mygo build` 而不是 `go build`：图标、版本、资源都是 mygo 在打包时注入的，
`go build` 带不上，本地跑出来的东西要和发版的一致。mygo 会把 `.deb`/`.rpm`/压缩包/
`PKGBUILD`/`install.sh` 一起写在产物旁边——那些是发版用的，脚本删掉，只留 `.mygo-files`
列的几样，外加同目录的 `smbd`。

`smbd` 不在本仓库：脚本按包路径 `github.com/KiLiMe/smbshare-api/cmd/smbd` 直接编，靠
`go.mod` 的 `replace` 指到本地那份服务层。两个程序必须同目录——便携规则是「配置在可执行
文件旁的 `data/`」，同目录才共用界面里存的那份参数。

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
```

`smbd` 的子命令（`diag`/`probe`/`mcp`/`config`）见服务层仓库的 `docs/development.md`。

## 跨仓开发

本仓 `go.mod` 带着：

```
replace github.com/KiLiMe/smbshare-api => ../smbshare-api
```

两个仓库并排放在同一个父目录时，改服务层立刻在本仓生效。`require` 里写的是真实 tag
（`v0.1.0`），CI 的第一步就是 `go mod edit -dropreplace` 再 `go mod tidy`，用真版本构建——
所以目录 replace 只影响本机，不影响别人。`go.sum` 的校验和是按目录 replace 生成的，CI
必须重新 tidy 一次，否则报 `missing go.sum entry`。

服务层是公开仓库（`github.com/KiLiMe/smbshare-api`），CI 拉它不需要凭据；本仓私有。
`go.work` 也能用，但别提交：它会让 CI 和别人的构建找不到那两个目录。

## servesmb 的 fork

两个仓库的 `go.mod` 都写了同一条：

```
replace github.com/3xport/servesmb => github.com/KiLiMe/servesmb v1.0.3-smb1refuse.3
```

replace 只对**主模块**生效，所以本仓漏写就会退回收到的上游原版，症状是编译报
`ServeConn`、`NewConnectionHandler` 之类「服务层用到的符号不存在」。
`deps_test.go` 的 `TestServesmbReplaceMatches` 比对两处版本，漂了就红。

## 测试

```bash
gofmt -l .                # 必须无输出
go vet ./...
go test -race ./...       # 真起服务 + go-smb2 客户端挂载
GOOS=windows go build -o /dev/null ./cmd/smbshare
GOOS=darwin go build -o /dev/null ./cmd/smbshare
```

`go test ./...` 里除了界面测试，还有 `deps_test.go` 的五条机械校验：界面不沾 SMB 库、
只用 `shareContract` 里的符号、非入口包不直接往控制台打印、平台差异文件必须成对、
合同里列的符号必须真被用到。分层规则写在那里，改规则就改它，别只在 review 里靠眼力。

## 无头截图

界面改动可以用 `-capture` 自查版式（窗口起来 2 秒后截图退出）：

```bash
XDG_RUNTIME_DIR=/run/user/1000 $B/smbshare -capture /tmp/shot.png
```
