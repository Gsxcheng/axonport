package desktop

import (
	_ "embed"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"hub.local/internal/brand"
)

//go:embed icon.ico
var icon []byte

//go:embed icon-bad.ico
var iconBad []byte // with a red dot

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// OpenPage shows the page in the user's usual browser.
func OpenPage(url string) error { return shell(url) }

// LetFront lets the copy of this program that runs already bring a browser to
// the front. Windows allows that only to the program the user just used.
func LetFront() { allowForeground.Call(^uintptr(0)) }

var allowForeground = windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow")

func shell(target string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

func OpenFolder(dir string) error { return shell(dir) }

// Misplaced is for the Mac, where a downloaded app has to be moved first.
func Misplaced(string) string { return "" }

func LoginStart() (on, can bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false, true
	}
	defer k.Close()
	_, _, err = k.GetStringValue(brand.ID)
	return err == nil, true
}

func SetLoginStart(on bool, command []string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue(brand.ID); err != registry.ErrNotExist {
			return err
		}
		return nil
	}
	for i, c := range command {
		command[i] = syscall.EscapeArg(c)
	}
	return k.SetStringValue(brand.ID, strings.Join(command, " "))
}

// KeepLoginStart points an entry that is there at this copy of the program,
// after the user put a new version in another folder.
func KeepLoginStart(command []string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()
	if _, _, err := k.GetStringValue(brand.ID); err != nil {
		return nil
	}
	return SetLoginStart(true, command)
}

// MoveLoginStart lets this program start at login in place of the earlier
// builds with these names, if one of them did.
func MoveLoginStart(earlier, command []string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err == registry.ErrNotExist {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	found := false
	for _, id := range earlier {
		if _, _, err := k.GetStringValue(id); err != nil {
			continue
		}
		if !found {
			if err := SetLoginStart(true, command); err != nil {
				return err
			}
			found = true
		}
		if err := k.DeleteValue(id); err != nil {
			return err
		}
	}
	return nil
}

func Alert(text string) {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString(brand.Name)
	windows.MessageBox(0, t, c, windows.MB_OK|windows.MB_ICONWARNING|windows.MB_SETFOREGROUND)
}

// Tray shows the icon until quit closes or the user picks the last item.
func Tray(t TrayOptions, quit <-chan struct{}) {
	zh := Chinese()
	pick := func(a, b string) string {
		if zh {
			return a
		}
		return b
	}
	// Without a taskbar there is no place for the icon: early after signing in,
	// or while Windows starts it again. All but the icon works meanwhile.
	t.Ready = sync.OnceFunc(t.Ready)
	for i := 0; !taskbar(); i++ {
		if i == 3 {
			t.Ready()
		}
		select {
		case <-time.After(time.Second):
		case <-quit:
			return
		}
	}
	shown := make(chan struct{})
	go func() {
		select {
		case <-shown:
		case <-time.After(5 * time.Second): // Windows did not take the icon
			t.Ready()
			select {
			case <-shown:
			case <-quit:
				systray.Quit()
			}
		}
	}()
	systray.Run(func() {
		close(shown)
		systray.SetIcon(icon)
		systray.SetTooltip(brand.Name)
		systray.SetOnTapped(t.Open)
		status := systray.AddMenuItem(brand.Name, "")
		status.Disable()
		news := systray.AddMenuItem("", "")
		news.Hide()
		systray.AddSeparator()
		open := systray.AddMenuItem(pick("打开管理页面", "Open the management page"), "")
		on, _ := LoginStart()
		login := systray.AddMenuItemCheckbox(pick("开机自动启动", "Start with Windows"), "", on)
		jobs := systray.AddMenuItem(pick("全部停下：另一台电脑交来的活", "Stop everything that another computer runs here"), "")
		jobs.Hide()
		busy := false
		systray.AddSeparator()
		end := systray.AddMenuItem(pick("退出（所有插件都会停止）", "Quit (stops every plugin)"), "")
		go func() {
			tick := time.NewTicker(1500 * time.Millisecond)
			defer tick.Stop()
			var text, told string
			var bad bool
			for {
				if now, wrong := t.Status(zh); now != text || wrong != bad {
					if wrong != bad {
						systray.SetIcon(map[bool][]byte{false: icon, true: iconBad}[wrong])
					}
					text, bad = now, wrong
					status.SetTitle(text)
					systray.SetTooltip(cut(brand.Name+"\n"+text, 120))
				}
				if now := t.News(zh); now != told {
					if told = now; now == "" {
						news.Hide()
					} else {
						news.SetTitle(now)
						news.Show()
					}
				}
				if now := t.Busy != nil && t.Busy(); now != busy {
					if busy = now; busy {
						jobs.Show()
					} else {
						jobs.Hide()
					}
				}
				if now, _ := LoginStart(); now != on { // changed on the page
					if on = now; on {
						login.Check()
					} else {
						login.Uncheck()
					}
				}
				select {
				case <-tick.C:
				case <-news.ClickedCh:
					t.Open()
				case <-open.ClickedCh:
					t.Open()
				case <-jobs.ClickedCh:
					if t.StopJobs != nil {
						t.StopJobs()
					}
				case <-login.ClickedCh:
					if err := t.SetLoginStart(!on); err != nil {
						Alert(err.Error())
					}
				case <-end.ClickedCh:
					systray.Quit()
					return
				case <-quit:
					systray.Quit()
					return
				}
			}
		}()
		t.Ready()
	}, nil)
}

var findWindow = windows.NewLazySystemDLL("user32.dll").NewProc("FindWindowW")

func taskbar() bool {
	name, _ := windows.UTF16PtrFromString("Shell_TrayWnd")
	w, _, _ := findWindow.Call(uintptr(unsafe.Pointer(name)), 0)
	return w != 0
}

// cut keeps a tooltip within what Windows takes.
func cut(s string, n int) string {
	if u := windows.StringToUTF16(s); len(u) > n {
		return windows.UTF16ToString(u[:n-2]) + "…"
	}
	return s
}

func Wait(quit <-chan struct{}) {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	select {
	case <-sig:
	case <-quit:
	}
}
