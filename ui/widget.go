// 拆分点：跨页面复用的控件与文字样式（提示条、分节卡片、表单行）。
// 引用方向：页面文件 → 本文件。本文件不持有状态、不调 server。

package ui

import vui "github.com/vivaui/viva/ui"

// 界面统一的文字与提示颜色（与 Viva 的浅色主题配套）。
var (
	mutedColor  = vui.RGB(107, 114, 128)
	warnColor   = vui.RGB(181, 71, 8)
	whiteColor  = vui.RGB(255, 255, 255)
	borderColor = vui.RGB(223, 227, 232)
	panelBorder = vui.RGB(221, 221, 221)
	emptyColor  = vui.RGB(136, 136, 136)
)

// hintKind 决定提示条的颜色：warn 是「还差一步」，error 是「失败了」，ok 是「刚做完」。
type hintKind int

const (
	hintWarn hintKind = iota
	hintError
	hintOK
)

// hintAction 是提示条右侧的补救按钮：把文案里的一步做成可点的。
type hintAction struct {
	label string
	on    func()
}

// hintBox 是页面里的内联提示条（不是浮动通知）。文案要短：长解释留给弹框与文档。
func hintBox(text string, kind hintKind, actions ...hintAction) {
	bg, border, fg := hintColors(kind)
	vui.Row().FillWidth().Pad(10).Radius(6).Gap(10).Items(vui.Center).
		Background(bg).Border(1, border).Children(func() {
		vui.Wrap(text).FontSize(12).Color(fg).Grow(1)
		for _, a := range actions {
			action := a
			if vui.Button(action.label).Clicked() {
				action.on()
			}
		}
	})
}

func hintColors(kind hintKind) (bg, border, fg vui.Color) {
	switch kind {
	case hintError:
		return vui.RGB(254, 243, 242), vui.RGB(253, 162, 155), vui.RGB(180, 35, 24)
	case hintOK:
		return vui.RGB(236, 253, 243), vui.RGB(117, 224, 167), vui.RGB(2, 122, 72)
	default:
		return vui.RGB(255, 248, 230), vui.RGB(240, 195, 109), vui.RGB(138, 83, 0)
	}
}

// section 是一张分节卡片：标题 + 一组相关控件。
func section(title string, fn func()) {
	t := *vui.PageTheme()
	vui.Column().FillWidth().Pad(14).Gap(10).Radius(8).
		Background(t.Card).Border(1, t.Border).Children(func() {
		vui.Text(title).FontSize(15).Bold()
		fn()
	})
}

// field 是「标签在上、输入框在下」的一栏。
func field(label string, v *string, disabled bool) {
	vui.Column().Gap(4).Children(func() {
		vui.Text(label).FontSize(12).Color(mutedColor)
		vui.TextField(v, label, "").Height(32).Disabled(disabled)
	})
}

// passField 同 field，只是把输入内容遮起来。
func passField(label string, v *string, disabled bool) {
	vui.Column().Gap(4).Children(func() {
		vui.Text(label).FontSize(12).Color(mutedColor)
		vui.TextField(v, label, "").Secure().Height(32).Disabled(disabled)
	})
}

// row 把若干栏等宽排成一行。
func row(fields ...func()) {
	vui.Row().Gap(10).Children(func() {
		for _, f := range fields {
			vui.Column().Grow(1).Basis(0).MinWidth(0).Children(f)
		}
	})
}

// sf 是 row 里的一栏。
func sf(label string, v *string, disabled bool) func() {
	return func() { field(label, v, disabled) }
}

// passFieldFn 是 row 里的一栏口令输入。
func passFieldFn(label string, v *string, disabled bool) func() {
	return func() { passField(label, v, disabled) }
}

// muted 是一行说明文字。
func muted(text string) {
	vui.Wrap(text).FontSize(12).Color(mutedColor)
}

// warnText 是提醒语气的一行字，贴着它说的事放。
func warnText(text string) {
	vui.Wrap(text).FontSize(12).Color(warnColor)
}
