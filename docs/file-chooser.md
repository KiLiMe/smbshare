# 文件选择框：三层阶梯

「选择…」按「越前面越像系统自己的东西」的顺序试，前一层不行才退到下一层：

| 顺序 | 实现 | 什么情况下用 | 代码 |
| --- | --- | --- | --- |
| 1 | XDG 门户（`GTK_USE_PORTAL=1`，KDE 下是 Plasma 的对话框） | 进程可 dump（没带文件能力）且门户在跑 | `ui/portal_linux.go` |
| 2 | 桌面自带的命令行选择器（KDE→`kdialog`，GNOME→`zenity`） | 门户不可用，且这个程序装上了 | `ui/picker_linux.go` |
| 3 | mygo 的 GTK 对话框 | 以上都不行 | `ui/ui.go` 的 `pickDir` |

三层的取舍：门户最原生但和 setcap 互斥（见下节），命令行选择器是**外部进程**、
带不带能力都正常，GTK 内置对话框永远能用但样子跟桌面不配套。

## 第一层：门户（`portal_linux.go`）

`ui/portal_linux.go` 在 `mygo.App.Run()` 之前做决定（必须在 `gtk_init` 之前）：

| 条件 | 行为 |
| --- | --- |
| 环境里已有 `GTK_USE_PORTAL` | 不动，日志说明沿用了它 |
| `PR_GET_DUMPABLE` ≠ 1（带文件能力运行） | 跳过门户，转第二层 |
| `xdg-desktop-portal` 在跑（`busctl --user status` / `gdbus NameHasOwner`） | 设 `GTK_USE_PORTAL=1`，走门户 |
| 门户没起来 | 不设，转第二层 |

### 为什么带 setcap 就得放弃门户

门户靠 `/proc/<pid>/root` 认进程；带文件能力的进程是 non-dumpable，即便同用户也读不到，
门户回 `AccessDenied: Portal operation not allowed: Unable to open /proc/<pid>/root`，
选择框根本弹不出来。`prctl(PR_SET_DUMPABLE, 1)` 能改回标志位，但被 `cap_ptrace_access_check`
拦住，实测无效。

因此 **门户和 setcap 二选一**，445 场景下必然落到第二、三层。

## 第二层：桌面的命令行选择器（`picker_linux.go`）

`desktopPicker` 按 `XDG_CURRENT_DESKTOP` 认桌面（`ubuntu:GNOME` 这类冒号串会拆开比对，
`X-Cinnamon` 会去掉前缀），`pickerArgs` 拼各自的参数：`kdialog --getexistingdirectory <起点>`、
`zenity --file-selection --directory --filename=<起点>`。

- 认不出桌面（如 sway）或程序没装 → `handled=false`，退回第三层。
- 用户取消（非零退出码）或超时（10 分钟）→ `handled=true`、路径为空，**不再**弹 GTK 对话框。
- 本机实测：KDE 桌面默认**没装** `kdialog`，装了之后第二层才生效
  （Arch：`sudo pacman -S kdialog`；Debian/Ubuntu：`sudo apt install kdialog`；
  GNOME 侧对应 `zenity`）。没装时静默退回 GTK 对话框，不会报错。
- `kdialog 26.08.3` 实测：`kdialog --title 测试 --getexistingdirectory /tmp` 正常弹框
  （用 `timeout` 杀掉时退出码 124，即参数被接受）。

## 为什么不照抄 PxeServer「直接禁掉门户」

PxeServer 在 `internal/app/picker_linux.go` 里完全不设 `GTK_USE_PORTAL`，理由是带能力时门户会
让 GTK 报错甚至 SIGABRT。我们的做法是**保留门户、但用 dumpable 判断把它关在门外**：
普通启动（没有能力）时门户本来就能正常工作，白白不用只是少了原生观感；
而一旦带了能力，`portal_linux.go` 根本不会设那个变量，也就没有 portal 失败路径。

## 验证方法

```bash
busctl --user monitor org.freedesktop.portal.Desktop &   # 抓 OpenFile 调用
XDG_RUNTIME_DIR=/run/user/1000 GTK_USE_PORTAL=1 ./build/linux-amd64/smbshare
```

普通启动能看到 `Interface=org.freedesktop.portal.FileChooser Member=OpenFile`，选项里
`directory=true`，随后转发给 `org.freedesktop.impl.portal.FileChooser`（`*-kde`）。
第二层只能靠单测（`ui/picker_linux_test.go` 覆盖桌面识别与参数拼装）+ 真点一次确认。
