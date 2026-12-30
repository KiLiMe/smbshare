# 文件选择框：Viva 的门户优先与 setcap 回退

界面用 Viva。Viva 在 Linux 上把 `app.OpenDirectory` / `app.SaveFile` 交给系统选择框：
先走 XDG 门户（`org.freedesktop.portal.FileChooser`，KDE 下是 Plasma 自己的对话框），
门户服务不在时才退回桌面自带的 `zenity` / `kdialog`（`internal/platform/linux` 的
`OpenDirectories` / `SaveFile`）。

## 为什么带 setcap 时要绕开门户

门户靠 `/proc/<pid>/root` 认进程；带文件能力的进程是 non-dumpable，即便同用户也读不到，
门户回 `AccessDenied: Portal operation not allowed: Unable to open /proc/<pid>/root`，
选择框根本弹不出来。`prctl(PR_SET_DUMPABLE, 1)` 能改回标志位，但被 `cap_ptrace_access_check`
拦住，实测无效。

Viva 自己的回退只在「门户服务不在」时触发；门户**在**但返回 AccessDenied 时它把错误交给
调用方。所以带能力的进程必须绕开 viva 的门户路径：

| 顺序 | 情况 | 走哪里 | 代码 |
| --- | --- | --- | --- |
| 1 | 进程 non-dumpable（带了文件能力）且桌面认识 | 桌面外部选择器 `kdialog`/`zenity` | `ui/picker_linux.go`（`pickDir` 里优先调） |
| 2 | 其余情况 | Viva 的 `app.OpenDirectory`：门户优先，门户不在退 `zenity`/`kdialog` | `ui/home.go` 的 `pickDir` |
| 3 | non-dumpable 但桌面不认识或外部程序没装 | 仍落到 Viva 的 `app.OpenDirectory`（门户可能拒绝） | 同上 |

`ui/dumpable_linux.go` 的 `nonDumpable()` 读 `PR_GET_DUMPABLE`（`/proc/self/status` 的
`NoNewPrivs` 之外这一位，1 = 普通进程，2 = 带能力/提权过的进程）。非 Linux 上
`nonDumpable()` 恒为 false：Windows/macOS 的文件对话框本来就是系统原生控件。

**带 setcap 的机器若想保证有选择框**：桌面是 KDE/LXQt 等装 `kdialog`，GNOME/XFCE 等装
`zenity`（Arch：`sudo pacman -S kdialog`；Debian/Ubuntu：`sudo apt install kdialog` 或
`zenity`）。没有外部选择器时，non-dumpable 路径只能让 Viva 去试门户。

## 外部选择器（`picker_linux.go`）

`desktopPicker` 按 `XDG_CURRENT_DESKTOP` 认桌面（`ubuntu:GNOME` 这类冒号串会拆开比对，
`X-Cinnamon` 会去掉前缀），`pickerArgs` 拼各自的参数：`kdialog --getexistingdirectory <起点>`、
`zenity --file-selection --directory --filename=<起点>`。

- 认不出桌面（如 sway）或程序没装 → `handled=false`，交给 viva 的选择框。
- 用户取消（非零退出码）或超时（10 分钟）→ `handled=true`、路径为空，**不再**弹第二个框。
- 本机实测：KDE 桌面默认**没装** `kdialog`，装了之后外部路径才生效；没装时正常进程仍由
  viva 走门户，不受影响。
- `kdialog 26.08.3` 实测：`kdialog --title 测试 --getexistingdirectory /tmp` 正常弹框
  （用 `timeout` 杀掉时退出码 124，即参数被接受）。

## 导出日志

日志页的「导出…」走 Viva 的 `app.SaveFile`（`SuggestedName` 带时间，过滤 `*.log;*.txt`），
写文件放后台。带能力时的门户限制同上。

## 为什么不照抄 PxeServer「直接禁掉门户」

PxeServer 在 `internal/app/picker_linux.go` 里完全不设 `GTK_USE_PORTAL`，理由是带能力时门户会
让 GTK 报错甚至 SIGABRT。Viva 的 `app.OpenDirectory` 不经过进程内 GTK 对话框（默认 XCB 后端
更是纯 Go），普通启动时门户本来就能正常工作；我们只在 `nonDumpable()` 时改走外部选择器，
既不丢门户的原生观感，也不让带能力的进程撞上门户拒绝。

## 验证方法

```bash
busctl --user monitor org.freedesktop.portal.Desktop &   # 抓 OpenFile 调用
./build/linux-amd64/smbshare                            # 点「选择…」
```

普通启动能看到 `Interface=org.freedesktop.portal.FileChooser Member=OpenFile`，选项里
`directory=true`，随后转发给 `org.freedesktop.impl.portal.FileChooser`（`*-kde`）。
带能力启动（`pkexec setcap cap_net_bind_service=+ep ...`）时不应出现门户调用，而是直接起
`kdialog`/`zenity`。外部选择器与桌面识别由 `ui/picker_linux_test.go` 覆盖。
