package blender

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Find looks for the Blender that runs now, that opens .blend files, or that
// is installed.
func Find() string {
	for _, p := range running() {
		if Is(p) {
			return p
		}
	}
	command := regexp.MustCompile(`(?i)"?([a-z]:[^"]*?)blender(-launcher)?\.exe`)
	for _, id := range []string{"blendfile", ".blend"} {
		k, err := registry.OpenKey(registry.CLASSES_ROOT, id+`\shell\open\command`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v, _, _ := k.GetStringValue("")
		k.Close()
		if m := command.FindStringSubmatch(v); m != nil && Is(m[1]+"blender.exe") {
			return m[1] + "blender.exe"
		}
	}
	var found []string
	for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if root := os.Getenv(v); root != "" {
			for _, g := range []string{`Blender Foundation\*\blender.exe`, `Steam\steamapps\common\Blender\blender.exe`} {
				l, _ := filepath.Glob(filepath.Join(root, g))
				found = append(found, l...)
			}
		}
	}
	found = slices.DeleteFunc(found, func(p string) bool { return !Is(p) })
	slices.SortFunc(found, func(a, b string) int {
		switch x, y := Version(a), Version(b); {
		case x == y:
			return strings.Compare(a, b)
		case newer(x, y):
			return -1
		}
		return 1
	})
	if len(found) > 0 {
		return found[0]
	}
	return ""
}

func running() (out []string) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	e := windows.ProcessEntry32{}
	e.Size = uint32(unsafe.Sizeof(e))
	for err := windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if !strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), "blender.exe") {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, e.ProcessID)
		if err != nil {
			continue
		}
		b := make([]uint16, 2048)
		n := uint32(len(b))
		if windows.QueryFullProcessImageName(h, 0, &b[0], &n) == nil {
			out = append(out, windows.UTF16ToString(b[:n]))
		}
		windows.CloseHandle(h)
	}
	return out
}
