package desktop

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Shortcut puts one on the user's desktop, in place of an earlier one of that
// name: a small app that does nothing but open ours with these arguments. icon
// is a program whose icon it shows.
func Shortcut(name, exe, args, icon string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return saveShortcut(filepath.Join(home, "Desktop", name+".app"), exe, args, icon)
}

const shortcutInfo = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key>
	<string>` + agent + `.shortcut</string>
	<key>CFBundleExecutable</key>
	<string>open</string>
	<key>CFBundleIconFile</key>
	<string>icon</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>LSUIElement</key>
	<true/>
</dict>
</plist>
`

func saveShortcut(to, exe, args, icon string) error {
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if filepath.Ext(app) != ".app" {
		return errors.New("this copy of the program is not in an app")
	}
	made, err := os.MkdirTemp(filepath.Dir(to), ".shortcut-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(made)
	in := filepath.Join(made, "Contents")
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	// "-n" because one that is open already would not get the arguments. The
	// second one hands them over and ends.
	script := "#!/bin/sh\nexec /usr/bin/open -n " + quote(app) + " --args " + quote(args) + "\n"
	if err := errors.Join(os.MkdirAll(filepath.Join(in, "MacOS"), 0o755), os.MkdirAll(filepath.Join(in, "Resources"), 0o755),
		os.WriteFile(filepath.Join(in, "MacOS", "open"), []byte(script), 0o755), os.WriteFile(filepath.Join(in, "Info.plist"), []byte(shortcutInfo), 0o644)); err != nil {
		return err
	}
	if f := iconOf(icon); f != "" { // without it, it looks plain and works as well
		if b, err := os.ReadFile(f); err == nil {
			os.WriteFile(filepath.Join(in, "Resources", "icon.icns"), b, 0o644)
		}
	}
	os.Chmod(made, 0o755)
	if _, err := os.Lstat(to); err == nil {
		if _, err := os.Stat(filepath.Join(to, "Contents", "MacOS", "open")); err != nil {
			return errors.New("something else has this name already: " + to)
		}
		if err := os.RemoveAll(to); err != nil {
			return err
		}
	}
	return os.Rename(made, to)
}

// iconOf finds the file with the icon of an app that a program is in.
func iconOf(exe string) string {
	in := filepath.Dir(filepath.Dir(exe))
	b, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleIconFile", "raw", "-o", "-", filepath.Join(in, "Info.plist")).Output()
	n := strings.TrimSpace(string(b))
	if err != nil || n == "" || strings.Contains(n, "/") {
		return ""
	}
	if filepath.Ext(n) == "" {
		n += ".icns"
	}
	return filepath.Join(in, "Resources", n)
}
