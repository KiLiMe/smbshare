// smbshare：Viva 界面 + servesmb，把一个本地目录通过 SMB2/3 共享出去。
//
// 这个目录是 PxeServer 加 SMB 支持前的原型，刻意做小：配置只有一份
// （见 settings），没有 i18n——那些在主项目里已经有成熟做法。
package main

import (
	"bytes"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"os"
	"time"

	vapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	vui "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"github.com/KiLiMe/smbshare/secret"
	"github.com/KiLiMe/smbshare/settings"
	"github.com/KiLiMe/smbshare/share"
	"github.com/KiLiMe/smbshare/single"
	"github.com/KiLiMe/smbshare/ui"
)

//go:embed appicon.png
var appIcon []byte

// appClass 是 Linux 桌面把窗口与启动器条目对上的标识，与 viva.toml 的 [app] id 一致。
const appClass = "com.kilime.smbshare"

// afterOrClosed 等 d 到点，或者在窗口被关掉（done 关闭）时提前返回 false。
// 窗口一关就没必要再往界面里写东西，后台轮询靠它收尾。
func afterOrClosed(done <-chan struct{}, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-done:
		return false
	case <-timer.C:
		return true
	}
}

// decodeWindowIcon 把内嵌的 PNG 转成 viva 的窗口图标。
func decodeWindowIcon(data []byte) (vapp.WindowIcon, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return vapp.WindowIcon{}, err
	}
	b := img.Bounds()
	if b.Dx() != b.Dy() {
		return vapp.WindowIcon{}, fmt.Errorf("窗口图标必须是正方形，得到 %dx%d", b.Dx(), b.Dy())
	}
	rgba := make([]byte, b.Dx()*b.Dy()*4)
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			i := (y*b.Dx() + x) * 4
			rgba[i], rgba[i+1], rgba[i+2], rgba[i+3] = byte(r>>8), byte(g>>8), byte(bl>>8), byte(a>>8)
		}
	}
	return vapp.WindowIcon{Size: b.Dx(), RGBA: rgba}, nil
}

// statusKey 是后台轮询比较的那几个状态字段：只有它们变了才叫窗口线程刷新。
type statusKey struct {
	running, starting bool
	seq               uint64
	err               string
}

func keyOf(st share.Status) statusKey {
	k := statusKey{running: st.Running, starting: st.Starting, seq: st.LastSeq}
	if st.Err != nil {
		k.err = st.Err.Error()
	}
	return k
}

// capture 用 Viva 的无头会话画一帧并截图。版面自查用，不需要真的开窗口。
func capture(path string, u *ui.UI, icon vapp.WindowIcon) error {
	theme := ui.AppTheme()
	page := vui.NewPage(vui.PageConfig{View: u.View, Theme: &theme})
	session, err := headless.Open(desktop.Configure(page, vapp.Config{
		Title: "SMB 共享", Width: 800, Height: 760, MinWidth: 640, MinHeight: 700,
		Class: appClass, Icon: icon,
	}), nil, headless.Options{Scale: 1})
	if err != nil {
		return err
	}
	defer session.Close()
	if err := session.Frame(); err != nil {
		return err
	}
	return session.Screenshot(path)
}

func main() {
	capturePath := flag.String("capture", "", "把窗口截图写到指定 PNG 后退出")
	// 这几个只是界面初值，主要给「授权后自动重启」用：把用户刚才填的带回来，
	// 免得重启后要重填一遍。口令走环境变量，不进 argv（ps 里能看见）。
	dir := flag.String("dir", "", "共享目录初值（默认当前目录）")
	name := flag.String("name", "pxe", "共享名初值")
	addr := flag.String("addr", ":445", "监听地址初值")
	user := flag.String("user", "pxe", "用户名初值")
	noConfig := flag.Bool("no-config", false, "不读也不写配置文件")
	flag.Parse()

	// 命令行上写了的为准，没写的用上次存下的：这样「授权后重启」带着四个 flag
	// 回来时不会被旧配置搅混，而平时双击打开就接着上次的目录和端口。
	var cfgErr error
	var cfg settings.Settings
	if !*noConfig {
		set := map[string]bool{}
		flag.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if cfg, cfgErr = settings.Load(); cfgErr == nil {
			if !set["dir"] && cfg.Dir != "" {
				*dir = cfg.Dir
			}
			if !set["name"] && cfg.Share != "" {
				*name = cfg.Share
			}
			if !set["addr"] && cfg.Addr != "" {
				*addr = cfg.Addr
			}
			if !set["user"] && cfg.User != "" {
				*user = cfg.User
			}
		}
	}

	// 先抢单实例锁：残留的进程占着 445 时，再开一个窗口只会看到 EADDRINUSE，
	// 说不清是「谁」占着。锁文件里写着 PID，直接能查。
	lock, err := single.Acquire("smbshare")
	if errors.Is(err, single.ErrAlreadyRunning) {
		fmt.Fprintln(os.Stderr, "smbshare：", err)
		fmt.Fprintln(os.Stderr, "关掉那个窗口，或按上面的 PID kill 掉它，再重开本程序。")
		os.Exit(1)
	}
	if err != nil {
		// 锁坏了不该挡住正事：记一笔，照常跑。
		fmt.Fprintln(os.Stderr, "smbshare：单实例锁不可用，继续运行：", err)
	} else {
		defer lock.Release()
	}

	if cfgErr != nil {
		fmt.Fprintln(os.Stderr, "配置没读出来，这次用默认值：", cfgErr)
	}

	srv := share.New()
	if err := srv.LogToDefault(); err != nil {
		fmt.Fprintln(os.Stderr, err) // 不留日志不影响共享
	}
	defer func() {
		// 关窗口就停服务：不做「关窗后继续后台共享」。
		srv.Stop()
		// 日志文件要关掉：队列里剩下的行由它自己冲完，不然关窗时最后几行会丢。
		_ = srv.CloseLog()
	}()

	var icon vapp.WindowIcon
	if decoded, err := decodeWindowIcon(appIcon); err != nil {
		fmt.Fprintln(os.Stderr, "窗口图标：", err)
	} else {
		icon = decoded
	}

	// 钥匙串只在真能用的机器上装配：装配了界面才画「记住口令」，
	// 否则画一个点了没反应的开关只会让人怀疑程序坏了。
	makeUI := func() *ui.UI {
		remember := false
		if !*noConfig && cfg.RememberPass != nil {
			remember = *cfg.RememberPass
		}
		return ui.New(srv, ui.Defaults{
			Dir: *dir, Name: *name, Addr: *addr, User: *user,
			Pass: os.Getenv("SMBSHARE_PASS"),
			// 口令是环境变量给的就不读钥匙串：显式的环境优先。
			Remember: remember, Secrets: secret.Open("smbshare"),
		})
	}

	if *capturePath != "" {
		u := makeUI()
		if err := capture(*capturePath, u, icon); err != nil {
			fmt.Fprintln(os.Stderr, "截图失败：", err)
		}
		return
	}

	done := make(chan struct{})
	err = vapp.RunApplication(func(application *vapp.Application) error {
		invalid := new(vapp.Invalidator)
		delivery := application.Delivery()
		u := makeUI()
		u.Post = func(fn func()) {
			if !delivery.Post(fn) {
				fn()
			}
		}
		// 授权后重启：新进程启动时先抢单实例锁，而这条路走的是 os.Exit。
		// 所以放锁只能由这里在拉起新进程之前做。
		u.BeforeRelaunch = func() { _ = lock.Release() }
		if !*noConfig {
			// 只记「真起来过」的那一组：启动失败时存下来，下次双击就又撞同一堵墙。
			u.OnStarted = func(o share.Options, remember bool) {
				err := settings.Save(settings.Settings{
					Dir: o.Dir, Share: o.Share, User: o.User, Addr: o.Addr,
					Writable: !o.ReadOnly, RememberPass: &remember,
				})
				if err != nil {
					fmt.Fprintln(os.Stderr, "记住配置失败：", err)
				}
			}
		}
		theme := ui.AppTheme()
		_, err := desktop.OpenWindow(application, vapp.Config{
			// 高度按「授权提示条出现时」定：提示条 + 两张分节卡片同时在场时，
			// 最小高度也要能把它们排完；参数页套了页面滚动，但一进来就要滚
			// 说明窗口太矮了。日志页的高度全部留给面板。
			Title: "SMB 共享", Width: 800, Height: 760,
			MinWidth: 640, MinHeight: 700,
			Class: appClass, Icon: icon, Invalidator: invalid,
			OnClosed: func() {
				close(done)
				lock.Release()
			},
		}, vui.PageConfig{View: u.View, Theme: &theme})
		if err != nil {
			return err
		}
		// 口令框要回到 UI 线程才填得上，所以等窗口有了再叫它。
		u.RestoreSavedPass()
		go pollStatus(srv, u, delivery, invalid, done)
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

// pollStatus 每半秒看一眼服务状态，只有变了才叫窗口线程重画：没人操作时不空转重绘。
func pollStatus(srv *share.Server, u *ui.UI, delivery *vapp.Delivery, invalid *vapp.Invalidator, done <-chan struct{}) {
	last := keyOf(srv.Status())
	for {
		if !afterOrClosed(done, 500*time.Millisecond) {
			return // 窗口关了，没人看这些了
		}
		now := keyOf(srv.Status())
		if now == last {
			continue
		}
		last = now
		if !delivery.Post(func() {
			if u.Refresh() {
				invalid.Invalidate()
			}
		}) {
			return
		}
	}
}
