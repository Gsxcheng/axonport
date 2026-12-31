package update

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"hub.local/internal/plugin"
)

// Mode is what happens by itself.
type Mode string

const (
	Tell Mode = "tell" // look, and say so
	Auto Mode = "auto" // put it in place as well, when nothing is going on
	Off  Mode = "off"  // look only when asked
)

const every = 6 * time.Hour

var first = 20 * time.Second // after the start, when the plugins had their turn

// tryout is only set in programs that TestUpdate builds, see tryout.go.
var tryout func(*Options)

type Options struct {
	Version string
	DataDir string
	Exe     string // what gets replaced, see Whole
	Can     bool   // false where it cannot replace itself; then it only tells
	Client  func() *http.Client
	Prefix  func() string
	Idle    func() bool           // nothing would be interrupted
	Restart func(*Plan)           // ends this program, which then calls Replace
	Also    func(context.Context) // looked at along with the program: the plugins
	Log     func(string)
	// changed by tests
	From  string
	Prove func(proof []byte, sum, ref string) error
}

// Plan is a new version that is ready to take this program's place.
type Plan struct {
	Release Release
	New     string // beside the running program, tried and checked
}

type done struct {
	From  string      `json:"from"`
	To    string      `json:"to"`
	Notes plugin.Text `json:"notes,omitempty"`
}

type failed struct {
	Version string      `json:"version"`
	Why     plugin.Text `json:"why"`
	Seen    bool        `json:"seen,omitempty"`
}

// kept is update.json in the data folder.
type kept struct {
	Mode   Mode    `json:"mode,omitempty"`
	Done   *done   `json:"done,omitempty"`   // until the user has seen it
	Failed *failed `json:"failed,omitempty"` // not tried again by itself
}

// View is what the page shows.
type View struct {
	Mode    Mode        `json:"mode"`
	Can     bool        `json:"can"`
	Doing   string      `json:"doing,omitempty"` // checking, downloading, installing
	Version string      `json:"version,omitempty"`
	Date    string      `json:"date,omitempty"`
	Notes   plugin.Text `json:"notes,omitempty"`
	Got     int64       `json:"got,omitempty"`
	Size    int64       `json:"size,omitempty"`
	Checked int64       `json:"checked,omitempty"` // unix time in ms
	Problem plugin.Text `json:"problem,omitempty"`
	Done    *done       `json:"done,omitempty"`
	Failed  *failed     `json:"failed,omitempty"`
	Page    string      `json:"page"`
}

type Updater struct {
	opt  Options
	work sync.Mutex // one thing at a time

	mu      sync.Mutex
	keep    kept
	doing   string
	got     int64
	checked time.Time
	problem plugin.Text
	found   *Release
	proof   []byte
}

func New(opt Options) *Updater {
	if tryout != nil {
		tryout(&opt)
	}
	if opt.From == "" {
		opt.From = Page
	}
	if opt.Prove == nil {
		opt.Prove = prove
	}
	u := &Updater{opt: opt}
	if b, err := os.ReadFile(u.file()); err == nil {
		json.Unmarshal(b, &u.keep)
	}
	return u
}

func (u *Updater) file() string { return filepath.Join(u.opt.DataDir, "update.json") }

func (u *Updater) save(f func(*kept)) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	f(&u.keep)
	b, err := json.MarshalIndent(u.keep, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(u.file()+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(u.file()+".tmp", u.file())
}

func (u *Updater) mode() Mode {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.keep.Mode == "" {
		return Tell
	}
	return u.keep.Mode
}

func (u *Updater) SetMode(m Mode) error {
	if m != Tell && m != Auto && m != Off {
		return errors.New("no such mode")
	}
	return u.save(func(k *kept) { k.Mode = m })
}

// Seen takes the note about the last update away. That a version failed is
// still known, so that it is not tried again by itself.
func (u *Updater) Seen() error {
	return u.save(func(k *kept) {
		k.Done = nil
		if k.Failed != nil {
			k.Failed.Seen = true
		}
	})
}

func (u *Updater) View() View {
	m := u.mode()
	u.mu.Lock()
	defer u.mu.Unlock()
	v := View{Mode: m, Can: u.opt.Can, Doing: u.doing, Got: u.got, Problem: u.problem, Done: u.keep.Done, Page: Page}
	if f := u.keep.Failed; f != nil && !f.Seen {
		v.Failed = &failed{Version: f.Version, Why: f.Why}
	}
	if !u.checked.IsZero() {
		v.Checked = u.checked.UnixMilli()
	}
	if r := u.found; r != nil {
		v.Version, v.Date, v.Notes, v.Size = r.Version, r.Date, r.Notes, r.Size
	}
	return v
}

func (u *Updater) set(doing string, problem error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.doing, u.got, u.problem = doing, 0, nil
	if problem != nil {
		u.problem = words(problem)
	}
}

// words says what went wrong for people.
func words(err error) plugin.Text {
	var p *plugin.Problem
	if errors.As(err, &p) {
		return p.Say
	}
	var bad errProof
	if errors.As(err, &bad) {
		return plugin.Text{"zh": "这个新版没有通过核对，确认不了是我们的代码编译出来的，所以没有安装。过几天再试，或到发布页看看。",
			"en": "This new version did not pass the check that it was built from our code, so it was not installed. Try again in a few days or look at the release page.",
			"":   err.Error()}
	}
	var gone errTaken
	if errors.As(err, &gone) {
		return plugin.Text{"zh": "新版下载好、核对也过了，但它的文件马上就不见了，多半是杀毒软件拿走的，所以没有更新，现在这版照常用。到杀毒软件的记录里看看是不是它；Windows 自带的在「Windows 安全中心」的「病毒和威胁防护」→「保护历史记录」。",
			"en": "The new version was downloaded and passed the check, but then its file was gone, probably taken by a virus scanner. Nothing was changed. The scanner's history says whether it was; for the one in Windows that is Windows Security, Virus & threat protection, Protection history.",
			"":   err.Error()}
	}
	var net errNet
	if !errors.As(err, &net) {
		return plugin.Text{"zh": "更新出错了，现在这版照常用。", "en": "The update did not work. This version goes on as before.", "": err.Error()}
	}
	return plugin.Text{"zh": "连不上 GitHub，检查一下网络，或在设置里填代理。", "en": "GitHub cannot be reached. Check the network, or set a proxy in the settings.", "": err.Error()}
}

// Check looks for a new version now. asked says that the user wants to know,
// so a failure is shown.
func (u *Updater) Check(ctx context.Context, asked bool) error {
	u.work.Lock()
	defer u.work.Unlock()
	return u.check(ctx, asked)
}

func (u *Updater) check(ctx context.Context, asked bool) error {
	u.set("checking", nil)
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	r, proof, err := u.latest(ctx)
	if err != nil {
		u.opt.Log("update: " + err.Error())
		if !asked {
			u.set("", nil)
			return err
		}
	}
	u.set("", err)
	if err == nil {
		u.mu.Lock()
		u.found, u.proof, u.checked = r, proof, time.Now()
		u.mu.Unlock()
	}
	return err
}

// Install downloads the version that Check found, checks and tries it, and
// lets this program end so that the new one takes over.
func (u *Updater) Install(ctx context.Context) (err error) {
	if !u.opt.Can {
		return errors.New("this program cannot replace itself here")
	}
	if !u.work.TryLock() {
		return plugin.NewProblem("正在处理，等一下。", "Busy with this already.")
	}
	defer u.work.Unlock()
	defer func() {
		if err != nil {
			u.opt.Log("update: " + err.Error())
			u.set("", err)
		}
	}()
	u.mu.Lock()
	r, proof := u.found, u.proof
	u.mu.Unlock()
	if r == nil {
		return plugin.NewProblem("已经是最新版。", "This is the latest version.")
	}
	u.set("downloading", nil)
	defer func() {
		// It would be taken again. Only a click tries this version once more.
		if errors.As(err, &errTaken{}) {
			u.fail(r.Version, err)
		}
	}()
	file, err := u.download(ctx, r, proof)
	if err != nil {
		return err
	}
	u.set("installing", nil)
	p := &Plan{Release: *r, New: beside(u.opt.Exe)}
	if err := taken(copyChecked(file, p.New, r.SHA256)); errors.As(err, &errTaken{}) {
		return err
	} else if err != nil {
		return plugin.NewProblem("新版放不进软件所在的文件夹："+filepath.Dir(u.opt.Exe)+"。把软件移到一个普通文件夹（比如 "+ordinary+"）再试。 "+err.Error(),
			"The new version cannot be written to the program's folder, "+filepath.Dir(u.opt.Exe)+". Move the program to an ordinary folder, such as "+ordinary+", and try again. "+err.Error())
	}
	if err := try(ctx, p.New, r.Version, u.opt.DataDir); err != nil {
		os.RemoveAll(p.New)
		u.fail(r.Version, err)
		return err
	}
	os.Remove(file)
	u.opt.Restart(p)
	return nil
}

func (u *Updater) fail(version string, why error) {
	u.save(func(k *kept) { k.Failed = &failed{Version: version, Why: words(why)} })
}

// download brings the program into the data folder, or finds it there.
func (u *Updater) download(ctx context.Context, r *Release, proof []byte) (string, error) {
	// update.json is proven already; this proves the program itself as well.
	if err := u.opt.Prove(proof, r.SHA256, refOf(r.Version)); err != nil {
		return "", errProof{err}
	}
	dir := filepath.Join(u.opt.DataDir, "update")
	to := filepath.Join(dir, r.Version+".exe")
	if sum(to) == r.SHA256 {
		return to, nil
	}
	os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stuck := time.AfterFunc(time.Minute, cancel) // no byte for so long
	defer stuck.Stop()
	resp, err := u.open(ctx, "/download/v"+r.Version+"/"+r.File)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	f, err := os.Create(to + ".part")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	var disk error
	w := io.MultiWriter(f, h, counter(func(n int) {
		stuck.Reset(time.Minute)
		u.mu.Lock()
		u.got += int64(n)
		u.mu.Unlock()
	}))
	n, err := io.Copy(writer(func(b []byte) (int, error) { var n int; n, disk = w.Write(b); return n, disk }), io.LimitReader(resp.Body, r.Size+1))
	if err := taken(errors.Join(disk, f.Close())); err != nil {
		return "", err
	}
	if err == nil && n < r.Size {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		return "", errNet{err}
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != r.SHA256 {
		os.Remove(to + ".part")
		return "", errProof{errors.New("the download is not the file that was released")}
	}
	if err := taken(rename(to+".part", to)); err != nil {
		return "", err
	}
	return to, nil
}

type counter func(int)

func (c counter) Write(b []byte) (int, error) { c(len(b)); return len(b), nil }

type writer func([]byte) (int, error)

func (w writer) Write(b []byte) (int, error) { return w(b) }

// Run looks now and then until ctx ends.
func (u *Updater) Run(ctx context.Context) {
	wait := func(d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d):
			return true
		}
	}
	if u.opt.Can {
		os.RemoveAll(beside(u.opt.Exe)) // left over
	}
	for next := time.Now().Add(first); wait(max(time.Second, min(time.Minute, time.Until(next)))); {
		if m := u.mode(); m == Off {
			continue
		} else if time.Now().After(next) {
			next = time.Now().Add(every)
			if u.Check(ctx, false) != nil {
				next = time.Now().Add(time.Hour)
			}
			if u.opt.Also != nil {
				u.opt.Also(ctx)
			}
		}
		if u.ripe() && u.opt.Idle() {
			u.Install(ctx)
		}
	}
}

// ripe says whether a version waits that should go in by itself.
func (u *Updater) ripe() bool {
	if !u.opt.Can || u.mode() != Auto {
		return false
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.found != nil && u.problem == nil && (u.keep.Failed == nil || u.keep.Failed.Version != u.found.Version)
}
