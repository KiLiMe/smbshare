// Package ui 是图形界面：顶栏启停、一页参数、一页日志。
//
// 拆分点与引用方向照 PxeServer 那套：本文件是外壳（状态、选项卡、异步入口、
// 顶层装配），widget.go 是跨页复用的控件，home.go / logs.go 各管一页，
// privilege.go 管「这个端口现在绑不了」那条路。页面文件只读状态、调外壳的
// 入口，不自己起协程。
//
// 界面只认识 share.Server 的三个方法（Start/Stop/Status），内部状态一律从
// Status() 里读，不在界面里另存一份——这样服务被外部停掉时显示也不会走样。
package ui

import (
	"errors"
	"math"
	"os"

	"github.com/egoist/mygo"
	uilite "github.com/egoist/mygo/ui"

	"github.com/KiLiMe/smbshare-api/priv"
	"github.com/KiLiMe/smbshare-api/share"
	"github.com/KiLiMe/smbshare-ui/secret"
)

// 选项卡顺序与 View 里 Segmented 的参数一一对应；调整顺序时两处一起改。
const (
	tabHome = iota
	tabLogs
)

// UI 是界面的全部状态。字段与控件一一对应，除了 status 由定时刷新填入。
type UI struct {
	Win       *mygo.Window // 由 main 填，用来把后台结果送回 UI 线程
	srv       *share.Server
	dir       string
	name      string
	user      string
	pass      string
	addr      string
	readOnly  bool
	remember  bool               // 「记住口令」勾没勾：只记开关，口令在钥匙串里
	secrets   secret.Store       // 钥匙串；不可用或没装配时为 nil，界面就不画那个开关
	passFixed bool               // 口令是环境变量给的：钥匙串不许盖掉它
	tab       int                // 当前页：tabHome / tabLogs
	logScroll uilite.ScrollState // 日志面板滚到哪：默认跟到末尾，人往上翻过就不再拉回
	logFilter int                // 日志筛选：0 = 全部，1 = 警告以上
	notice    string
	lastHint  string // 上次画出来的地址提示：变了要重画（见 Refresh）
	status    share.Status
	busy      bool

	// needCap 是「这个监听地址现在绑不了，缺的是特权端口能力」。判断要读
	// /proc/sys 里的端口下限，而 View 每帧都问一次，所以在构造和改地址时
	// 算好存着（见 retarget）。
	needCap bool

	// OnStarted 在服务成功起来之后拿到这一次生效的参数，由 main 用来记住
	// 「上次能跑通的配置」。界面不认识配置文件，只知道有这件事发生了。
	OnStarted func(share.Options)

	// BeforeRelaunch 在重启自己之前调一次，由 main 用来放单实例锁：新进程
	// 启动时第一件事就是抢它，这里不放，它只会看到「已有一个实例在跑」。
	BeforeRelaunch func()

	// needElevate 表示上一次启动失败在「没权限监听特权端口」上：
	// 这时整块表单变灰，改由一个提示条带「授权并重启」。
	needElevate bool
	// elevateOff 是「人已经点了先不授权」：预检（privMissing）每帧都成立，
	// 不留这个痕迹就收不起来。
	elevateOff bool
	lastAddr   string
	elevateErr string // 自动授权失败的原因（含可手抄的命令）
}

// or 返回第一个非空值，用来给界面初值兜底。
func or(v, fallback string) string {
	if v != "" {
		return v
	}
	return fallback
}

// Defaults 是界面初值：全空就用内置默认，主要给「授权后自动重启」把用户刚填的
// 那一套带回来用。
type Defaults struct {
	Dir, Name, Addr, User, Pass string
	// Remember 是配置文件里记着的「上次勾过记住口令」。
	Remember bool
	// Secrets 是系统钥匙串；main 只在 Available() 时才传，传 nil 等于不支持。
	Secrets secret.Store
}

// New 用默认值（导出当前目录、共享名 pxe、监听 445、只读）创建界面。
func New(srv *share.Server, d Defaults) *UI {
	dir := d.Dir
	if dir == "" {
		if wd, err := os.Getwd(); err == nil {
			dir = wd
		}
	}
	var keyring secret.Store
	if d.Secrets != nil && d.Secrets.Available() {
		keyring = d.Secrets
	}
	addr := or(d.Addr, ":445")
	return &UI{
		srv:       srv,
		dir:       dir,
		name:      or(d.Name, "pxe"),
		user:      or(d.User, "pxe"),
		pass:      or(d.Pass, "pxe"),
		passFixed: d.Pass != "",
		addr:      addr,
		readOnly:  true,
		remember:  d.Remember && keyring != nil,
		secrets:   keyring,

		needCap: priv.NeedsCapability(addr),
	}
}

// appTheme 是界面统一主题：浅灰底、白色卡片、蓝色强调色。
func appTheme() *uilite.Theme {
	t := uilite.LightTheme()
	t.Background = uilite.Hex("#f3f5f7")
	t.Surface = uilite.Hex("#ffffff")
	t.SurfaceHover = uilite.Hex("#f0f4f8")
	t.Border = uilite.Hex("#dfe3e8")
	t.Accent = uilite.Hex("#0067c0")
	t.Radius = 8
	return t
}

// View 由 mygo 每帧调用：整页内容直接搭在 c 上，不返回值。
func (u *UI) View(c *uilite.Context) {
	c.SetTheme(appTheme())
	uilite.Column(c).HeightPercent(100).Padding(16).Gap(12).Children(func() {
		u.topBar(c)
		uilite.Segmented(c, &u.tab, "主页", "日志").FillWidth()
		if u.notice != "" {
			// 提示条挂在选项卡下面而不是某一页里：复制、导出、启动失败都可能
			// 置一句，切页时不该跟着没。
			hintBox(c, u.notice, hintWarn)
		}
		if u.tab == tabLogs {
			// 日志页自己占满余下高度：面板靠 Grow(1) 撑开，套一层 Scroll
			// 它就不长了（docs/findings.md 第 31 条）。
			u.logPage(c)
			return
		}
		// 参数页可能要滚动：分节卡片叠起来比日志页高，窗口压到最小高度时
		// 底部那张卡得能翻出来。
		uilite.Scroll(c).Grow(1).Children(func() {
			uilite.Column(c).FillWidth().Gap(12).Children(func() { u.home(c) })
		})
	})
}

// topBar 是标题、状态与启停：常驻在顶上，切到日志页也能停服务。
func (u *UI) topBar(c *uilite.Context) {
	uilite.Row(c).Gap(10).AlignItems(uilite.Center).Children(func() {
		uilite.Text(c, "SMB 共享").FontSize(20).Bold().Grow(1)
		uilite.Text(c, u.stateText()).FontSize(13)
		uilite.Button(c, "启动").
			Disabled(u.busy || u.status.Running || u.status.Starting || u.needElevate).
			OnClick(u.start)
		uilite.Button(c, "停止").Disabled(u.busy || !u.status.Running).OnClick(u.stop)
	})
}

// stateText 是标题右边那行状态。
func (u *UI) stateText() string {
	switch {
	case u.status.Running:
		return "● 正在监听 " + u.addr + u.modeText()
	case u.showElevate():
		// 原因与出路都在提示条里，这里只报状态，免得同一句话出现两遍。
		return "未运行"
	case u.status.Starting:
		return "… 正在启动"
	case u.status.Err != nil:
		return "✕ 服务异常：" + u.status.Err.Error()
	default:
		return "未运行"
	}
}

// modeText 把只读/可写挂在状态后面：能删文件这件事必须一眼看到。
func (u *UI) modeText() string {
	if u.readOnly {
		return "（只读）"
	}
	return "（可写）"
}

// Refresh 把服务状态搬进界面，并报告界面要看的东西有没有变。
// 没变就别重画：每半秒整页重建一次纯属白烧 CPU。
func (u *UI) Refresh() bool {
	st := u.srv.Status()
	changed := st.Running != u.status.Running ||
		st.Starting != u.status.Starting ||
		st.LastSeq != u.status.LastSeq ||
		errText(st.Err) != errText(u.status.Err)
	// 地址提示是跟着输入框变的内容，不改 status 也不会自动重画；Refresh 是唯一
	// 会被定时调到的重建入口，所以在这里把它也当一次状态比较。
	if hint := addrHint(u.addr); hint != u.lastHint {
		u.lastHint = hint
		changed = true
	}
	// 地址改了就把「先不授权」的收起状态抹掉：人在重新考虑，提示条该回来。
	if u.addr != u.lastAddr {
		u.lastAddr = u.addr
		u.retarget(u.addr)
		changed = true
	}
	u.status = st
	// 跟到末尾，除非人往上翻着在看：新日志不该把人正在读的那段顶走。
	if u.logScroll.Y >= u.logScroll.MaxY {
		u.logScroll.Y = math.MaxFloat32
	}
	return changed
}

// Remember 说「记住口令」勾没勾，由 main 记进配置文件。
func (u *UI) Remember() bool { return u.remember && u.secrets != nil }

// RestoreSavedPass 在开窗之后把钥匙串里的口令填进口令框。
//
// 装配顺序上的原因：填值要回到 UI 线程，而 u.Win 由 main 在 New 之后才填，
// 所以这件事不能放在 New 里，只能由 main 显式叫一次。取钥匙串可能卡在解锁框上，
// 所以照例放后台。
func (u *UI) RestoreSavedPass() {
	if u.secrets == nil || !u.remember || u.passFixed {
		return
	}
	account := u.user
	before := u.pass
	go func() {
		pass, err := u.secrets.Load(account)
		if err != nil || pass == "" {
			return // 取不到就当没存过：口令框留默认值，手输即可
		}
		u.post(func() {
			// 人已经在输了就别抢：只填还没被人改过的那个值。
			if restored, ok := restorePass(u.pass, before, pass); ok {
				u.pass = restored
			}
		})
	}()
}

// restorePass 决定钥匙串里的口令要不要填进输入框：人在读取返回之前已经改过
// 输入框了，就以人的为准，别把刚敲的半个口令换掉。
func restorePass(current, before, loaded string) (string, bool) {
	if loaded == "" || current != before {
		return current, false
	}
	return loaded, true
}

// errText 把可能为 nil 的错误归一成可比较的串。
func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// post 把改动排到 UI 线程上执行：后台协程不能直接改界面读的字段。
func (u *UI) post(fn func()) {
	if u.Win == nil {
		fn()
		return
	}
	u.Win.Update(fn)
}

// start 在后台起服务：起监听可能卡在端口上，别占界面线程。
func (u *UI) start() {
	// 输入框绑的是 u.* 字段，用户敲键时 UI 线程正在写它们：
	// 先在 UI 线程取快照，再交给后台——否则就是和界面线程抢同几个字段。
	o := share.Options{
		Dir: u.dir, Share: u.name, User: u.user, Pass: u.pass,
		Addr: u.addr, ReadOnly: u.readOnly,
	}
	u.busy = true
	u.notice = ""
	u.elevateErr = ""
	onStarted := u.OnStarted
	// 勾选与钥匙串都在 UI 线程取快照：后台不能直接读表单字段。
	remember, keyring := u.remember, u.secrets
	go func() {
		err := u.srv.Start(o)
		// 存/删口令放在启动成功之后：口令对不对是客户端说了算，但至少
		// 别把「根本起不来的那组参数」记进钥匙串。
		var keyErr error
		if err == nil && keyring != nil {
			if remember {
				keyErr = keyring.Save(o.User, o.Pass)
			} else {
				keyErr = keyring.Remove(o.User)
			}
		}
		if err == nil && onStarted != nil {
			// 在后台写：这是磁盘 I/O，不该占着 UI 线程。
			onStarted(o)
		}
		u.post(func() {
			u.busy = false
			u.needElevate = false
			if err != nil {
				// 特权端口没权限：错误原文有几十行，塞进提示条只会糊成一片，
				// 表单变灰 + 一条提示带着「授权」按钮更直接。
				if errors.Is(err, share.ErrPrivilegedPort) {
					u.needElevate = true
				} else {
					u.notice = err.Error()
				}
			} else if keyErr != nil {
				// 服务照常跑着，只是没记住：说一句就够，不打扰。
				u.notice = "口令没能存进钥匙串：" + keyErr.Error()
			}
			u.Refresh()
		})
	}()
}

// stop 停服务，同样是阻塞调用，放后台。
func (u *UI) stop() {
	u.busy = true
	go func() {
		u.srv.Stop()
		u.post(func() {
			u.busy = false
			u.Refresh()
		})
	}()
}

// formArgs 把当前表单翻译成命令行参数，重启后原样恢复。
func (u *UI) formArgs() []string {
	return []string{
		"-dir", u.dir, "-name", u.name, "-addr", u.addr, "-user", u.user,
	}
}
