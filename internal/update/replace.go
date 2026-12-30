package update

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"hub.local/internal/plugin"
)

// How one version hands over to the next:
//
//  1. While it runs, the new one is started with TryFlag, which only reads the
//     settings and says its version. One that Windows blocks ends here.
//  2. The old one stops its plugins, gives up its ports, moves its file aside,
//     puts the new one in its place and starts it with TakeOverFlag.
//  3. The new one says "ready" once its page answers. The old one waits for
//     that. If it does not come, it ends the new one, puts back its own file
//     and the settings as they were, and starts itself again.
const (
	TryFlag      = "--try"
	TakeOverFlag = "--take-over"
	readyWord    = "ready"
	failedWord   = "failed: "
)

var (
	tryFor   = time.Minute // a virus scanner looks at it first
	readyFor = 90 * time.Second
)

// Handover is what a version tells the next one, through its standard input.
type Handover struct {
	Sessions map[string]time.Time `json:"sessions,omitempty"` // open pages go on
}

func sum(file string) string {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func copyChecked(from, to, want string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(b)) != want {
		return errProof{errors.New("the file changed after the download")}
	}
	return put(b, to)
}

// rename waits a little for a virus scanner to let go.
var rename = func(from, to string) (err error) { // changed by tests
	for i := range 14 {
		if err = os.Rename(from, to); err == nil || errors.Is(err, os.ErrNotExist) {
			return err
		}
		time.Sleep(time.Duration(i+1) * 50 * time.Millisecond)
	}
	return err
}

// errTaken says that a file vanished right after it was written.
type errTaken struct{ error }

func (e errTaken) Unwrap() error { return e.error }

// taken marks an error about a file of ours that only a virus scanner causes:
// it was there and is gone, or Windows itself says so (225 and 226).
func taken(err error) error {
	var no syscall.Errno
	if errors.Is(err, os.ErrNotExist) || errors.As(err, &no) && (no == 225 || no == 226) {
		return errTaken{err}
	}
	return err
}

// try starts the new version just to see that it starts.
func try(ctx context.Context, exe, version, data string) error {
	ctx, cancel := context.WithTimeout(ctx, tryFor)
	defer cancel()
	c := exec.CommandContext(ctx, program(exe), TryFlag, "--data", data)
	c.WaitDelay = time.Second
	var out bytes.Buffer
	c.Stdout = &out
	err := c.Run()
	got := strings.TrimSpace(out.String())
	if err == nil && got == version {
		return nil
	}
	if gone := taken(err); errors.As(gone, &errTaken{}) {
		return gone
	}
	var no syscall.Errno
	if errors.As(err, &no) && (no == 1260 || no >= 4550 && no < 4600) { // AppLocker; Smart App Control and other policies
		return plugin.NewProblem("Windows 的安全策略（多半是「智能应用控制」）不让新版运行，所以没有更新，现在这版照常用。",
			"A security policy of Windows, probably Smart App Control, does not let the new version run. Nothing was changed.")
	}
	if err == nil {
		err = errors.New("it says it is " + got)
	}
	if got != "" {
		err = fmt.Errorf("%w: %s", err, got)
	}
	return plugin.NewProblem("新版在这台电脑上启动不了，所以没有更新，现在这版照常用。 "+err.Error(), "The new version does not start on this computer. Nothing was changed. "+err.Error())
}

// aside is where the running program's file goes. It stays there until the
// next update, for whoever wants it back.
func aside(exe string) string {
	base, end := parted(exe)
	name := base + end
	for n := 2; ; n++ {
		if os.RemoveAll(name); !exists(name) {
			return name
		}
		name = fmt.Sprintf("%s-%d%s", base, n, end) // it still runs
	}
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

// Snapshot remembers files and gives back a function that puts them back.
func Snapshot(files ...string) func() error {
	was := map[string][]byte{}
	for _, f := range files {
		if b, err := os.ReadFile(f); err == nil {
			was[f] = b
		}
	}
	return func() error {
		var errs []error
		for f, b := range was {
			if now, err := os.ReadFile(f); err == nil && bytes.Equal(now, b) {
				continue
			}
			errs = append(errs, os.WriteFile(f, b, 0o600))
		}
		return errors.Join(errs...)
	}
}

// Replace is the last thing the old version does, after it stopped everything
// and closed its ports. files are the settings that a failed new version may
// have changed. It returns when a version runs again, whichever it is.
func (u *Updater) Replace(p *Plan, args []string, files []string, h Handover) error {
	args = append([]string{TakeOverFlag}, args...)
	restore := Snapshot(files...)
	exe, old := u.opt.Exe, aside(u.opt.Exe)
	err := rename(exe, old)
	if err == nil {
		if err = rename(p.New, exe); err != nil {
			err = errors.Join(err, rename(old, exe))
		}
	}
	if err != nil && !exists(p.New) {
		u.fail(p.Release.Version, errTaken{err})
		return start(exe, args, h)
	}
	if err != nil {
		u.fail(p.Release.Version, plugin.NewProblem("新版换不上去，软件的文件被别的程序占着。 "+err.Error(), "The new version could not be put in place: another program holds the file. "+err.Error()))
		return start(exe, args, h)
	}
	// Written before the start, because the new version reads it.
	u.save(func(k *kept) { k.Done, k.Failed = &done{u.opt.Version, p.Release.Version, p.Release.Notes}, nil })
	bad := start(exe, args, h)
	if bad == nil {
		return nil
	}
	u.opt.Log("update: " + p.Release.Version + " did not start: " + bad.Error())
	err = errors.Join(aways(exe), rename(old, exe), restore())
	u.save(func(k *kept) {
		k.Done, k.Failed = nil, &failed{Version: p.Release.Version, Why: plugin.Text{"zh": "新版没能正常启动，已经自动退回 " + u.opt.Version + "，设置没变。", "en": "The new version did not start properly, so " + u.opt.Version + " is back, with its settings.", "": bad.Error()}}
	})
	if err != nil && !exists(exe) {
		return err
	}
	return start(exe, args, h)
}

// aways removes the file of a program that just ended.
func aways(exe string) (err error) {
	for i := range 20 {
		if err = os.RemoveAll(exe); err == nil {
			return nil
		}
		time.Sleep(time.Duration(i+1) * 50 * time.Millisecond)
	}
	return err
}

// start runs a version and waits until it says that it works.
func start(exe string, args []string, h Handover) error {
	in, err := json.Marshal(h)
	if err != nil {
		return err
	}
	c := exec.Command(program(exe), args...)
	apart(c)
	c.Stdin = bytes.NewReader(append(in, '\n'))
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return err
	}
	said := make(chan string, 1)
	go func() {
		s := bufio.NewScanner(out)
		for s.Scan() {
			if t := s.Text(); t == readyWord || strings.HasPrefix(t, failedWord) {
				said <- t
				return
			}
		}
		said <- failedWord + "it ended at once"
	}()
	text := failedWord + "no answer"
	select {
	case text = <-said:
	case <-time.After(readyFor):
	}
	if text == readyWord {
		return nil
	}
	c.Process.Kill()
	c.Wait()
	return errors.New(strings.TrimPrefix(text, failedWord))
}

// Successor is the side of the version that takes over.
type Successor struct {
	Handover
	out  *os.File
	once sync.Once
}

// TakeOver reads what the version before has to say.
func TakeOver() *Successor {
	s := &Successor{out: os.Stdout}
	line, _ := bufio.NewReader(io.LimitReader(os.Stdin, 1<<20)).ReadBytes('\n')
	json.Unmarshal(line, &s.Handover)
	// The one who reads this ends soon, so nothing else may write to it.
	os.Stdout, _ = os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	return s
}

// say speaks once, and reports whether it did.
func (s *Successor) say(text string) (said bool) {
	s.once.Do(func() {
		fmt.Fprintln(s.out, text)
		s.out.Close()
		said = true
	})
	return said
}

func (s *Successor) Ready() { s.say(readyWord) }

// Failed says that this version cannot go on. After Ready it is too late.
func (s *Successor) Failed(err error) bool {
	return s.say(failedWord + strings.ReplaceAll(err.Error(), "\n", " "))
}
