// 拆分点：跨页面复用的控件与文字样式（提示条、分节卡片、表单行）。
// 引用方向：页面文件 → 本文件。本文件不持有状态、不调 server。

package ui

import uilite "github.com/egoist/mygo/ui"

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
func hintBox(c *uilite.Context, text string, kind hintKind, actions ...hintAction) {
	bg, border, fg := hintColors(kind)
	uilite.Row(c).FillWidth().Padding(10).Radius(6).Gap(10).AlignItems(uilite.Center).
		Background(bg).Border(1, border).Children(func() {
		uilite.Text(c, text).FontSize(12).TextColor(fg).Wrap().Grow(1)
		for _, a := range actions {
			uilite.Button(c, a.label).OnClick(a.on)
		}
	})
}

func hintColors(kind hintKind) (bg, border, fg uilite.Color) {
	switch kind {
	case hintError:
		return uilite.Hex("#fef3f2"), uilite.Hex("#fda29b"), uilite.Hex("#b42318")
	case hintOK:
		return uilite.Hex("#ecfdf3"), uilite.Hex("#75e0a7"), uilite.Hex("#027a48")
	default:
		return uilite.Hex("#fff8e6"), uilite.Hex("#f0c36d"), uilite.Hex("#8a5300")
	}
}

// section 是一张分节卡片：标题 + 一组相关控件。
func section(c *uilite.Context, title string, fn func()) {
	t := c.Theme()
	uilite.Column(c).FillWidth().Padding(14).Gap(10).Radius(8).
		Background(t.Surface).Border(1, t.Border).Children(func() {
		uilite.Text(c, title).FontSize(15).Bold()
		fn()
	})
}

// field 是「标签在上、输入框在下」的一栏，与 PxeServer 的表单一致。
func field(c *uilite.Context, label string, v *string) {
	uilite.Column(c).Gap(4).Children(func() {
		uilite.Text(c, label).FontSize(12).TextColor(uilite.Hex("#6b7280"))
		uilite.TextInput(c, v).Height(32)
	})
}

// passField 同 field，只是把输入内容遮起来。
func passField(c *uilite.Context, label string, v *string) {
	uilite.Column(c).Gap(4).Children(func() {
		uilite.Text(c, label).FontSize(12).TextColor(uilite.Hex("#6b7280"))
		uilite.TextInput(c, v).Password().Height(32)
	})
}

// row 把若干栏等宽排成一行。
func row(c *uilite.Context, fields ...func()) {
	uilite.Row(c).Gap(10).Children(func() {
		for _, f := range fields {
			uilite.Column(c).Grow(1).Basis(0).MinWidth(0).Children(f)
		}
	})
}

// sf 是 row 里的一栏。
func sf(c *uilite.Context, label string, v *string) func() {
	return func() { field(c, label, v) }
}

// muted 是一行说明文字。
func muted(c *uilite.Context, text string) {
	uilite.Text(c, text).FontSize(12).TextColor(uilite.Hex("#6b7280")).Wrap()
}

// warnText 是提醒语气的一行字，贴着它说的事放。
func warnText(c *uilite.Context, text string) {
	uilite.Text(c, text).FontSize(12).TextColor(uilite.Hex("#b54708")).Wrap()
}
