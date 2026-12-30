// 拆分点：日志页（筛选、复制、清空、导出）与日志行的切分。
// 引用方向：本文件 → widget.go。日志本身在 share，界面只读。

package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	vui "github.com/vivaui/viva/ui"

	"github.com/KiLiMe/smbshare/logbook"
	"github.com/KiLiMe/smbshare/share"
)

// logPage 是日志页：一行工具栏 + 占满余下高度的滚动面板。
func (u *UI) logPage() {
	lines, all, warn := u.logView()
	vui.Row().Gap(8).Items(vui.Center).Children(func() {
		vui.Choice(&u.logFilter, []int{0, 1}, func(filter int) string {
			if filter == 0 {
				return fmt.Sprintf("全部 %d", all)
			}
			return fmt.Sprintf("警告以上 %d", warn)
		})
		vui.Spacer().Grow(1)
		if vui.Button("复制").Disabled(len(lines) == 0).Clicked() {
			u.copyLogs(lines)
		}
		if vui.Button("清空").Disabled(all == 0).Clicked() {
			u.clearLogs()
		}
		if vui.Button("导出…").Disabled(len(lines) == 0).Clicked() {
			u.exportLogs(lines)
		}
	})
	// 日志面板是只读的滚动视图：Scroll + Follow(true) 让新日志跟到末尾，人往上翻过
	// 就不再拉回；TextSelectionArea 让整片文本可拖选、双击选词、右键复制、Ctrl+C 生效。
	vui.Column().Grow(1).MinHeight(120).Pad(10).Radius(6).
		Background(whiteColor).Border(1, panelBorder).Children(func() {
		vui.Scroll().Grow(1).Follow(true).Children(func() {
			vui.TextSelectionArea(&u.logSel).FillWidth().Children(func() {
				switch {
				case all == 0:
					// 空面板也占位：白框里一片空白看起来像没加载出来。
					vui.Wrap("（还没有日志：启动服务后这里会有连接与读写记录）").FontSize(12).Color(emptyColor)
				case len(lines) == 0:
					// 筛空了要说一句：一片空白看起来像日志坏了。
					vui.Wrap("（没有警告或错误）").Mono().FontSize(12).Color(emptyColor)
				default:
					for _, line := range lines {
						logLine(line)
					}
				}
			})
		})
	})
}

// logLine 是日志的一行：等宽字体，长了就折行，不折会横向溢出被裁掉。
// 警告与错误换个颜色，扫一眼就知道哪几行不对。
func logLine(line share.Line) {
	text := vui.Wrap(line.Text).Mono().FontSize(12)
	switch line.Level {
	case logbook.Warn:
		text.Color(warnColor)
	case logbook.Error:
		text.Color(vui.RGB(180, 35, 24))
	}
}

// logView 把日志切成面板里的行，并数出两个筛选项上的条数。
//
// min 是筛选下限：Debug 表示全都看，Warn 表示只看警告与错误。那行「已滚出缓冲」
// 的提示不受筛选影响——它讲的是缓冲本身，不是某条日志。
//
// 提示要写「只显示最近多少行」而不是「省略多少行」：省略听起来像丢了东西，
// 实际上缓冲本来就是定长的，滚出去的旧行不打算给人看。
func (u *UI) logView() (lines []share.Line, all, warn int) {
	ls, dropped := u.status.Since(0)
	all = len(ls)
	for _, l := range ls {
		if l.Level >= logbook.Warn {
			warn++
		}
	}
	if all == 0 {
		return nil, 0, 0
	}
	// 「全部」就是真的全部，包括 SMBSHARE_TRACE 打开时才有的调试行：
	// 开了跟踪却看不见那几行，是最容易把人带进沟里的一种「正常」。
	min := logbook.Debug
	if u.logFilter == 1 {
		min = logbook.Warn
	}
	out := make([]share.Line, 0, all+1)
	if dropped > 0 {
		out = append(out, share.Line{
			Text: fmt.Sprintf("……（更早的 %d 行已滚出缓冲，只显示最近 %d 行）", dropped, all),
		})
	}
	for _, l := range ls {
		if l.Level >= min {
			out = append(out, l)
		}
	}
	return out, all, warn
}

// logText 是复制与导出共用的正文：每条一行，末尾不留空行。
func logText(lines []share.Line) string {
	texts := make([]string, len(lines))
	for i, l := range lines {
		texts[i] = l.Text
	}
	return strings.Join(texts, "\n")
}

// copyLogs 把当前筛选结果放进剪贴板，报个行数让人知道确实拷了。
func (u *UI) copyLogs(lines []share.Line) {
	text := logText(lines)
	if text == "" {
		return
	}
	if err := app.SetClipboardText(text); err != nil {
		u.notice = "复制失败：" + err.Error()
		return
	}
	n := strings.Count(text, "\n") + 1
	u.notice = fmt.Sprintf("已复制 %d 行日志", n)
}

// clearLogs 清空面板，但不动服务：日志接着往下写。
func (u *UI) clearLogs() {
	u.srv.ClearLogs()
	u.notice = ""
	u.Refresh()
}

// exportLogs 把当前筛选结果另存为文本文件。
//
// 对话框要在 UI 线程上调，只有写文件放后台：导出的可能是一整段会话的日志，
// 不该让界面等着。
func (u *UI) exportLogs(lines []share.Line) {
	text := logText(lines)
	if text == "" {
		return
	}
	path, err := app.SaveFile(app.SaveFileOptions{
		Title:            "导出日志",
		SuggestedName:    filepath.Base(defaultLogPath()),
		DefaultExtension: "log",
		Filters:          []app.FileFilter{{Name: "日志", Pattern: "*.log;*.txt"}},
	})
	if err != nil || path == "" {
		return
	}
	go func() {
		werr := os.WriteFile(path, []byte(text+"\n"), 0o644)
		u.post(func() {
			if werr != nil {
				u.notice = "导出失败：" + werr.Error()
			} else {
				u.notice = "已导出到 " + path
			}
		})
	}()
}

// defaultLogPath 是导出对话框里的默认文件名：带上时间，导两次不会互相覆盖。
func defaultLogPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, "smbshare-"+time.Now().Format("20060102-1504")+".log")
}
