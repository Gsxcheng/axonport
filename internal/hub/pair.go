package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"hub.local/internal/brand"
	"hub.local/internal/bridge"
	"hub.local/internal/cage"
	"hub.local/internal/pair"
	"hub.local/internal/plugin"
)

// Another computer of the user's, see the package pair. As the main computer
// this one has a plugin for each helper; as a helper it serves the main
// computers, and runs their commands in the folder that the user chose here,
// held there by the system.

const pairPrefix = "other-"

type pairing struct {
	self   *pair.Self
	book   *pair.Book
	helper *pair.Helper
	fence  Fence // for the jobs; nil where they cannot be held
	cage   cage.ID
	mu     sync.Mutex
	why    string // why the helper does not serve, if it does not
	asked  func(pair.Asking)
}

func (h *Hub) openPairing() error {
	dir := filepath.Join(h.abs(h.opt.DataDir), "pair")
	self, err := pair.LoadSelf(dir)
	if err != nil {
		return err
	}
	book, err := pair.OpenBook(dir)
	if err != nil {
		return err
	}
	name, _ := os.Hostname()
	if v := os.Getenv(brand.Env + "NAME"); v != "" { // what the other computer calls this one
		name = v
	}
	if name == "" {
		name = "computer"
	}
	h.pair = &pairing{self: self, book: book, fence: h.opt.Jobs}
	h.pair.helper = &pair.Helper{Self: self, Book: book, Name: name, Version: h.opt.Version, Log: h.Log.Print,
		Asked: func(a pair.Asking) {
			h.pair.mu.Lock()
			f := h.pair.asked
			h.pair.mu.Unlock()
			if f != nil {
				f(a)
			}
		},
		About: h.aboutHere}
	return nil
}

// OnPairing is told when a main computer waits for the user's yes here.
func (h *Hub) OnPairing(f func(pair.Asking)) {
	h.pair.mu.Lock()
	defer h.pair.mu.Unlock()
	h.pair.asked = f
}

// PairView is what the page shows about pairing.
type PairView struct {
	Name    string `json:"name"` // of this computer
	System  string `json:"system"`
	Can     bool   `json:"can"` // jobs can be held here
	CantWhy string `json:"cantWhy,omitempty"`

	On        bool         `json:"on"`
	Serving   bool         `json:"serving"`
	Problem   string       `json:"problem,omitempty"`
	Port      int          `json:"port"`
	Folder    string       `json:"folder"`
	Addresses []string     `json:"addresses"` // where the main computer can find this one
	Code      *pair.Window `json:"code,omitempty"`
	Mains     []pair.Peer  `json:"mains"`
	Working   []string     `json:"working"` // main computers that used this one lately
	Jobs      []pair.Job   `json:"jobs"`
	Shells    []string     `json:"shells"`
	Helpers   []HelperView `json:"helpers"`
}

type HelperView struct {
	pair.Peer
	Plugin string `json:"plugin"`
	State  State  `json:"state"`
}

func (h *Hub) jobsWhy() string {
	if h.pair.fence == nil {
		if err := cage.Usable(); err != nil {
			return err.Error()
		}
		return "this computer cannot hold jobs in a folder"
	}
	return ""
}

func (h *Hub) Pairing() PairView {
	p := h.pair
	s := p.book.Helper()
	v := PairView{Name: p.helper.Name, System: pair.System(), On: s.On, Port: s.Port, Folder: s.Folder, Serving: p.helper.Serving(),
		Code: p.helper.Code(), Mains: p.book.Mains(), Working: p.helper.Active(), Jobs: []pair.Job{}, Shells: pair.Shells(), Addresses: addresses(s.Port)}
	if why := h.jobsWhy(); why != "" {
		v.CantWhy = why
	} else {
		v.Can = true
	}
	p.mu.Lock()
	v.Problem = p.why
	p.mu.Unlock()
	if p.helper.Jobs != nil {
		v.Jobs = p.helper.Jobs.List()
		if len(v.Jobs) > 20 {
			v.Jobs = v.Jobs[:20]
		}
	}
	for _, peer := range p.book.Helpers() {
		hv := HelperView{Peer: peer, Plugin: pairPrefix + peer.ID, State: Stopped}
		if r, err := h.runner(hv.Plugin); err == nil {
			r.mu.Lock()
			hv.State = r.state
			r.mu.Unlock()
		}
		v.Helpers = append(v.Helpers, hv)
	}
	if v.Working == nil {
		v.Working = []string{}
	}
	if v.Mains == nil {
		v.Mains = []pair.Peer{}
	}
	if v.Helpers == nil {
		v.Helpers = []HelperView{}
	}
	if v.Addresses == nil {
		v.Addresses = []string{}
	}
	return v
}

// addresses are this computer's in the networks that a main computer may
// come from.
func addresses(port int) (out []string) {
	l, _ := net.InterfaceAddrs()
	for _, a := range l {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.IsLoopback() || !pair.Near(n.IP.String()) || n.IP.IsLinkLocalUnicast() {
			continue
		}
		s := n.IP.String()
		if port != pair.DefaultPort {
			s = net.JoinHostPort(s, fmt.Sprint(port))
		}
		if n.IP.To4() == nil && port == pair.DefaultPort {
			continue // long and seldom needed
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

func (h *Hub) setWhy(s string) {
	h.pair.mu.Lock()
	h.pair.why = s
	h.pair.mu.Unlock()
}

// readyJobs opens the folder to the cage of the jobs and checks that it holds.
func (h *Hub) readyJobs(s pair.Settings) (*pair.Jobs, error) {
	f := h.pair.fence
	if f == nil {
		return nil, problem("这台电脑没法把活关在文件夹里："+h.jobsWhy()+"，所以不能给别的电脑干活。", "This computer cannot keep jobs in a folder ("+h.jobsWhy()+"), so it cannot work for another computer.")
	}
	if s.Folder == "" {
		return nil, problem("先选一个干活用的文件夹。", "Choose a folder to work in first.")
	}
	if err := f.Fits(s.Folder); err != nil {
		return nil, err
	}
	id := cage.ID(s.Cage)
	if id == "" {
		id = f.New()
		if err := h.pair.book.SetHelper(func(x *pair.Settings) { x.Cage = string(id) }); err != nil {
			return nil, err
		}
	}
	base := filepath.Join(h.abs(h.opt.DataDir), "pair", "cage")
	home, tmp := filepath.Join(base, "home"), filepath.Join(base, "tmp")
	dirs := []string{home, tmp}
	if onWindows {
		dirs = append(dirs, filepath.Join(home, "AppData", "Local"), filepath.Join(home, "AppData", "LocalLow"), filepath.Join(home, "AppData", "Roaming"))
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	for _, d := range []string{s.Folder, home, tmp} {
		if _, err := f.Open(id, d); err != nil {
			return nil, err
		}
	}
	if err := h.trialJobs(id, s.Folder, home, tmp); err != nil {
		return nil, err
	}
	env := moved(home, tmp)
	if !onMac && !onWindows {
		env = map[string]string{"HOME": home, "TMPDIR": tmp, "XDG_CACHE_HOME": filepath.Join(home, ".cache"), "XDG_CONFIG_HOME": filepath.Join(home, ".config"), "XDG_DATA_HOME": filepath.Join(home, ".local", "share")}
	}
	h.pair.cage = id
	return pair.NewJobs(pair.Runner{Folder: s.Folder, Temp: tmp, Logs: filepath.Join(h.abs(h.opt.DataDir), "pair", "jobs"), Env: env, Log: h.Log.Print,
		Enter: func(c *execCmd) (func(), error) { return f.Enter(id, c) }}), nil
}

// trialJobs runs this program in the cage, to see that it holds there.
func (h *Hub) trialJobs(id cage.ID, folder, home, tmp string) error {
	f := h.pair.fence
	userHome, _ := os.UserHomeDir()
	t := Trial{In: folder, Write: []string{h.abs(h.opt.DataDir), h.abs(h.opt.PluginsDir), userHome, filepath.Dir(folder)}, Read: []string{filepath.Join(h.abs(h.opt.DataDir), "pair", "self.pem")}}
	if filepath.Dir(folder) == userHome || strings.HasPrefix(h.abs(h.opt.DataDir), folder) {
		t.Write = slices.DeleteFunc(t.Write, func(d string) bool { return strings.HasPrefix(d, folder) })
	}
	b, _ := json.Marshal(t)
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// The cage may not read this program where it is.
	raw, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	run := filepath.Join(tmp, "trial"+filepath.Ext(exe))
	if err := os.WriteFile(run, raw, 0o700); err != nil {
		return err
	}
	defer os.Remove(run)
	out, code, err := f.Run(id, []string{run, TrialFlag, string(b)}, folder, moved(home, tmp), 60*time.Second)
	if err != nil || code != 0 {
		h.Log.Print(fmt.Sprintf("helper: the folder does not hold: %v, %d, %s", err, code, strings.TrimSpace(out)))
		return problem("试了一下，"+systemName()+" 在这台电脑上没能把命令关在这个文件夹里，所以没有打开。原因在日志里。",
			"A trial showed that "+systemName()+" does not keep commands in this folder on this computer, so it was not switched on. The log has the reason.")
	}
	return nil
}

func systemName() string {
	switch {
	case onMac:
		return "macOS"
	case onWindows:
		return "Windows"
	}
	return "Linux"
}

// StartHelper serves again what served the last time.
func (h *Hub) StartHelper() {
	if s := h.pair.book.Helper(); s.On {
		if err := h.serveHelper(s); err != nil {
			h.setWhy(err.Error())
			h.Log.Print("helper: " + err.Error())
		}
	}
}

func (h *Hub) serveHelper(s pair.Settings) error {
	jobs, err := h.readyJobs(s)
	if err != nil {
		return err
	}
	hp := h.pair.helper
	if hp.Serving() {
		hp.Close()
	}
	hp.Jobs = jobs
	if err := hp.Listen(s.Port); err != nil {
		return problem(fmt.Sprintf("端口 %d 被别的程序占用了。", s.Port), fmt.Sprintf("Port %d is taken by another program.", s.Port))
	}
	h.setWhy("")
	return nil
}

// SetHelper switches serving other computers on or off, and sets its folder.
func (h *Hub) SetHelper(on bool, folder string) error {
	b := h.pair.book
	if folder != "" {
		abs, err := filepath.Abs(folder)
		if err != nil {
			return err
		}
		if i, err := os.Stat(abs); err != nil || !i.IsDir() {
			return problem("这个文件夹不存在："+folder, "This folder does not exist: "+folder)
		}
		if home, _ := os.UserHomeDir(); abs == home || abs == filepath.VolumeName(abs)+string(filepath.Separator) {
			return problem("这个文件夹太大了，选一个专门干活用的文件夹。", "This folder is too large; choose one that is only for this work.")
		}
		if err := b.SetHelper(func(s *pair.Settings) { s.Folder = abs }); err != nil {
			return err
		}
	}
	if !on {
		h.pair.helper.Close()
		h.setWhy("")
		return b.SetHelper(func(s *pair.Settings) { s.On = false })
	}
	s := b.Helper()
	if err := h.serveHelper(s); err != nil {
		return err
	}
	return b.SetHelper(func(s *pair.Settings) { s.On = true })
}

// HelperCode shows a code for pairing; with show false it takes it away.
func (h *Hub) HelperCode(show bool) (*pair.Window, error) {
	if !show {
		h.pair.helper.Shut()
		return nil, nil
	}
	if !h.pair.helper.Serving() {
		return nil, problem("先打开「让另一台电脑来用我」。", "Switch on “Let another computer use this one” first.")
	}
	w := h.pair.helper.Open()
	return &w, nil
}

func (h *Hub) AnswerPairing(id string, yes bool) error { return h.pair.helper.Answer(id, yes) }

// StopJobs ends every job that runs for another computer.
func (h *Hub) StopJobs() int {
	if j := h.pair.helper.Jobs; j != nil {
		return j.StopAll()
	}
	return 0
}

func (h *Hub) StopJob(id string) error {
	if j := h.pair.helper.Jobs; j != nil {
		return j.Stop(id)
	}
	return errors.New("no jobs")
}

func (h *Hub) JobOutput(id string) (string, error) {
	if j := h.pair.helper.Jobs; j != nil {
		if s, ok := j.Tail(id, 400); ok {
			return s, nil
		}
	}
	return "", errors.New("no such job")
}

// PairWith pairs with a helper and adds the plugin for it.
func (h *Hub) PairWith(ctx context.Context, addr, code, local string) (string, error) {
	if local == "" {
		return "", problem("先选这台电脑上的项目文件夹：文件从这里送过去，结果也拿回这里。", "Choose the project folder on this computer first: files go from it and results come back to it.")
	}
	if i, err := os.Stat(local); err != nil || !i.IsDir() {
		return "", problem("这个文件夹不存在："+local, "This folder does not exist: "+local)
	}
	p, err := pair.PairWith(ctx, h.pair.self, addr, code, h.pair.helper.Name)
	var r *pair.Refusal
	switch {
	case errors.As(err, &r) && r.Why == "code":
		return "", problem("配对码不对。再看一眼那台电脑上的码；输错 3 次那个码就作废，要在那台上重新拿一个。", "The code is wrong. Look at it again on the other computer; after 3 wrong tries it stops working and a new one is needed there.")
	case errors.As(err, &r) && r.Why == "refused":
		return "", problem("那台电脑上没有点「允许」，或者 2 分钟内没人回答。", "Nobody pressed Allow on the other computer, or nobody answered within 2 minutes.")
	case errors.As(err, &r) && r.Why == "closed":
		return "", problem("那台电脑现在没有显示配对码，或者码已经过期。在那台上重新拿一个。", "The other computer shows no code now, or it has run out. Get a new one there.")
	case err != nil:
		var ne net.Error
		if errors.As(err, &ne) || strings.Contains(err.Error(), "connection refused") || strings.Contains(err.Error(), "no route") {
			return "", problem("连不上那台电脑："+err.Error()+"。看看地址对不对、那台的开关开没开、两台是不是在同一个网络里。", "Cannot reach the other computer: "+err.Error()+". Check the address, that it is switched on there, and that both are in the same network.")
		}
		return "", err
	}
	p.Local = local
	if err := h.pair.book.AddHelper(p); err != nil {
		return "", err
	}
	id, err := h.helperPlugin(p)
	if err != nil {
		return "", err
	}
	return id, nil
}

// helperPlugin puts the plugin for a helper in place and starts it.
func (h *Hub) helperPlugin(p pair.Peer) (string, error) {
	id := pairPrefix + p.ID
	m := plugin.Manifest{Schema: 1, ID: id, Name: "帮手 · " + p.Name, Version: "1.0.0", License: "MIT", Transport: "http",
		Description: plugin.Text{"zh": "让 AI 在你的另一台电脑「" + p.Name + "」上跑命令、渲染，只在那边你选的文件夹里", "en": "Lets an AI run commands and renders on your other computer “" + p.Name + "”, only in the folder that you chose there"},
		HTTP:        &plugin.HTTP{URL: "https://" + p.Addr + "/mcp", Pair: p.ID},
		Access: []plugin.Rule{
			{Tools: []string{pair.ToolAbout, pair.ToolStatus, pair.ToolJobs, pair.ToolList, pair.ToolStop, pair.ToolSend, pair.ToolFetch}, Level: plugin.Allow},
			{Tools: []string{pair.ToolRun}, Level: plugin.Auto, Shell: "command", Claims: []string{"shell", "cwd", "wait_seconds", "timeout_minutes"},
				Note: plugin.Text{"zh": "会在另一台电脑「" + p.Name + "」上运行，只能动那边你选的文件夹。", "en": "It runs on your other computer “" + p.Name + "”, and can only change the folder that you chose there."}},
		}}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return "", err
	}
	dir := filepath.Join(h.abs(h.opt.PluginsDir), id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, plugin.ManifestName), b, 0o644); err != nil {
		return "", err
	}
	h.Rescan()
	pl, err := plugin.Load(dir)
	if err != nil {
		return "", err
	}
	// The user said yes to this on both computers just now.
	if err := h.Start(id, pl.Digest); err != nil {
		return id, err
	}
	return id, h.store.Update(id, func(c *PluginConfig) { c.Autostart = true })
}

// EnsureHelpers puts back the plugins of helpers that are paired, after a
// start or when one was removed by hand.
func (h *Hub) EnsureHelpers() {
	for _, p := range h.pair.book.Helpers() {
		if _, err := os.Stat(filepath.Join(h.abs(h.opt.PluginsDir), pairPrefix+p.ID, plugin.ManifestName)); err == nil {
			continue
		}
		if _, err := h.helperPlugin(p); err != nil {
			h.Log.Print("helper " + p.Name + ": " + err.Error())
		}
	}
}

func (h *Hub) SetHelperFolder(id, dir string) error {
	if i, err := os.Stat(dir); err != nil || !i.IsDir() {
		return problem("这个文件夹不存在："+dir, "This folder does not exist: "+dir)
	}
	return h.pair.book.SetLocal(id, dir)
}

// Unpair cuts a pairing, with a helper or with a main computer. Both forget
// each other; the other one is told where it can be reached.
func (h *Hub) Unpair(ctx context.Context, id string) error {
	if p, ok := h.pair.book.HelperByID(id); ok {
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := pair.Forget(c, h.pair.self, p)
		cancel()
		if err != nil {
			h.Log.Print("helper " + p.Name + " was not told: " + err.Error())
		}
		if _, err := h.runner(pairPrefix + id); err == nil {
			h.Remove(pairPrefix + id)
		}
	} else if j := h.pair.helper.Jobs; j != nil {
		for _, m := range h.pair.book.Mains() {
			if m.ID == id {
				for _, job := range j.List() {
					if job.From == m.Name && job.State == "running" {
						j.Stop(job.ID)
					}
				}
			}
		}
	}
	return h.pair.book.Forget(id)
}

// openPair is the backend of a helper's plugin.
func (h *Hub) openPair(ctx context.Context, p *plugin.Plugin) (bridge.Backend, error) {
	peer, ok := h.pair.book.HelperByID(p.HTTP.Pair)
	if !ok {
		return nil, &settingErr{"setting", "pairing"}
	}
	local := func() (string, error) {
		peer, _ := h.pair.book.HelperByID(p.HTTP.Pair)
		if peer.Local == "" {
			return "", errors.New("no project folder is chosen on the user's computer for this; they choose it in AxonPort")
		}
		return peer.Local, nil
	}
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	l, err := pair.Open(c, h.pair.self, peer, local, h.opt.Version)
	if err != nil {
		return nil, fmt.Errorf("cannot reach %s at %s: %w", peer.Name, peer.Addr, err)
	}
	return l, nil
}

// helperSystem is the system of the helper behind a plugin, for the rules.
func (h *Hub) helperSystem(p *plugin.Plugin) string {
	if p.HTTP == nil || p.HTTP.Pair == "" {
		return ""
	}
	peer, _ := h.pair.book.HelperByID(p.HTTP.Pair)
	return peer.System
}

// paired says whether a plugin is another computer, whose commands are held
// in their folder over there.
func paired(p *plugin.Plugin) bool { return p.HTTP != nil && p.HTTP.Pair != "" }

// aboutHere is what a main computer is told about this one beyond the basics.
func (h *Hub) aboutHere() map[string]any {
	m := map[string]any{}
	if g := graphics(); len(g) > 0 {
		m["graphics"] = g
	}
	if mem := memoryGB(); mem > 0 {
		m["memoryGB"] = mem
	}
	return m
}

// Working names the main computers that this one works for now, and counts
// their jobs that run.
func (h *Hub) Working() (who []string, running int) {
	who = h.pair.helper.Active()
	if j := h.pair.helper.Jobs; j != nil {
		running = j.Running()
	}
	return who, running
}

// abs makes a folder from the command line whole: jobs run in another folder.
func (h *Hub) abs(dir string) string {
	if d, err := filepath.Abs(dir); err == nil {
		return d
	}
	return dir
}
