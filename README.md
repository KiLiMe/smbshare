# smbshare-ui

图形界面：把一个本地目录通过 SMB2/3 共享出去（窗口 + 托盘式启停 + 日志面板）。

## 快速启动

```bash
./Scripts/build.sh --test
./build/$(go env GOOS)-$(go env GOARCH)/smbshare
```

服务层（共享本身、`smbd`、MCP）在 [KiLiMe/smbshare-api](https://github.com/KiLiMe/smbshare-api)，本仓库只放界面。

## 环境

Go 1.27+；构建用 `go tool mygo`（`github.com/egoist/mygo v0.9.2`，随 go.mod 的 tool 指令拉取）。Linux 桌面需要 X11/Wayland；监听 1024 以下端口需要 `CAP_NET_BIND_SERVICE`。

## 许可

MIT（见 `LICENSE`）。
