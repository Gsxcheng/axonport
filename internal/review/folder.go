package review

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var (
	runnable = set(`exe com bat cmd ps1 psm1 psd1 vb vbs vbe js jse ws wsf wsh hta msi msp mst scr pif cpl lnk url reg dll ocx
		sys drv inf jar py pyw pyc pyd pyz so dylib sh command app desktop scf library-ms appref-ms gadget chm xll
		bash zsh tool terminal scpt scptd applescript workflow action pkg mpkg prefpane saver mobileconfig fileloc inetloc webloc`)
	device    = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com\d|lpt\d|conin\$|conout\$)(\..*)?$`)
	shortName = regexp.MustCompile(`~\d`)
)

// clean gives one spelling to an absolute path, or "" when it is not plain
// enough to say where it leads.
func clean(p string, windows bool) string {
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return ""
		}
	}
	if windows {
		p = strings.ReplaceAll(p, `\`, "/")
		if len(p) < 3 || p[1] != ':' || p[2] != '/' || !(p[0]|32 >= 'a' && p[0]|32 <= 'z') || strings.ContainsAny(p[2:], `:*?"<>|`) {
			return ""
		}
		p = strings.ToLower(p)
	} else if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") {
		return ""
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." || windows && part != "." && (strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") || device.MatchString(part) || shortName.MatchString(part)) {
			return ""
		}
	}
	return path.Clean(p)
}

func under(p, dir string) bool { return strings.HasPrefix(p+"/", strings.TrimSuffix(dir, "/")+"/") }

// State says what is at a place where a script wants to write.
type State int

const (
	Free    State = iota // nothing, or something that came from a call allowed here
	Taken                // a file of the user's
	Runs                 // the file would be one that the system runs
	Strange              // a place that is not for ordinary files, or that cannot be told
)

// Spot is a place and the folder that it is in.
type Spot struct {
	State State
	Dir   string
	Own   bool // there is a file, and it came from a call allowed here
}

// Disk answers what is where.
type Disk struct {
	Avoid   []string // folders that nothing may be allowed for good in, or around
	Program string   // a file whose folder is the same
	Made    func(key string) bool
	Windows bool // read paths the Windows way, also elsewhere
}

func (d Disk) win() bool { return d.Windows || runtime.GOOS == "windows" }

func (d Disk) made(key string) bool { return d.Made != nil && d.Made(key) }

// plain says whether things may be allowed for good in a folder.
func (d Disk) plain(c string) bool {
	if !strings.Contains(strings.Trim(c, "/"), "/") || strings.Contains(c, "/.") { // a drive, right below /, or hidden
		return false
	}
	home, _ := os.UserHomeDir()
	c = strings.ToLower(c) // a Mac takes upper and lower case for the same as well
	list := append([]string{}, d.Avoid...)
	for _, v := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramData", "APPDATA", "LOCALAPPDATA"} {
		list = append(list, os.Getenv(v))
	}
	if d.win() {
		list = append(list, "C:/Windows", "C:/Program Files", "C:/Program Files (x86)", "C:/ProgramData")
	} else {
		list = append(list, "/etc", "/usr", "/bin", "/sbin", "/lib", "/boot", "/dev", "/proc", "/sys", "/opt", "/private/etc", "/Library", "/System", "/Applications", home+"/Library", home+"/Applications")
	}
	for _, a := range list {
		if a = strings.ToLower(clean(a, d.win())); a != "" && a != "/" && (under(c, a) || under(a, c)) {
			return false
		}
	}
	for _, a := range []string{home, d.Program} {
		if a = strings.ToLower(clean(a, d.win())); a != "" && under(a, c) {
			return false
		}
	}
	return true
}

// Dir gives the folder that a path is in, spelled as in the path, or "" when
// nothing may be allowed for good there.
func (d Disk) Dir(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return d.folder(p[:i])
	}
	return ""
}

func (d Disk) folder(p string) string {
	c := clean(p, d.win())
	if c == "" || !d.plain(c) || d.linked(c) || d.linked(path.Clean(strings.ReplaceAll(p, `\`, "/"))) {
		return ""
	}
	p = path.Clean(strings.ReplaceAll(p, `\`, "/"))
	if d.win() {
		p = strings.ReplaceAll(p, "/", `\`)
	}
	return p
}

// linked says whether a link is on the way, which could lead anywhere.
func (d Disk) linked(c string) bool {
	at, rest, _ := strings.Cut(c, "/")
	for _, part := range strings.Split(rest, "/") {
		at += "/" + part
		i, err := os.Lstat(filepath.FromSlash(at))
		if errors.Is(err, os.ErrNotExist) {
			return false
		}
		if err != nil || i.Mode()&(os.ModeSymlink|os.ModeIrregular|os.ModeDevice|os.ModeNamedPipe|os.ModeSocket) != 0 {
			return true
		}
	}
	return false
}

// Look says what is at a place. p is the path, or with more only its beginning,
// then end is how it ends and name one whole name that it may have. folder says that the path itself is
// a folder to be made.
func (d Disk) Look(p, name, end string, more, folder bool) Spot {
	c := clean(name, d.win())
	if c == "" || clean(p, d.win()) == "" {
		return Spot{State: Strange}
	}
	dir := d.Dir(p)
	if folder {
		dir = d.folder(p)
	}
	switch {
	case dir == "" || !more && (d.linked(c) || d.linked(path.Clean(strings.ReplaceAll(name, `\`, "/")))):
		return Spot{State: Strange}
	case folder:
	case runnable[strings.TrimPrefix(strings.ToLower(path.Ext(c)), ".")]:
		return Spot{State: Runs, Dir: dir}
	case !more:
		// Windows usually takes upper and lower case for the same, but not in
		// every folder, so look under the name as it was written too.
		i, err := os.Lstat(filepath.FromSlash(c))
		if err != nil {
			i, err = os.Lstat(filepath.FromSlash(strings.ReplaceAll(name, `\`, "/")))
		}
		if err == nil && !i.IsDir() {
			if d.made(c) {
				return Spot{Dir: dir, Own: true}
			}
			return Spot{State: Taken, Dir: dir}
		}
	default:
		for _, k := range d.Matching(p, end) {
			if !d.made(k) {
				return Spot{State: Taken, Dir: dir}
			}
		}
	}
	return Spot{Dir: dir}
}

// Matching lists the files whose path begins with p and ends with end, by
// their keys.
func (d Disk) Matching(p, end string) (keys []string) {
	i := strings.LastIndexAny(p, `/\`)
	if i < 0 {
		return nil
	}
	dir, begin := clean(p[:i], d.win()), p[i+1:]
	if dir == "" {
		return nil
	}
	list, _ := os.ReadDir(filepath.FromSlash(dir))
	for _, f := range list {
		n := f.Name()
		if d.win() {
			n, begin, end = strings.ToLower(n), strings.ToLower(begin), strings.ToLower(end)
		}
		if !f.IsDir() && strings.HasPrefix(n, begin) && strings.HasSuffix(n, end) {
			keys = append(keys, dir+"/"+n)
		}
	}
	return keys
}

// Key is one spelling for a path, to remember it by.
func Key(p string) string { return clean(p, runtime.GOOS == "windows" || len(p) > 1 && p[1] == ':') }
