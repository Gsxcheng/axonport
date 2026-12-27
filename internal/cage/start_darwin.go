package cage

// On the Mac a program is held by the system's own sandbox, which every process
// can be started in without an administrator. The rules name the folders of one
// cage. What is not named stays as it is, but for this: no file outside may be
// written, none of the users' own may be read, and nothing outside may be asked
// to do it instead, such as Finder, Terminal or what runs at login.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const Supported = true

const sandbox = "/usr/bin/sandbox-exec"

// The last three rules are for inside, below: no such services exist. They mark
// the programs of this cage and of any, which the system tells about.
const rules = `(version 1)
(allow default)
(deny file-write*)
(allow file-write*
  (literal "/dev/null") (literal "/dev/zero") (literal "/dev/tty") (literal "/dev/ptmx") (literal "/dev/dtracehelper")
  (regex #"^/dev/ttys[0-9]+$") (subpath "/dev/fd"))
(deny file-read-data (subpath "/Users") (subpath "/Volumes") (subpath "/private/var/folders") (subpath "/private/tmp"))
(deny network-outbound (remote unix-socket))
(allow network-outbound (literal "/private/var/run/mDNSResponder") (literal "/private/var/run/syslog"))
(deny appleevent-send)
(deny lsopen)
(deny job-creation)
(deny user-preference-write)
(deny mach-priv-task-port)
(deny signal)
(allow signal (target same-sandbox))
(deny mach-lookup
  (global-name "com.apple.SecurityServer") (global-name "com.apple.securityd") (global-name "com.apple.securityd.xpc")
  (global-name "com.apple.xpc.smd")
  (global-name "` + mark + `any") (global-name (string-append "` + mark + `" (param "ID"))))
`

const mark = "axonport.cage."

// folders are what each cage may use, and lent what it may only read. They are
// named anew before every start.
var folders = struct {
	sync.Mutex
	of, lent map[ID]map[string]bool
}{of: map[ID]map[string]bool{}, lent: map[ID]map[string]bool{}}

// wrap puts the sandbox in front of a command.
func (id ID) wrap(args []string) ([]string, error) {
	folders.Lock()
	dirs, lent := slices.Sorted(maps.Keys(folders.of[id])), slices.Sorted(maps.Keys(folders.lent[id]))
	folders.Unlock()
	if len(dirs) == 0 {
		return nil, errors.New("no folder is open to this cage")
	}
	if !filepath.IsAbs(args[0]) {
		return nil, fmt.Errorf("%s is not a whole path", args[0])
	}
	out := []string{sandbox, "-D", "ID=" + string(id)}
	all := rules
	for i, d := range dirs {
		out = append(out, "-D", fmt.Sprintf("F%d=%s", i, d))
		p := fmt.Sprintf(`(subpath (param "F%d"))`, i)
		all += "(allow file-write* " + p + ")\n(allow file-read* file-read-data " + p + ")\n(allow network-outbound (remote unix-socket " + p + "))\n"
	}
	for i, p := range lent {
		out = append(out, "-D", fmt.Sprintf("R%d=%s", i, p))
		all += fmt.Sprintf("(allow file-read* file-read-data (subpath (param \"R%d\")))\n", i)
	}
	return append(append(out, "-p", all), args...), nil
}

// Enter makes a command of the standard library run in the cage.
func (id ID) Enter(c *exec.Cmd) (func(), error) {
	args, err := id.wrap(append([]string{c.Path}, c.Args[1:]...))
	if err != nil {
		return nil, err
	}
	c.Path, c.Args = args[0], args
	return func() {}, nil
}

func environment(set map[string]string) []string {
	out := slices.DeleteFunc(os.Environ(), func(e string) bool {
		k, _, _ := strings.Cut(e, "=")
		_, ok := set[k]
		return ok
	})
	for _, k := range slices.Sorted(maps.Keys(set)) {
		out = append(out, k+"="+set[k])
	}
	return out
}

func (id ID) command(args []string, dir string, env map[string]string) (*exec.Cmd, error) {
	args, err := id.wrap(args)
	if err != nil {
		return nil, err
	}
	c := exec.Command(args[0], args[1:]...)
	c.Dir, c.Env = dir, environment(env)
	return c, nil
}

// Start runs a program in the cage. It goes on when this program ends, so that
// nobody loses work.
func (id ID) Start(args []string, dir string, env map[string]string) (int, error) {
	c, err := id.command(args, dir, env)
	if err != nil {
		return 0, err
	}
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return 0, err
	}
	go c.Wait()
	return c.Process.Pid, nil
}

// Run runs a program in the cage to its end and returns what it wrote.
func (id ID) Run(args []string, dir string, env map[string]string, most time.Duration) (string, int, error) {
	c, err := id.command(args, dir, env)
	if err != nil {
		return "", 0, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return "", 0, err
	}
	defer r.Close()
	c.Stdout, c.Stderr = w, w
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err = c.Start()
	w.Close()
	if err != nil {
		return "", 0, err
	}
	var b bytes.Buffer
	read, ended := make(chan bool), make(chan error, 1)
	go func() { io.Copy(&b, io.LimitReader(r, 1<<20)); close(read) }()
	go func() { ended <- c.Wait() }()
	defer syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	select {
	case err = <-ended:
	case <-time.After(most):
		return "", 0, errors.New("it took too long")
	}
	syscall.Kill(-c.Process.Pid, syscall.SIGKILL) // whatever it left behind
	<-read
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return b.String(), exit.ExitCode(), nil
	}
	return b.String(), 0, err
}

var sandboxCheck = sync.OnceValue(func() uintptr {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return 0
	}
	f, _ := purego.Dlsym(lib, "sandbox_check")
	return f
})

// denied asks the system whether a process may look up a service.
func denied(pid uint32, service string) bool {
	f := sandboxCheck()
	if f == 0 {
		return false
	}
	const globalName, quietly = 2, 0x40000000
	op, name := append([]byte("mach-lookup"), 0), append([]byte(service), 0)
	r := check(f, uintptr(pid), uintptr(unsafe.Pointer(&op[0])), globalName|quietly, uintptr(unsafe.Pointer(&name[0])))
	return int32(r) == 1
}

// inside says whether a process is in a cage: this one, or any when id is
// empty. Programs in a sandbox of someone else may not look up the third name
// either, and those in ours may.
func inside(pid uint32, id ID) bool {
	what := string(id)
	if what == "" {
		what = "any"
	}
	return denied(pid, mark+what) && !denied(pid, mark+"nobody")
}

// Guard has nothing to do here: the rules let no program in a cage end this one.
func Guard() error { return nil }

// Shut has nothing to do here: the rules keep the user's own folders closed,
// whatever their rights say.
func Shut(string, bool, []string) error { return ErrUnsupported }
func Unshut(string) error               { return ErrUnsupported }
func Rights(string) string              { return "" }
