package main

import (
	"archive/zip"
	_ "embed"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"hub.local/internal/brand"
	"hub.local/internal/update"
)

//go:embed icon.icns
var icns []byte

// The two sentences about folders show up when a plugin wants to use one of
// them for the first time.
const info = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key>
	<string>io.github.gsxcheng.%[1]s</string>
	<key>CFBundleName</key>
	<string>%[2]s</string>
	<key>CFBundleExecutable</key>
	<string>%[1]s</string>
	<key>CFBundleIconFile</key>
	<string>icon</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>CFBundleShortVersionString</key>
	<string>%[3]s</string>
	<key>CFBundleVersion</key>
	<string>%[3]s</string>
	<key>CFBundleDevelopmentRegion</key>
	<string>en</string>
	<key>CFBundleLocalizations</key>
	<array>
		<string>en</string>
		<string>zh-Hans</string>
	</array>
	<key>LSMinimumSystemVersion</key>
	<string>13.0</string>
	<key>LSUIElement</key>
	<true/>
	<key>NSHighResolutionCapable</key>
	<true/>
	<key>NSHumanReadableCopyright</key>
	<string>© 2026 AxonPort contributors. MIT License.</string>
%[4]s</dict>
</plist>
`

// asks are the reasons that the system shows when it asks the user.
var asks = [][3]string{
	{"NSDesktopFolderUsageDescription", "For a shortcut that you asked for, or a plugin that you turned on.", "要放你点的快捷方式，或者你打开的一个插件要用那里的文件。"},
	{"NSDocumentsFolderUsageDescription", "A plugin that you turned on wants to use files there.", "你打开的一个插件要用那里的文件。"},
	{"NSDownloadsFolderUsageDescription", "A plugin that you turned on wants to use files there.", "你打开的一个插件要用那里的文件。"},
	{"NSRemovableVolumesUsageDescription", "A plugin that you turned on wants to use files there.", "你打开的一个插件要用那里的文件。"},
	{"NSNetworkVolumesUsageDescription", "A plugin that you turned on wants to use files there.", "你打开的一个插件要用那里的文件。"},
	{"NSAppleEventsUsageDescription", "A plugin that you turned on wants to control that app.", "你打开的一个插件要操作那个软件。"},
}

func run(name string, args ...string) error {
	c := exec.Command(name, args...)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	return c.Run()
}

// app builds AxonPort.app for both kinds of Mac, seals it, and puts it in a zip.
// The seal names nobody: that takes a paid account with Apple. Without one, the
// system would call a downloaded app damaged and not even offer to open it.
func app(out, version string) error {
	tmp, err := os.MkdirTemp("", "app")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	app := filepath.Join(tmp, brand.Name+".app")
	in := filepath.Join(app, "Contents")
	for _, d := range []string{"MacOS", "Resources/en.lproj", "Resources/zh-Hans.lproj"} {
		if err := os.MkdirAll(filepath.Join(in, d), 0o755); err != nil {
			return err
		}
	}
	var each []string
	for _, arch := range []string{"arm64", "amd64"} {
		one := filepath.Join(tmp, arch)
		c := exec.Command("go", "build", "-buildvcs=false", "-trimpath", "-ldflags", "-s -w", "-o", one, ".")
		c.Env = append(os.Environ(), "GOOS=darwin", "GOARCH="+arch, "CGO_ENABLED=0")
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if err := c.Run(); err != nil {
			return err
		}
		each = append(each, one)
	}
	if err := run("lipo", append(each, "-create", "-output", filepath.Join(in, "MacOS", brand.ID))...); err != nil {
		return err
	}
	var plist, en, zh strings.Builder
	for _, a := range asks {
		fmt.Fprintf(&plist, "\t<key>%s</key>\n\t<string>%s</string>\n", a[0], a[1])
		fmt.Fprintf(&en, "%s = \"%s\";\n", a[0], a[1])
		fmt.Fprintf(&zh, "%s = \"%s\";\n", a[0], a[2])
	}
	files := map[string][]byte{
		"Info.plist":                                fmt.Appendf(nil, info, brand.ID, brand.Name, version, plist.String()),
		"Resources/icon.icns":                       icns,
		"Resources/en.lproj/InfoPlist.strings":      []byte(en.String()),
		"Resources/zh-Hans.lproj/InfoPlist.strings": []byte(zh.String()),
	}
	for name, from := range map[string]string{"LICENSE.txt": "LICENSE", "NOTICE.txt": "NOTICE", "THIRD-PARTY LICENSES.txt": "web/third-party.txt"} {
		if files["Resources/"+name], err = os.ReadFile(from); err != nil {
			return err
		}
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(in, name), b, 0o644); err != nil {
			return err
		}
	}
	if err := run("codesign", "--force", "--sign", "-", app); err != nil {
		return err
	}
	if err := run("codesign", "--verify", "--strict", "--verbose=2", app); err != nil {
		return err
	}
	f, err := os.Create(filepath.Join(out, update.MacFile))
	if err != nil {
		return err
	}
	z := zip.NewWriter(f)
	err = filepath.WalkDir(app, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(tmp, p)
		h := &zip.FileHeader{Name: filepath.ToSlash(rel), Method: zip.Deflate, Modified: time.Now().UTC()}
		if d.IsDir() {
			h.Name += "/"
			h.SetMode(0o755 | fs.ModeDir)
			_, err := z.CreateHeader(h)
			return err
		}
		i, err := d.Info()
		if err != nil {
			return err
		}
		h.SetMode(i.Mode().Perm())
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		w, err := z.CreateHeader(h)
		if err == nil {
			_, err = w.Write(b)
		}
		return err
	})
	if err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	return f.Close()
}
