package desktop

import (
	_ "embed"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"hub.local/internal/brand"
)

//go:embed icon.ico
var icon []byte

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// OpenWindow shows the page in a window without tabs, in Edge or Chrome, or in
// the default browser when neither is there.
func OpenWindow(url string) error {
	var names []string
	for _, exe := range []string{"msedge.exe", "chrome.exe"} {
		for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
			k, err := registry.OpenKey(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+exe, registry.QUERY_VALUE)
			if err == nil {
				if p, _, err := k.GetStringValue(""); err == nil {
					names = append(names, strings.Trim(p, `"`))
				}
				k.Close()
			}
		}
	}
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		names = append(names, filepath.Join(os.Getenv(env), `Microsoft\Edge\Application\msedge.exe`))
	}
	for _, p := range names {
		if _, err := os.Stat(p); err == nil {
			if exec.Command(p, "--app="+url, "--window-size=1080,800").Start() == nil {
				return nil
			}
		}
	}
	return shell(url)
}

func shell(target string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

func OpenFolder(dir string) error { return shell(dir) }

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

// Tray shows the icon until quit closes or the user picks 退出.
func Tray(show func(), quit <-chan struct{}) {
	systray.Run(func() {
		systray.SetIcon(icon)
		systray.SetTooltip(brand.Name)
		systray.SetOnTapped(show)
		open := systray.AddMenuItem("打开管理界面", "")
		systray.AddSeparator()
		end := systray.AddMenuItem("退出（所有插件都会停止）", "")
		go func() {
			for {
				select {
				case <-open.ClickedCh:
					show()
				case <-end.ClickedCh:
					systray.Quit()
					return
				case <-quit:
					systray.Quit()
					return
				}
			}
		}()
	}, nil)
}

func Wait(quit <-chan struct{}) {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	select {
	case <-sig:
	case <-quit:
	}
}
