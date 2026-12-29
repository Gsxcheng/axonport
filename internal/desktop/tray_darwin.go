package desktop

import (
	_ "embed"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"

	"hub.local/internal/brand"
)

//go:embed icon-mac.png
var iconMac []byte // black on nothing; the menu bar gives it its color

const (
	menuOpen = 1 + iota
	menuLogin
	menuEnd
	menuJobs
)

var tray struct {
	sync.Mutex
	opt  TrayOptions
	end  func()
	quit bool // the user or the system wants it to end
}

func chosen(item int) {
	tray.Lock()
	opt, end := tray.opt, tray.end
	tray.Unlock()
	switch item {
	case menuOpen:
		if opt.Open != nil {
			go opt.Open()
		}
	case menuLogin:
		go func() {
			on, _ := LoginStart()
			if err := opt.SetLoginStart(!on); err != nil {
				Alert(err.Error())
			}
		}()
	case menuJobs:
		if opt.StopJobs != nil {
			go opt.StopJobs()
		}
	case menuEnd:
		if end != nil {
			end()
		}
	}
}

// leaving answers the system when it wants this program to end, for instance
// because the user logs out: it waits until the plugins have ended.
func leaving() uintptr {
	const now, soon = 1, 2
	tray.Lock()
	last := tray.opt.Last
	tray.Unlock()
	if last == nil {
		return now
	}
	go func() {
		last()
		later(func() { send(mac.app, "replyToApplicationShouldTerminate:", true) })
	}()
	return soon
}

// Tray shows the icon in the menu bar until quit closes or the user picks the
// last item.
func Tray(t TrayOptions, quit <-chan struct{}) {
	cocoa()
	zh := Chinese()
	stop := make(chan struct{})
	tray.Lock()
	tray.opt, tray.end = t, sync.OnceFunc(func() { close(stop) })
	tray.Unlock()

	const asWideAsNeeded = -1.0
	bar := send(class("NSStatusBar"), "systemStatusBar")
	icon := send(send(bar, "statusItemWithLength:", asWideAsNeeded), "retain")
	button := send(icon, "button")
	pic := send(send(class("NSImage"), "alloc"), "initWithData:", send(class("NSData"), "dataWithBytes:length:", unsafe.Pointer(&iconMac[0]), len(iconMac)))
	send(pic, "setSize:", size{w: 18, h: 18})
	send(pic, "setTemplate:", true)
	send(button, "setImage:", pic)
	const imageLeft = 2
	send(button, "setImagePosition:", imageLeft)
	send(button, "setToolTip:", text(brand.Name))

	menu := make_("NSMenu")
	send(menu, "setAutoenablesItems:", false)
	add := func(title string, tag int) objc.ID {
		i := send(send(class("NSMenuItem"), "alloc"), "initWithTitle:action:keyEquivalent:", text(title), sel("axonMenu:"), text(""))
		send(i, "setTarget:", mac.delegate)
		send(i, "setTag:", tag)
		send(menu, "addItem:", i)
		return i
	}
	line := func() { send(menu, "addItem:", send(class("NSMenuItem"), "separatorItem")) }
	status := add(brand.Name, 0)
	send(status, "setEnabled:", false)
	news := add("", menuOpen)
	send(news, "setHidden:", true)
	line()
	add(pick("打开管理页面", "Open the management page"), menuOpen)
	login := add(pick("开机自动启动", "Open at login"), menuLogin)
	jobs := add(pick("全部停下：另一台电脑交来的活", "Stop everything that another computer runs here"), menuJobs)
	send(jobs, "setHidden:", true)
	line()
	add(pick("退出（所有插件都会停止）", "Quit (stops every plugin)"), menuEnd)
	send(icon, "setMenu:", menu)

	var told, new_ string
	var wrong, on, busy bool
	look := func() {
		now, bad := t.Status(zh)
		working := t.Busy != nil && t.Busy()
		fresh := t.News(zh)
		starts, _ := LoginStart()
		later(func() {
			if now != told {
				told = now
				send(status, "setTitle:", text(now))
				send(button, "setToolTip:", text(brand.Name+"\n"+now))
			}
			if bad != wrong {
				wrong = bad
				dot := make_("NSAttributedString")
				if bad {
					dot = styled("●", send(class("NSFont"), "systemFontOfSize:", 9.0), light.red)
				}
				send(button, "setAttributedTitle:", dot)
			}
			if fresh != new_ {
				new_ = fresh
				send(news, "setTitle:", text(fresh))
				send(news, "setHidden:", fresh == "")
			}
			if working != busy {
				busy = working
				send(jobs, "setHidden:", !busy)
			}
			if starts != on {
				on = starts
				send(login, "setState:", map[bool]int{true: 1}[on])
			}
		})
	}
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		tick := time.NewTicker(1500 * time.Millisecond)
		defer tick.Stop()
		for {
			look()
			select {
			case <-tick.C:
				continue
			case <-sig:
			case <-stop:
			case <-quit:
			}
			break
		}
		later(func() {
			send(bar, "removeStatusItem:", icon)
			send(mac.app, "stop:", objc.ID(0))
			// It ends after the next event, so there has to be one.
			const own = 15
			send(mac.app, "postEvent:atStart:", send(class("NSEvent"), "otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:",
				own, point{}, uint(0), 0.0, 0, objc.ID(0), int16(0), 0, 0), true)
		})
	}()
	later(t.Ready)
	send(mac.app, "run")
}
