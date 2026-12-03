// smbshare：mygo 界面 + servesmb，把一个本地目录通过 SMB2/3 共享出去。
//
// 这个目录是 PxeServer 加 SMB 支持前的原型，刻意做小：配置只有一份
// （见 settings），没有 i18n——那些在主项目里已经有成熟做法。
package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/egoist/mygo"
	mygoUI "github.com/egoist/mygo/ui"

	"github.com/KiLiMe/smbshare-api/settings"
	"github.com/KiLiMe/smbshare-api/share"
	"github.com/KiLiMe/smbshare-ui/secret"
	"github.com/KiLiMe/smbshare-ui/single"
	"github.com/KiLiMe/smbshare-ui/ui"
)

//go:embed appicon.png
var appIcon []byte

// afterOrClosed 等 d 到点，或者在窗口被关掉（done 关闭）时提前返回 false。
// 窗口一关就没必要再往界面里写东西，两个后台协程都靠它收尾。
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

func main() {
	capture := flag.String("capture", "", "把窗口截图写到指定 PNG 后退出")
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
	//
	// 正常退出走 OnClosed（mygo 在 App.Run 里 os.Exit，defer 跑不到），
	// 这里的 defer 只是兜住 App.Run 提前返回错误那一条路（Release 可重复调用）。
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

	// 必须在 mygo.App.Run() 之前：GTK 在 gtk_init 时读 GTK_USE_PORTAL。
	if how := ui.EnablePortalFileChooser(); how != "" {
		fmt.Fprintln(os.Stderr, how)
	}

	if cfgErr != nil {
		fmt.Fprintln(os.Stderr, "配置没读出来，这次用默认值：", cfgErr)
	}

	srv := share.New()
	if err := srv.LogToDefault(); err != nil {
		fmt.Fprintln(os.Stderr, err) // 不留日志不影响共享
	}
	done := make(chan struct{})
	mygo.App.WhenReady(func() {
		// 钥匙串只在真能用的机器上装配：装配了界面才画「记住口令」，
		// 否则画一个点了没反应的开关只会让人怀疑程序坏了。
		keyring := secret.Open("smbshare")
		remember := false
		if !*noConfig && cfg.RememberPass != nil {
			remember = *cfg.RememberPass
		}
		u := ui.New(srv, ui.Defaults{
			Dir: *dir, Name: *name, Addr: *addr, User: *user,
			Pass: os.Getenv("SMBSHARE_PASS"),
			// 口令是环境变量给的就不读钥匙串：显式的环境优先。
			Remember: remember, Secrets: keyring,
		})
		win := mygo.NewWindow(mygo.WindowOptions{
			// 高度按「授权提示条出现时」定：提示条 + 两张分节卡片同时在场时，
			// 最小高度也要能把它们排完；参数页套了页面滚动，但一进来就要滚
			// 说明窗口太矮了。日志页的高度全部留给面板。
			Title: "SMB 共享", Width: 800, Height: 760,
			MinWidth: 640, MinHeight: 700, StateKey: "smbshare",
			Content: mygoUI.View(u.View),
		})
		u.Win = win
		// 口令框要回到 UI 线程才填得上，所以等 Win 有了再叫它。
		u.RestoreSavedPass()
		// 授权后重启：新进程启动时先抢单实例锁，而这条路走的是 os.Exit，OnClosed
		// 不会执行。所以放锁只能由这里在拉起新进程之前做。
		u.BeforeRelaunch = func() { _ = lock.Release() }
		if !*noConfig {
			// 只记「真起来过」的那一组：启动失败时存下来，下次双击就又撞同一堵墙。
			u.OnStarted = func(o share.Options) {
				remember := u.Remember()
				err := settings.Save(settings.Settings{
					Dir: o.Dir, Share: o.Share, User: o.User, Addr: o.Addr,
					Writable: !o.ReadOnly, RememberPass: &remember,
				})
				if err != nil {
					fmt.Fprintln(os.Stderr, "记住配置失败：", err)
				}
			}
		}
		if err := win.SetIcon(appIcon); err != nil {
			fmt.Fprintln(os.Stderr, "窗口图标：", err)
		}
		win.OnClosed(func() {
			close(done)
			// mygo 在 App.Run 里自己 os.Exit，defer 不保证跑到：关窗时主动放锁，
			// 免得锁文件里留着一个已经死掉的 PID 让人误会。
			lock.Release()
		})

		// 服务状态由后台协程改、界面只读：每半秒看一眼，变了才回到 UI 线程重画。
		// 用 RunOnMain + Invalidate 而不是 Update：按 mygo 的文档，轮询这类「很少变」
		// 的状态就该这么写（Update 每次都会整页重建）。
		go func() {
			for {
				if !afterOrClosed(done, 500*time.Millisecond) {
					return // 窗口关了，没人看这些了
				}
				mygo.RunOnMain(func() {
					if u.Refresh() {
						win.Invalidate()
					}
				})
			}
		}()

		if *capture != "" {
			go func() {
				if !afterOrClosed(done, 2*time.Second) {
					return // 窗口先被关了，没什么可截的
				}
				data, err := win.CapturePage()
				if err == nil {
					err = os.WriteFile(*capture, data, 0o644)
				}
				if err != nil {
					fmt.Fprintln(os.Stderr, "截图失败：", err)
				}
				win.Close()
			}()
		}
	})

	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	// 关窗口就停服务：不做「关窗后继续后台共享」。
	srv.Stop()
	// 日志文件要关掉：队列里剩下的行由它自己冲完，不然关窗时最后几行会丢。
	_ = srv.CloseLog()
}
