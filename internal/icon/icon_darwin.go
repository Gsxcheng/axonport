package icon

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// apps lists the programs in the folders for them.
func apps(use func([]app)) {
	home, _ := os.UserHomeDir()
	var out []app
	for _, root := range []string{"/Applications", filepath.Join(home, "Applications")} {
		for _, below := range []string{"*.app", "*/*.app"} { // Adobe has a folder for each
			found, _ := filepath.Glob(filepath.Join(root, below))
			for _, f := range found {
				if !strings.Contains(filepath.Dir(f), ".app") {
					out = append(out, app{strings.TrimSuffix(filepath.Base(f), ".app"), func() []byte { return bundle(f) }})
				}
			}
		}
	}
	use(out)
}

func bundle(dir string) []byte {
	b, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleIconFile", "raw", "-o", "-", filepath.Join(dir, "Contents", "Info.plist")).Output()
	name := strings.TrimSpace(string(b))
	if err != nil || name == "" || filepath.Base(name) != name {
		return nil
	}
	if filepath.Ext(name) != ".icns" {
		name += ".icns"
	}
	tmp, err := os.MkdirTemp("", "icon-")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(tmp)
	to := filepath.Join(tmp, "icon.png")
	if exec.Command("/usr/bin/sips", "-s", "format", "png", "-Z", "256", filepath.Join(dir, "Contents", "Resources", name), "--out", to).Run() != nil {
		return nil
	}
	return read(to)
}

// Programs for the terminal have no icon here.
func ofFile(string) []byte { return nil }
