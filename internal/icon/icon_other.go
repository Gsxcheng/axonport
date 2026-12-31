//go:build !windows && !darwin

package icon

import (
	"os"
	"path/filepath"
	"strings"
)

// apps lists what the desktop's menu holds.
func apps(use func([]app)) {
	home, _ := os.UserHomeDir()
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(home, ".local", "share")
	}
	dirs := os.Getenv("XDG_DATA_DIRS")
	if dirs == "" {
		dirs = "/usr/local/share:/usr/share"
	}
	roots := append([]string{data}, filepath.SplitList(dirs)...)
	roots = append(roots, filepath.Join(data, "flatpak", "exports", "share"), "/var/lib/flatpak/exports/share", "/var/lib/snapd/desktop")
	var out []app
	seen := map[string]bool{}
	for _, r := range roots {
		found, _ := filepath.Glob(filepath.Join(r, "applications", "*.desktop"))
		for _, f := range found {
			b := read(f)
			if name, pic := entry(string(b)); name != "" && pic != "" && !seen[f] {
				seen[f] = true
				out = append(out, app{name, func() []byte { return themed(roots, pic) }})
			}
		}
	}
	use(out)
}

func entry(text string) (name, pic string) {
	_, text, _ = strings.Cut(text, "[Desktop Entry]")
	text, _, _ = strings.Cut(text, "\n[")
	for l := range strings.Lines(text) {
		k, v, _ := strings.Cut(strings.TrimSpace(l), "=")
		switch strings.TrimSpace(k) {
		case "Name":
			name = strings.TrimSpace(v)
		case "Icon":
			pic = strings.TrimSpace(v)
		}
	}
	return name, pic
}

func themed(roots []string, pic string) []byte {
	if filepath.IsAbs(pic) {
		return read(pic)
	}
	if filepath.Base(pic) != pic {
		return nil
	}
	for _, s := range []string{"128x128", "256x256", "512x512", "96x96", "64x64", "48x48"} {
		for _, r := range roots {
			if b := read(filepath.Join(r, "icons", "hicolor", s, "apps", pic+".png")); b != nil {
				return b
			}
		}
	}
	return read(filepath.Join("/usr/share/pixmaps", pic+".png"))
}

func ofFile(string) []byte { return nil }
