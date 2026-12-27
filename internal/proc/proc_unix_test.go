//go:build !windows

package proc

import (
	"bufio"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

// When this program is killed, what it started ends as well.
func TestLeavesNothing(t *testing.T) {
	if os.Getenv("PROC_PARENT") != "" {
		p, err := Start(Spec{Command: "/bin/sh", Args: []string{"-c", "sleep 300 & echo $!; trap '' HUP; sleep 300; sleep 300"}, Stdout: os.Stdout})
		if err != nil {
			t.Fatal(err)
		}
		<-p.Done()
		return
	}
	c := exec.Command(os.Args[0], "-test.run", "TestLeavesNothing")
	c.Env = append(os.Environ(), "PROC_PARENT=1")
	out, _ := c.StdoutPipe()
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(out).ReadString('\n')
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || !alive(pid) {
		t.Fatal(line, err)
	}
	time.Sleep(300 * time.Millisecond) // the program that waits for the end starts right after the other
	c.Process.Kill()
	c.Wait()
	for end := time.Now().Add(5 * time.Second); alive(pid); time.Sleep(50 * time.Millisecond) {
		if stat, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output(); strings.HasPrefix(string(stat), "Z") {
			break // ended, and nobody has asked yet
		}
		if time.Now().After(end) {
			t.Fatal("it goes on")
		}
	}
}
