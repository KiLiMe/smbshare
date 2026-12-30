# smbshare

把一个本地目录通过 SMB2/3 共享出去：图形界面 + 无界面入口 `smbd`（`serve`/`diag`/`probe`/`mcp`/`config`/`version`）。

## 快速启动

```bash
./Scripts/build.sh --test
./build/$(go env GOOS)-$(go env GOARCH)/smbshare
SMBSHARE_PASS=pxe ./build/$(go env GOOS)-$(go env GOARCH)/smbd -dir ~/share -addr :4450
```

## 环境

Go 1.27+；构建用 `go tool mygo`（`github.com/egoist/mygo v0.9.2`，随 go.mod 的 tool 指令拉取）。Linux 桌面需要 X11/Wayland；监听 1024 以下端口需要 `CAP_NET_BIND_SERVICE`。依赖 `github.com/3xport/servesmb`（经 `replace` 指向 fork `KiLiMe/servesmb`，见 `docs/findings.md`）。

## 许可

MIT（见 `LICENSE`）。上游 `servesmb` 与 fork 的补丁见 `docs/findings.md`。
