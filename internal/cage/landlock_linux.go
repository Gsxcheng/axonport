package cage

// On Linux a program is held by Landlock, which the kernel has had since 5.13
// and which any process can put itself under, without an administrator. A
// copy of this program starts first, puts itself under the rules and then
// becomes the program; see Step. The rules allow reading the system, but not
// the users' homes, the shared temporary folders or the runtime folders of the
// users, where their sessions keep their sockets. Writing is allowed only in
// the folders of the cage. As on the other systems, the network is not held.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const Supported = false // for plugins: they are not held on Linux yet; jobs are, see Usable

// LandlockFlag starts the step in between, see Inside.
const LandlockFlag = "--axonport-landlock"

var folders = struct {
	sync.Mutex
	of, lent map[ID]map[string]bool
}{of: map[ID]map[string]bool{}, lent: map[ID]map[string]bool{}}

const (
	fsExecute    = 1 << 0
	fsWriteFile  = 1 << 1
	fsReadFile   = 1 << 2
	fsReadDir    = 1 << 3
	fsRemoveDir  = 1 << 4
	fsRemoveFile = 1 << 5
	fsMakeChar   = 1 << 6
	fsMakeDir    = 1 << 7
	fsMakeReg    = 1 << 8
	fsMakeSock   = 1 << 9
	fsMakeFifo   = 1 << 10
	fsMakeBlock  = 1 << 11
	fsMakeSym    = 1 << 12
	fsRefer      = 1 << 13
	fsTruncate   = 1 << 14
	fsIoctlDev   = 1 << 15
)

func abi() int {
	n, _, e := syscall.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, 1) // LANDLOCK_CREATE_RULESET_VERSION
	if e != 0 {
		return 0
	}
	return int(n)
}

// Usable says whether jobs can be held here.
func Usable() error {
	if abi() < 1 {
		return errors.New("this Linux has no Landlock (it needs kernel 5.13 or newer, with Landlock switched on)")
	}
	return nil
}

func handled(v int) uint64 {
	all := uint64(1<<13 - 1)
	if v >= 2 {
		all |= fsRefer
	}
	if v >= 3 {
		all |= fsTruncate
	}
	if v >= 5 {
		all |= fsIoctlDev
	}
	return all
}

// Rules is what the step in between puts itself under.
type Rules struct {
	Write []string `json:"write"`
	Read  []string `json:"read"`
}

func canonical(dir string) (string, error) {
	d, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if d, err = filepath.EvalSymlinks(d); err != nil {
		return "", err
	}
	if i, err := os.Stat(d); err != nil || !i.IsDir() {
		return "", fmt.Errorf("%s is not a folder", dir)
	}
	if d == "/" {
		return "", errors.New("the whole disk cannot be a folder of a cage")
	}
	return d, nil
}

func Fits(dir string) error {
	_, err := canonical(dir)
	return err
}

func (id ID) Open(dir string) ([]string, error) {
	d, err := canonical(dir)
	if err != nil {
		return nil, err
	}
	folders.Lock()
	defer folders.Unlock()
	if folders.of[id] == nil {
		folders.of[id] = map[string]bool{}
	}
	folders.of[id][d] = true
	return nil, nil
}

func (id ID) Close(dir string) error {
	d, err := canonical(dir)
	if err != nil {
		d = filepath.Clean(dir)
	}
	folders.Lock()
	defer folders.Unlock()
	delete(folders.of[id], d)
	return nil
}

func (id ID) Lend(path string) error {
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	folders.Lock()
	defer folders.Unlock()
	if folders.lent[id] == nil {
		folders.lent[id] = map[string]bool{}
	}
	folders.lent[id][p] = true
	return nil
}

func (ID) Add(string, []string) error   { return nil }
func (ID) Room() (string, error)        { return "", ErrUnsupported }
func (ID) Port(int) (Port, error)       { return Others, ErrUnsupported }
func Caged(remote, local string) bool   { return false }
func Guard() error                      { return nil }
func Shut(string, bool, []string) error { return ErrUnsupported }
func Unshut(string) error               { return ErrUnsupported }
func Rights(string) string              { return "" }
func inside(uint32, ID) bool            { return false }

func own() []string {
	if h, err := os.UserHomeDir(); err == nil {
		return []string{h}
	}
	return nil
}

// closed are the folders at the top of the disk that stay shut, and those one
// lower in the two that are open in part.
var (
	closed   = []string{"home", "root", "mnt", "media", "tmp", "var", "run", "srv", "lost+found", "proc", "dev"}
	closedIn = map[string][]string{"var": {"tmp", "mail", "spool", "lib/sss"}, "run": {"user", "sudo", "screen", "lock"}}
)

func (id ID) rules() (Rules, error) {
	folders.Lock()
	write := slicesOf(folders.of[id])
	read := slicesOf(folders.lent[id])
	folders.Unlock()
	if len(write) == 0 {
		return Rules{}, errors.New("no folder is open to this cage")
	}
	top, _ := os.ReadDir("/")
	for _, e := range top {
		if !slices.Contains(closed, e.Name()) {
			read = append(read, "/"+e.Name())
		}
	}
	for dir, shut := range closedIn {
		l, _ := os.ReadDir("/" + dir)
		for _, e := range l {
			if !slices.Contains(shut, e.Name()) {
				read = append(read, "/"+dir+"/"+e.Name())
			}
		}
	}
	read = append(read, "/proc")
	return Rules{Write: write, Read: read}, nil
}

func slicesOf(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func (id ID) wrap(args []string) ([]string, error) {
	if err := Usable(); err != nil {
		return nil, err
	}
	r, err := id.rules()
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(r)
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return append([]string{exe, LandlockFlag, string(b), "--"}, args...), nil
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

func (id ID) command(args []string, dir string, env map[string]string) (*exec.Cmd, error) {
	c := exec.Command(args[0], args[1:]...)
	if p, err := exec.LookPath(args[0]); err == nil {
		c.Path = p
	}
	c.Dir = dir
	c.Env = os.Environ()
	for k, v := range env {
		c.Env = append(c.Env, k+"="+v)
	}
	if _, err := id.Enter(c); err != nil {
		return nil, err
	}
	return c, nil
}

func (id ID) Start(args []string, dir string, env map[string]string) (int, error) {
	c, err := id.command(args, dir, env)
	if err != nil {
		return 0, err
	}
	if err := c.Start(); err != nil {
		return 0, err
	}
	go c.Wait()
	return c.Process.Pid, nil
}

func (id ID) Run(args []string, dir string, env map[string]string, most time.Duration) (string, int, error) {
	c, err := id.command(args, dir, env)
	if err != nil {
		return "", 0, err
	}
	c.WaitDelay = time.Second
	done := make(chan struct{})
	time.AfterFunc(most, func() {
		select {
		case <-done:
		default:
			if c.Process != nil {
				c.Process.Kill()
			}
		}
	})
	out, err := c.CombinedOutput()
	close(done)
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return string(out), ee.ExitCode(), nil
	}
	return string(out), 0, err
}

type rulesetAttr struct{ fs uint64 }

type pathBeneath struct {
	allowed uint64
	fd      int32
}

// Step is the step in between: when this program was started for it, it
// puts itself under the rules and becomes the program, and does not return.
func Step() {
	if len(os.Args) < 5 || os.Args[1] != LandlockFlag || os.Args[3] != "--" {
		return
	}
	runtime.LockOSThread() // the rules hold for one thread, which then becomes the program
	if err := restrict(os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "axonport: cannot hold the program in its folder: "+err.Error())
		os.Exit(126)
	}
	target := os.Args[4]
	err := syscall.Exec(target, os.Args[4:], os.Environ())
	fmt.Fprintln(os.Stderr, "axonport: "+target+": "+err.Error())
	os.Exit(127)
}

func restrict(spec string) error {
	var r Rules
	if err := json.Unmarshal([]byte(spec), &r); err != nil {
		return err
	}
	v := abi()
	if v < 1 {
		return Usable()
	}
	all := handled(v)
	attr := rulesetAttr{fs: all}
	fd, _, e := syscall.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, uintptr(unsafe.Pointer(&attr)), unsafe.Sizeof(attr), 0)
	if e != 0 {
		return e
	}
	defer syscall.Close(int(fd))
	readDir := uint64(fsExecute | fsReadFile | fsReadDir)
	readFile := uint64(fsExecute | fsReadFile)
	add := func(p string, want uint64) error {
		f, err := os.OpenFile(p, unix.O_PATH|syscall.O_CLOEXEC, 0)
		if err != nil {
			return nil // what is not there needs no rule
		}
		defer f.Close()
		i, err := f.Stat()
		if err != nil {
			return nil
		}
		if !i.IsDir() { // rights that only folders have would be refused
			want &= readFile | fsWriteFile | fsTruncate | fsIoctlDev
		}
		b := pathBeneath{allowed: want & all, fd: int32(f.Fd())}
		if _, _, e := syscall.Syscall6(unix.SYS_LANDLOCK_ADD_RULE, fd, 1, uintptr(unsafe.Pointer(&b)), 0, 0, 0); e != 0 {
			return fmt.Errorf("%s: %w", p, e)
		}
		return nil
	}
	for _, p := range r.Read {
		if err := add(p, readDir); err != nil {
			return err
		}
	}
	// Devices: the system's own rights decide, as without the cage. Graphics
	// cards are among them.
	if err := add("/dev", readDir|fsWriteFile|fsIoctlDev|fsTruncate); err != nil {
		return err
	}
	for _, p := range []string{"/dev/shm", "/dev/pts"} {
		if err := add(p, all); err != nil {
			return err
		}
	}
	for _, p := range r.Write {
		if err := add(p, all); err != nil {
			return err
		}
	}
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return err
	}
	if _, _, e := syscall.Syscall(unix.SYS_LANDLOCK_RESTRICT_SELF, fd, 0, 0); e != 0 {
		return e
	}
	return nil
}

var _ = strings.Cut
