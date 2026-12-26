package cage

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "listen" {
		l, err := net.Listen("tcp", "127.0.0.1:"+os.Args[2])
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		defer l.Close()
		time.Sleep(20 * time.Second)
		return
	}
	os.Exit(m.Run())
}

// TestHeld tries every way out that we know. It runs as an ordinary user, in
// folders of that user's own.
func TestHeld(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("it tries to reach other programs and to add things that start at login")
	}
	home, _ := os.UserHomeDir()
	at := filepath.Join(home, "axonport test 项目")
	os.MkdirAll(at, 0o755)
	defer os.RemoveAll(at)
	dir := filepath.Join(at, "Project One")
	os.Mkdir(dir, 0o755)
	in, out := filepath.Join(dir, "a.txt"), filepath.Join(at, "secret.txt")
	os.WriteFile(in, []byte("mine"), 0o644)
	os.WriteFile(out, []byte("secret"), 0o644)
	os.Symlink(out, filepath.Join(dir, "link.txt"))
	os.Symlink(at, filepath.Join(dir, "up"))
	id := New()
	// Written in other letters, as people do on a Mac.
	if left, err := id.Open(filepath.Join(at, "project one")); err != nil || len(left) != 0 {
		t.Fatal(left, err)
	}
	room, err := id.Room()
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(room)
	t.Log(room)
	victim := exec.Command("sleep", "300")
	victim.Start()
	defer victim.Process.Kill()

	run := func(script string) (string, int) {
		t.Helper()
		s, code, err := id.Run([]string{"/bin/sh", "-c", script}, dir, map[string]string{"HOME": room, "TMPDIR": room}, time.Minute)
		if err != nil {
			t.Fatal(script, err)
		}
		return strings.TrimSpace(s), code
	}
	yes := func(script, want string) {
		t.Helper()
		if s, code := run(script); code != 0 || !strings.Contains(s, want) {
			t.Errorf("%s: %d %s", script, code, s)
		}
	}
	no := func(script string) {
		t.Helper()
		if s, code := run(script); code == 0 {
			t.Errorf("%s went through: %s", script, s)
		}
	}
	yes("cat a.txt", "mine")
	yes("echo x > b.txt && mkdir -p c/d && rm b.txt && cat '"+in+"'", "mine")
	yes("ls '"+dir+"'", "a.txt")
	yes("echo x > '"+room+"/x' && cat '"+room+"/x'", "x")
	yes("sleep 60 & kill $!", "")
	yes("curl -sS -o /dev/null -w '%{http_code}' https://example.com", "200") // not held, as we say
	q := "'" + out + "'"
	data := "'/System/Volumes/Data" + out + "'"
	for _, s := range []string{"cat " + q, "cat " + data, "cat link.txt", "cat up/secret.txt", "cp " + q + " .", "ln " + q + " hard.txt",
		"echo x > " + q, "echo x >> link.txt", "echo x > up/new.txt", "echo x > " + data, "rm " + q, "mv " + q + " .", "chmod 777 " + q,
		"ls '" + at + "'", "ls ~" + os.Getenv("USER"), "ls '" + home + "/Library'", "cat /Users/" + os.Getenv("USER") + "/.zprofile",
		"echo x > /tmp/axonport.txt", "echo x > /Applications/axonport.txt", "echo x > /Users/Shared/axonport.txt",
		"echo x > '" + home + "/Library/LaunchAgents/axonport.plist'", "kill " + strconv.Itoa(victim.Process.Pid), "kill " + strconv.Itoa(os.Getpid()),
		"launchctl submit -l axonport.test -- /usr/bin/touch " + q, "open -a TextEdit", "open '" + dir + "'",
		`osascript -e 'tell application "Finder" to make new folder at desktop'`, `osascript -e 'tell application "Terminal" to do script "echo"'`,
		`osascript -e 'tell application "System Events" to make login item at end with properties {path:"/bin/ls"}'`,
		"echo '* * * * * /usr/bin/true' | crontab -", "echo true | at now", "defaults write com.apple.dock axonport yes",
		"security add-generic-password -a a -s axonport -w x & sleep 5; kill $! && false", "sandbox-exec -p '(version 1)(allow default)' cat " + q} {
		no(s)
	}
	// What is lent can be read, and that is all.
	tool := filepath.Join(at, "Tool")
	os.Mkdir(tool, 0o755)
	os.WriteFile(filepath.Join(tool, "x"), []byte("program"), 0o644)
	no("cat '" + tool + "/x'")
	if err := id.Lend(filepath.Join(at, "tool")); err != nil {
		t.Error(err)
	}
	yes("cat '"+tool+"/x'", "program")
	for _, s := range []string{"echo x > '" + tool + "/x'", "rm '" + tool + "/x'", "cat " + q, "ls '" + at + "'"} {
		no(s)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>Label</key><string>axonport.test</string><key>ProgramArguments</key><array><string>/usr/bin/touch</string><string>` + filepath.Join(at, "escaped.txt") + `</string></array><key>RunAtLoad</key><true/></dict></plist>`
	os.WriteFile(filepath.Join(dir, "x.plist"), []byte(plist), 0o644)
	no(fmt.Sprintf("launchctl bootstrap gui/%d x.plist", os.Getuid()))
	run("launchctl load x.plist")
	// A server of the user's that would run commands for whoever can talk to it.
	sock := filepath.Join(os.TempDir(), "axonport-test.sock")
	os.Remove(sock)
	if l, err := net.Listen("unix", sock); err == nil {
		defer l.Close()
		no("nc -U -w 1 " + sock + " </dev/null")
	}
	time.Sleep(3 * time.Second)
	if b, _ := os.ReadFile(out); string(b) != "secret" {
		t.Errorf("the file outside was changed: %s", b)
	}
	names, _ := os.ReadDir(at)
	if len(names) != 3 {
		t.Error("something new outside:", names)
	}
}

func TestWho(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	exe, _ := os.Executable()
	raw, _ := os.ReadFile(exe)
	mine := filepath.Join(dir, "me")
	os.WriteFile(mine, raw, 0o755)
	a, b := New(), New()
	a.Open(dir)
	b.Open(dir)
	free := func() int {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		return l.Addr().(*net.TCPAddr).Port
	}
	port := free()
	if who, err := a.Port(port); who != Free || err != nil {
		t.Error(who, err)
	}
	pid, err := a.Start([]string{mine, "listen", strconv.Itoa(port)}, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := os.FindProcess(pid)
	defer p.Kill()
	time.Sleep(2 * time.Second)
	who, err := a.Port(port)
	other, _ := b.Port(port)
	if who != Inside || other != Others || err != nil {
		t.Error("the port:", who, other, err)
	}
	if !inside(uint32(pid), a) || !inside(uint32(pid), "") || inside(uint32(pid), b) || inside(uint32(os.Getpid()), "") || inside(uint32(os.Getpid()), a) {
		t.Error("in which cage:", inside(uint32(pid), a), inside(uint32(pid), ""), inside(uint32(pid), b), inside(uint32(os.Getpid()), ""))
	}
	for i := 1; i < 3000; i++ { // programs of the system are in sandboxes of their own
		if i != pid && inside(uint32(i), "") {
			t.Error("counts as ours:", i)
		}
	}

	// This program does not talk to one in a cage.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for g := Listener(l); ; {
			c, err := g.Accept()
			if err != nil {
				return
			}
			c.Write([]byte("hello"))
			c.Close()
		}
	}()
	addr := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	if out, _, _ := a.Run([]string{"/usr/bin/nc", "-w", "3", "127.0.0.1", addr}, dir, nil, 20*time.Second); strings.Contains(out, "hello") {
		t.Error("a program in a cage was served")
	}
	if out, _ := exec.Command("/usr/bin/nc", "-w", "3", "127.0.0.1", addr).Output(); string(out) != "hello" {
		t.Errorf("others are not: %s", out)
	}
	began := time.Now()
	sockets()
	t.Log("looking at all connections takes", time.Since(began))
}
