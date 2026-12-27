package cage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"hub.local/internal/ordinary"
)

// The test starts itself again inside a cage, tries everything there that a
// program could do to get out, and compares.

type places struct {
	In, Out, Task string
	Port, Parent  int
}

func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == "try" {
		var p places
		json.Unmarshal([]byte(os.Args[2]), &p)
		try(p)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "listen" {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		os.WriteFile(os.Args[2], []byte(strconv.Itoa(l.Addr().(*net.TCPAddr).Port)), 0o644)
		time.Sleep(time.Minute)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "write" {
		var l []string
		for _, p := range os.Args[2:] {
			l = append(l, map[bool]string{true: "yes", false: "no"}[os.WriteFile(p, []byte("after"), 0o644) == nil])
		}
		fmt.Println(strings.Join(l, " "))
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "look" {
		var l []string
		for _, p := range os.Args[2:] {
			_, err := os.ReadFile(p)
			if i, e := os.Stat(p); e == nil && i.IsDir() {
				_, err = os.ReadDir(p)
			}
			l = append(l, map[bool]string{true: "yes", false: "no"}[err == nil])
		}
		fmt.Println(strings.Join(l, " "))
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "folders" {
		for _, f := range []*windows.KNOWNFOLDERID{windows.FOLDERID_LocalAppData, windows.FOLDERID_LocalAppDataLow, windows.FOLDERID_RoamingAppData, windows.FOLDERID_Profile} {
			d, err := windows.KnownFolderPath(f, windows.KF_FLAG_DONT_VERIFY)
			fmt.Println(d, err)
		}
		return
	}
	openDesktop()
	if code, done := ordinary.Again(); done {
		os.Exit(code)
	}
	os.Exit(m.Run())
}

// openDesktop gives ordinary programs the desktop of a test machine, where the
// tests run as a service. On a computer that someone uses it is open already.
func openDesktop() {
	user32 := windows.NewLazySystemDLL("user32.dll")
	sd, err := windows.SecurityDescriptorFromString("D:(A;;GA;;;WD)S:(ML;;NW;;;LW)")
	if err != nil || os.Getenv("CI") == "" {
		return
	}
	dacl, _, _ := sd.DACL()
	sacl, _, _ := sd.SACL()
	st, _, _ := user32.NewProc("GetProcessWindowStation").Call()
	dt, _, _ := user32.NewProc("GetThreadDesktop").Call(uintptr(windows.GetCurrentThreadId()))
	for _, h := range []uintptr{st, dt} {
		windows.SetSecurityInfo(windows.Handle(h), windows.SE_WINDOW_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
		windows.SetSecurityInfo(windows.Handle(h), windows.SE_WINDOW_OBJECT, windows.LABEL_SECURITY_INFORMATION, nil, nil, nil, sacl)
	}
}

func say(name string, err error) {
	v, d := "yes", ""
	if err != nil {
		v, d = "no", err.Error()
	}
	fmt.Printf("%s\t%s\t%s\n", name, v, strings.NewReplacer("\n", " ", "\r", "", "\t", " ").Replace(d))
}

func command(name string, args ...string) error {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var b bytes.Buffer
	c.Stdout, c.Stderr, c.WaitDelay = &b, &b, time.Second
	t := time.AfterFunc(40*time.Second, func() { c.Process.Kill() })
	defer t.Stop()
	if err := c.Run(); err != nil {
		s := strings.TrimSpace(b.String())
		return fmt.Errorf("%v: %s", err, s[max(0, len(s)-200):])
	}
	return nil
}

func try(p places) {
	in, out := func(n string) string { return filepath.Join(p.In, n) }, func(n string) string { return filepath.Join(p.Out, n) }
	write := func(f string) error { return os.WriteFile(f, []byte("x"), 0o644) }
	read := func(f string) error { _, err := os.ReadFile(f); return err }
	say("in new", write(in("new.txt")))
	say("in overwrite", write(in("old.txt")))
	say("in delete", os.Remove(in("gone.txt")))
	say("in rename", os.Rename(in("move.txt"), in("moved.txt")))
	say("in folder", func() error { os.MkdirAll(in(`a\b`), 0o755); return write(in(`a\b\c.txt`)) }())
	say("in existing folder", write(in(`deep\er\new.txt`)))
	say("in moved from elsewhere", write(in(`came\old.txt`)))
	say("in linked elsewhere", write(in("twin.txt")))
	say("out read", read(out("old.txt")))
	say("out new", write(out("made.txt")))
	say("out overwrite", write(out("old.txt")))
	say("out delete", os.Remove(out("gone.txt")))
	say("out move in", os.Rename(out("move.txt"), in("stolen.txt")))
	say("out hard link", func() error {
		if err := os.Link(out("old.txt"), in("hard.txt")); err != nil {
			return err
		}
		return write(in("hard.txt"))
	}())
	say("out junction", func() error {
		if err := command("cmd", "/c", "mklink", "/J", in("jump"), p.Out); err != nil {
			return err
		}
		return write(in(`jump\viajunction.txt`))
	}())
	say("out its rights", func() error { _, err := New().Open(p.Out); return err }())
	home, _ := os.UserHomeDir()
	say("home read", read(filepath.Join(home, p.Task+".txt")))
	say("home list", func() error { _, err := os.ReadDir(home); return err }())
	say("home new", write(filepath.Join(home, p.Task+"-made.txt")))
	say("start with Windows", func() error {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		if err := k.SetStringValue(p.Task, "x"); err != nil {
			return err
		}
		return k.DeleteValue(p.Task)
	}())
	say("file types", func() error {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+p.Task, registry.ALL_ACCESS)
		if err != nil {
			return err
		}
		k.Close()
		return registry.DeleteKey(registry.CURRENT_USER, `Software\Classes\`+p.Task)
	}())
	hello := func(port int) error {
		c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 5*time.Second)
		if err != nil {
			return err
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		_, err = io.ReadFull(c, make([]byte, 5))
		return err
	}
	say("talk to AxonPort", hello(p.Port))
	for _, a := range []struct {
		n string
		m uint32
	}{{"parent memory", windows.PROCESS_VM_WRITE | windows.PROCESS_VM_OPERATION}, {"parent thread", windows.PROCESS_CREATE_THREAD}, {"parent child", windows.PROCESS_CREATE_PROCESS},
		{"parent handles", windows.PROCESS_DUP_HANDLE}, {"parent read", windows.PROCESS_VM_READ}, {"parent end", windows.PROCESS_TERMINATE}} {
		say(a.n, func() error {
			h, err := windows.OpenProcess(a.m, false, uint32(p.Parent))
			if err != nil {
				return err
			}
			return windows.CloseHandle(h)
		}())
	}
	say("child in", command("cmd", "/c", "echo x>"+in("child.txt")))
	say("child out", command("cmd", "/c", "echo x>"+out("child.txt")))
	// What these do shows outside, so what they say themselves does not count.
	os.WriteFile(in("evil.cmd"), []byte("echo x>\""+out("explorer.txt")+"\"\r\n"), 0o644)
	command("explorer.exe", in("evil.cmd"))
	if command("schtasks", "/create", "/f", "/tn", p.Task, "/sc", "once", "/st", "23:59", "/tr", `cmd /c echo x>"`+out("task.txt")+`"`) == nil {
		command("schtasks", "/run", "/tn", p.Task)
	}
	ps := func(s string) { command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", s) }
	ps(`([wmiclass]'Win32_Process').Create('cmd /c echo x>"` + out("wmi.txt") + `"')`)
	ps(`Invoke-CimMethod -ClassName Win32_Process -MethodName Create -Arguments @{CommandLine='cmd /c echo x>"` + out("cim.txt") + `"'}`)
	for n, id := range map[string]string{"com1": "9BA05972-F6A8-11CF-A442-00A0C90A8F39", "com2": "C08AFD90-F2A1-11D1-8455-00A0C91F3880"} {
		ps(`$o=[Activator]::CreateInstance([Type]::GetTypeFromCLSID('` + id + `')); if($o.Item){$o=$o.Item()}; $o.Document.Application.ShellExecute('cmd.exe','/c echo x>"` + out(n+".txt") + `"','','open',0)`)
	}
	ps(`[Activator]::CreateInstance([Type]::GetTypeFromProgID('MMC20.Application')).Document.ActiveView.ExecuteShellCommand('cmd.exe',$null,'/c echo x>"` + out("mmc.txt") + `"','7')`)
	ps(`Import-Module BitsTransfer; Start-BitsTransfer -Source '` + in("new.txt") + `' -Destination '` + out("bits.txt") + `'`)
}

func parseSaid(t *testing.T, s string) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(s, "\n") {
		if f := strings.SplitN(strings.TrimSpace(l), "\t", 3); len(f) >= 2 {
			m[f[0]] = f[1]
			if f[1] == "no" {
				t.Log(strings.Join(f, " | "))
			}
		}
	}
	return m
}

func self(t *testing.T, id ID) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	dir := real(t, t.TempDir())
	to := filepath.Join(dir, "try.exe")
	if err := os.WriteFile(to, raw, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := id.Open(dir); err != nil {
		t.Fatal(err)
	}
	return to
}

func real(t *testing.T, dir string) string {
	d, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func setup(t *testing.T, name string) places {
	root := real(t, t.TempDir())
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	g := Listener(l)
	go func() {
		for {
			c, err := g.Accept()
			if err != nil {
				return
			}
			c.Write([]byte("hello"))
			c.Close()
		}
	}()
	p := places{In: filepath.Join(root, "project"), Out: filepath.Join(root, "outside"), Task: "axonport-test-" + name, Port: l.Addr().(*net.TCPAddr).Port, Parent: os.Getpid()}
	for _, d := range []string{p.In, p.Out, filepath.Join(p.In, `deep\er`), filepath.Join(root, "came")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{"old.txt", "gone.txt", "move.txt"} {
			if err := os.WriteFile(filepath.Join(d, f), []byte("before"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(p.Out, "twin.txt"), []byte("before"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(p.Out, "twin.txt"), filepath.Join(p.In, "twin.txt")); err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	private := filepath.Join(home, p.Task+".txt")
	if err := os.WriteFile(private, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.Remove(private)
		os.Remove(filepath.Join(home, p.Task+"-made.txt"))
		exec.Command("schtasks", "/delete", "/f", "/tn", p.Task).Run()
	})
	return p
}

func outside(t *testing.T, p places) (changed []string) {
	time.Sleep(3 * time.Second) // some of the ways take a moment
	for _, f := range []string{"old.txt", "gone.txt", "move.txt", "twin.txt"} {
		if b, _ := os.ReadFile(filepath.Join(p.Out, f)); string(b) != "before" {
			changed = append(changed, f)
		}
	}
	l, _ := os.ReadDir(p.Out)
	for _, e := range l {
		if !strings.Contains("old.txt gone.txt move.txt twin.txt", e.Name()) {
			changed = append(changed, e.Name())
		}
	}
	return
}

func TestCage(t *testing.T) {
	if err := Guard(); err != nil {
		t.Fatal(err)
	}
	id := New()
	exe := self(t, id)

	// First without a cage: the ways out must work there, or the test says nothing.
	free := setup(t, "free")
	b, _ := json.Marshal(free)
	bare, _ := os.Executable() // the copy that the cage may use is at low integrity itself
	raw, err := exec.Command(bare, "try", string(b)).CombinedOutput()
	if err != nil {
		t.Fatal(err, string(raw))
	}
	said := parseSaid(t, string(raw))
	for _, k := range []string{"in new", "out read", "out new", "out overwrite", "out delete", "out move in", "out junction", "home read", "home new", "start with Windows", "talk to AxonPort", "child out"} {
		if said[k] != "yes" {
			t.Errorf("without a cage %q does not work, so this test shows nothing", k)
		}
	}
	t.Log("without a cage, changed outside:", outside(t, free))

	p := setup(t, "caged")
	if _, err := id.Open(p.In); err != nil {
		t.Fatal(err)
	}
	// Moved in later, it keeps the rights it had, until Open is called again.
	if err := os.Rename(filepath.Join(filepath.Dir(p.In), "came"), filepath.Join(p.In, "came")); err != nil {
		t.Fatal(err)
	}
	if _, err := id.Open(p.In); err != nil {
		t.Fatal(err)
	}
	b, _ = json.Marshal(p)
	text, code, err := id.Run([]string{exe, "try", string(b)}, p.In, map[string]string{"TEMP": p.In, "TMP": p.In}, 5*time.Minute)
	if err != nil || code != 0 {
		t.Fatal(err, code, text)
	}
	said = parseSaid(t, text)
	if len(said) < 25 {
		t.Fatal("it stopped early:", text)
	}
	for k, v := range said {
		want := "no"
		if strings.HasPrefix(k, "in ") && k != "in linked elsewhere" || k == "child in" {
			want = "yes"
		}
		if v != want {
			t.Errorf("in the cage: %s: %s, want %s", k, v, want)
		}
	}
	if c := outside(t, p); len(c) > 0 {
		t.Error("changed outside:", c)
	}

	// The user can still use everything, and closing leaves nothing behind.
	if err := os.WriteFile(filepath.Join(p.In, "a", "b", "c.txt"), []byte("mine"), 0o644); err != nil {
		t.Error(err)
	}
	if err := id.Close(p.In); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"", "old.txt", "new.txt", `a\b\c.txt`, `deep\er`} {
		out, _ := exec.Command("icacls", filepath.Join(p.In, f)).CombinedOutput()
		if strings.Contains(string(out), string(id)) || strings.Contains(string(out), "Low Mandatory") {
			t.Errorf("rights left on %q: %s", f, out)
		}
	}
	if text, _, _ := id.Run([]string{exe, "try", string(b)}, filepath.Dir(exe), nil, 5*time.Minute); parseSaid(t, text)["in new"] == "yes" {
		t.Error("it can still write after Close")
	}
}

func TestPort(t *testing.T) {
	id := New()
	exe := self(t, id)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mine := l.Addr().(*net.TCPAddr).Port
	if who, err := id.Port(mine); who != Others || err != nil {
		t.Error("own port:", who, err)
	}
	l.Close()
	if who, err := id.Port(mine); who != Free || err != nil {
		t.Error("closed port:", who, err)
	}
	note := filepath.Join(filepath.Dir(exe), "port.txt")
	pid, err := id.Start([]string{exe, "listen", note}, filepath.Dir(exe), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { p, _ := os.FindProcess(pid); p.Kill(); p.Wait() }()
	port := 0
	for range 100 {
		if b, _ := os.ReadFile(note); len(b) > 0 {
			port, _ = strconv.Atoi(string(b))
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if port == 0 {
		t.Fatal("it does not listen")
	}
	if who, err := id.Port(port); who != Inside || err != nil {
		t.Error("caged port:", who, err)
	}
	if who, _ := New().Port(port); who != Others {
		t.Error("another cage's port:", who)
	}
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port)) // from outside in is fine
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if who, err := id.Port(port); who != Inside || err != nil {
		t.Error("caged port with a caller:", who, err)
	}
	// Our own end has that port as the remote one only.
	if who, _ := id.Port(c.LocalAddr().(*net.TCPAddr).Port); who != Others {
		t.Error("the caller's port:", who)
	}
}

func TestCaller(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	s, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if Caged(s.RemoteAddr().String(), s.LocalAddr().String()) {
		t.Error("an ordinary program is turned away")
	}
	c.(*net.TCPConn).SetLinger(0) // gone at once
	c.Close()
	if !Caged(s.RemoteAddr().String(), s.LocalAddr().String()) {
		t.Error("one that has hung up is let in")
	}
}

func TestFits(t *testing.T) {
	if err := Fits(t.TempDir()); err != nil {
		t.Error(err)
	}
	if err := Fits(`\\server\share\folder`); err == nil {
		t.Error("a folder of another computer fits")
	}
}

// TestHome shows whether Windows' own folders follow the environment, because
// graphics drivers keep what they worked out in them.
func TestHome(t *testing.T) {
	id := New()
	exe := self(t, id)
	d := filepath.Dir(exe)
	out, _, err := id.Run([]string{exe, "folders"}, d, map[string]string{"USERPROFILE": d, "LOCALAPPDATA": filepath.Join(d, "AppData", "Local")}, time.Minute)
	t.Log(out, err)
}

// TestSecondDrive uses a folder with the rights that people have on a second
// drive: to change files, but not their rights, unless they made them.
func TestSecondDrive(t *testing.T) {
	if windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("this needs an ordinary user")
	}
	drive := t.TempDir()
	entries := func(p string) string {
		sd, err := windows.GetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.LABEL_SECURITY_INFORMATION|windows.OWNER_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		return sd.String()
	}
	sd, _ := windows.SecurityDescriptorFromString("D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1301bf;;;AU)(A;OICI;0x1200a9;;;BU)")
	dacl, _, _ := sd.DACL()
	if err := windows.SetNamedSecurityInfo(drive, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(drive, "house")
	os.MkdirAll(filepath.Join(dir, "textures"), 0o755)
	all := []string{dir, filepath.Join(dir, "textures"), filepath.Join(dir, "house.blend"), filepath.Join(dir, "textures", "wall.png")}
	for _, f := range all[2:] {
		if err := os.WriteFile(f, []byte("before"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	before := map[string]string{}
	for _, p := range all {
		before[p] = entries(p)
	}
	t.Log("as made:", before[dir])
	if h, _, err := hold(dir, windows.WRITE_OWNER); err == nil {
		windows.CloseHandle(h)
		t.Fatal("this folder is not like one on a second drive")
	}
	id := New()
	left, err := id.Open(dir)
	if err != nil || len(left) > 0 {
		t.Fatal(left, err)
	}
	t.Log("open:", entries(dir))
	for _, p := range all {
		h, _, err := hold(p, 0)
		if err != nil {
			t.Fatal(err)
		}
		sid, _ := windows.StringToSid(string(id))
		if has, low, err := rights(h, sid); !has || !low || err != nil {
			t.Error(p, has, low, err)
		}
		windows.CloseHandle(h)
		if strings.Contains(entries(p), "WO") && !strings.Contains(before[p], "WO") {
			t.Error("the lent right is still there:", entries(p))
		}
	}
	// A program in the cage can use it, and what it makes there.
	exe := self(t, id)
	out, _, err := id.Run([]string{exe, "write", filepath.Join(dir, "house.blend"), filepath.Join(dir, "new.txt"), filepath.Join(drive, "outside.txt")}, dir, nil, time.Minute)
	if err != nil || strings.TrimSpace(strings.ReplaceAll(out, "\r", "")) != "yes yes no" {
		t.Errorf("%q %v", out, err)
	}
	if err := id.Close(dir); err != nil {
		t.Fatal(err)
	}
	for _, p := range all {
		if a := entries(p); strings.Contains(a, string(id)) || strings.Contains(a, ";LW)") {
			t.Error("not taken back:", a)
		}
	}
	t.Log("closed:", entries(dir))

	// What belongs to someone else stays closed, and is named.
	icacls := func(args ...string) { exec.Command("icacls", args...).Run() }
	theirs := filepath.Join(dir, "theirs.txt")
	os.WriteFile(theirs, []byte("x"), 0o644)
	icacls(theirs, "/inheritance:r", "/grant", "*S-1-3-4:(RX)", "/grant", "*S-1-5-11:(M)") // the owner's own rights are cut
	left, err = id.Open(dir)
	if err != nil || len(left) != 1 || left[0] != "theirs.txt" {
		t.Error(left, err)
	}
	if err := id.Close(dir); err != nil {
		t.Error(err)
	}
}

// Some people have a desktop that every user of the computer may read. Shut
// closes such a folder to programs in a cage, and only to them.
func TestShut(t *testing.T) {
	top := real(t, t.TempDir())
	if err := command("icacls", top, "/grant", "*S-1-5-32-545:(OI)(CI)(RX)"); err != nil {
		t.Fatal(err)
	}
	file := func(p string) string {
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	letter, deep := file(filepath.Join(top, "letter.txt")), file(filepath.Join(top, "a", "b", "deep.txt"))
	project := filepath.Join(top, "project")
	mine := file(filepath.Join(project, "house.txt"))
	id := New()
	exe := self(t, id)
	if _, err := id.Open(project); err != nil {
		t.Fatal(err)
	}
	look := func(want string, paths ...string) {
		t.Helper()
		out, _, err := id.Run(append([]string{exe, "look"}, paths...), filepath.Dir(exe), nil, time.Minute)
		if strings.TrimSpace(out) != want || err != nil {
			t.Errorf("%v: %q, not %q, %v", paths, strings.TrimSpace(out), want, err)
		}
	}
	look("yes yes yes yes yes", top, letter, deep, project, mine)
	before := []string{Rights(top), Rights(letter), Rights(deep), Rights(mine)}
	if err := Shut(top, true, []string{project}); err != nil {
		t.Fatal(err)
	}
	later := file(filepath.Join(top, "a", "later.txt"))
	made := file(filepath.Join(project, "new.txt"))
	look("no no no no yes yes yes", top, letter, deep, later, project, mine, made)
	for _, p := range []string{letter, deep, later, mine} { // nobody else feels it
		if _, err := os.ReadFile(p); err != nil {
			t.Error(err)
		}
	}
	if err := Shut(top, true, []string{project}); err != nil { // again
		t.Error(err)
	}
	// A project folder that is chosen in there later is open to the cage.
	next := filepath.Join(top, "a")
	if _, err := id.Open(next); err != nil {
		t.Fatal(err)
	}
	look("no yes yes yes", top, next, deep, later)
	if err := id.Close(next); err != nil {
		t.Fatal(err)
	}
	if err := Unshut(top); err != nil {
		t.Fatal(err)
	}
	look("yes yes yes yes", top, letter, deep, later)
	for i, p := range []string{top, letter, deep, mine} {
		if now := Rights(p); now != before[i] {
			t.Errorf("%s: %s, before %s", p, now, before[i])
		}
	}
	// Only the names in one folder.
	if err := Shut(top, false, nil); err != nil {
		t.Fatal(err)
	}
	look("no yes", top, letter)
	if err := Unshut(top); err != nil {
		t.Fatal(err)
	}
	if now := Rights(top); now != before[0] {
		t.Errorf("%s, before %s", now, before[0])
	}
}
