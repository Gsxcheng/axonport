package blender

import (
	"os"
	"path/filepath"
	"regexp"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Installed is the Blender that opens .blend files, or else the newest one in
// the places where it usually lies.
func Installed(ok func(string) bool) string {
	for _, p := range registered() {
		if Is(p) && ok(p) {
			return p
		}
	}
	places := []string{}
	for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if root := os.Getenv(v); root != "" {
			places = append(places, root, filepath.Join(root, "Blender Foundation"), filepath.Join(root, "Steam", "steamapps", "common"))
		}
	}
	// Many use the .zip, which registers nothing.
	if home, err := os.UserHomeDir(); err == nil {
		places = append(places, home, filepath.Join(home, "Downloads"), filepath.Join(home, "Desktop"), filepath.Join(home, "Documents"))
	}
	drives, _ := windows.GetLogicalDrives()
	for i := range 26 {
		root := string(rune('A'+i)) + `:\`
		if u, err := windows.UTF16PtrFromString(root); drives>>i&1 == 1 && err == nil && windows.GetDriveType(u) == windows.DRIVE_FIXED {
			places = append(places, root, root+"Program Files", root+`Program Files\Blender Foundation`, root+`SteamLibrary\steamapps\common`)
		}
	}
	return newest(places, ok)
}

var command = regexp.MustCompile(`(?i)"?([a-z]:[^"]*?)blender(-launcher)?\.exe`)

// registered lists the programs that Windows has for .blend files. Blender
// enters itself under a name with its version, such as blender.5.2, and older
// ones as blendfile.
func registered() (out []string) {
	const ext, mine = ".blend", `Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\.blend`
	text := func(root registry.Key, path, name string) string {
		k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
		if err != nil {
			return ""
		}
		defer k.Close()
		v, _, _ := k.GetStringValue(name)
		return v
	}
	names := func(root registry.Key, path string) []string {
		k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
		if err != nil {
			return nil
		}
		defer k.Close()
		l, _ := k.ReadValueNames(-1)
		return l
	}
	ids := []string{text(registry.CURRENT_USER, mine+`\UserChoice`, "ProgId"), text(registry.CLASSES_ROOT, ext, "")}
	ids = append(ids, names(registry.CLASSES_ROOT, ext+`\OpenWithProgids`)...)
	ids = append(ids, names(registry.CURRENT_USER, mine+`\OpenWithProgids`)...)
	for _, id := range append(ids, "blendfile", `Applications\blender-launcher.exe`, `Applications\blender.exe`) {
		if id == "" {
			continue
		}
		if m := command.FindStringSubmatch(text(registry.CLASSES_ROOT, id+`\shell\open\command`, "")); m != nil {
			out = append(out, m[1]+"blender.exe")
		}
	}
	return out
}
