package hub

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// What differs between the systems that can hold a program in a folder.

const onMac = runtime.GOOS == "darwin"

// holder names who holds it, for people and for the AI.
func holder() string {
	if onMac {
		return "macOS"
	}
	return "Windows"
}

// by picks the text for this system.
func by(windows, mac string) string {
	if onMac {
		return mac
	}
	return windows
}

// crowded lists folders that hold more than one project, or programs: one that
// they are in is too large. Nothing in the closed ones will do either.
func crowded(home string) (crowded, closed []string) {
	in := func(names ...string) (out []string) {
		for _, n := range names {
			out = append(out, filepath.Join(home, n))
		}
		return out
	}
	if onMac {
		closed = append(in("Library"), "/System", "/Library", "/Applications", "/usr", "/opt", "/bin", "/sbin", "/etc")
		return append(append(in("Desktop", "Documents", "Downloads", "Pictures", "Movies", "Music", "Applications"), home), closed...), closed
	}
	for _, v := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramData"} {
		closed = append(closed, os.Getenv(v))
	}
	closed = append(closed, in("AppData")...)
	crowded = append(append(in("Desktop", "Documents", "Downloads", "Pictures", "Videos", "Music"), home), closed...)
	if one := os.Getenv("OneDrive"); one != "" {
		crowded = append(crowded, one)
		for _, n := range []string{"Desktop", "Documents", "Downloads", "Pictures", "Videos", "Music"} {
			crowded = append(crowded, filepath.Join(one, n))
		}
	}
	return crowded, closed
}

// drive says whether a folder is a whole one.
func drive(dir string) bool {
	up := filepath.Dir(dir)
	return up == dir || onMac && (up == "/Volumes" || dir == "/Volumes")
}

// appData is where the user's settings of other programs are.
func appData() string {
	if onMac {
		d, _ := os.UserConfigDir()
		return d
	}
	return os.Getenv("APPDATA")
}

var versioned = regexp.MustCompile(`^v?\d+\.\d+`)

// loan is what has to be readable in a cage so that a program there can be
// used, or nothing where everything can be read. On a Mac many have Node.js in
// their own folders, one folder for each version (nvm, fnm, asdf, mise): then
// it is that folder. For an app it is the app, and else only the file.
func loan(exe string) string {
	if !onMac || !strings.HasPrefix(exe, "/Users/") && !strings.HasPrefix(exe, "/Volumes/") {
		return ""
	}
	return lend(exe)
}

func lend(exe string) string {
	parts := strings.Split(exe, "/")
	for i, p := range parts[:len(parts)-1] {
		if strings.HasSuffix(p, ".app") || versioned.MatchString(p) && slices.ContainsFunc(parts[i+1:], func(s string) bool { return s == "bin" || s == "lib" }) {
			return strings.Join(parts[:i+1], "/")
		}
	}
	return exe
}

// moved is the environment that gives a program in a cage a home and a folder
// for temporary files of its own.
func moved(home, tmp string) map[string]string {
	if onMac {
		return map[string]string{"TMPDIR": strings.TrimSuffix(tmp, "/") + "/", "HOME": home}
	}
	return map[string]string{"TEMP": tmp, "TMP": tmp, "HOME": home, "USERPROFILE": home,
		"LOCALAPPDATA": filepath.Join(home, "AppData", "Local"), "APPDATA": filepath.Join(home, "AppData", "Roaming")}
}
