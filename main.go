// This program runs the MCP servers on one computer from one place. Each is a
// plugin: a folder with a plugin.json.
package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"hub.local/internal/admin"
	"hub.local/internal/bin"
	"hub.local/internal/brand"
	"hub.local/internal/cage"
	"hub.local/internal/desktop"
	"hub.local/internal/dial"
	"hub.local/internal/hub"
	"hub.local/internal/market"
	"hub.local/internal/pair"
	"hub.local/internal/pipes"
	"hub.local/internal/plugin"
	"hub.local/internal/proc"
	"hub.local/internal/review"
	"hub.local/internal/update"
)

var version = "0.10.1"

//go:embed web
var webFS embed.FS

//go:embed all:plugins
var pluginsFS embed.FS

//go:embed market
var marketFS embed.FS

// ownFS holds plugins/ and market/ side by side, as the repository does.
type ownFS struct{}

func (ownFS) Open(name string) (fs.File, error) {
	if name == "plugins" || strings.HasPrefix(name, "plugins/") {
		return pluginsFS.Open(name)
	}
	return marketFS.Open(name)
}

const localFile = brand.ID + ".local.json"

func env(name, def string) string {
	if v := os.Getenv(brand.Env + name); v != "" {
		return v
	}
	return def
}

// writable says whether this user can make files in a folder.
func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".axonport-*")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())
	return true
}

// defaultData is where settings and tokens live, apart from the program, so
// that replacing the program keeps them.
func defaultData() string {
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		return filepath.Join(v, brand.ID)
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, brand.ID)
	}
	return brand.ID + "-data"
}

// takeOver copies the settings and tokens of an earlier build, once, and says
// whether it did.
func takeOver(dataDir string) (bool, error) {
	if _, err := os.Stat(filepath.Join(dataDir, "config.json")); err == nil {
		return false, nil
	}
	for _, id := range brand.Earlier {
		old := filepath.Join(filepath.Dir(dataDir), id)
		if _, err := os.Stat(filepath.Join(old, "config.json")); err != nil {
			continue
		}
		for _, name := range []string{"secrets.json", "config.json"} { // config.json last: it marks the copy as done
			b, err := os.ReadFile(filepath.Join(old, name))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err == nil {
				err = os.WriteFile(filepath.Join(dataDir, name), b, 0o600)
			}
			if err != nil {
				return false, err
			}
		}
		return true, nil
	}
	return false, nil
}

type desk struct {
	srv      *admin.Server
	headless bool
	quit     chan struct{}
	once     sync.Once
	plan     *update.Plan // the version that takes over when this one ends
}

func (d *desk) OpenPage() {
	if d.headless {
		fmt.Println("Open this address once, on this computer:\n  " + d.srv.Ticket())
		return
	}
	if err := desktop.OpenPage(d.srv.Ticket()); err != nil {
		desktop.Alert("打不开管理页面：" + err.Error())
	}
}
func (d *desk) OpenFolder(dir string) error { return desktop.OpenFolder(dir) }
func (d *desk) PickFolder(title, start string) (string, error) {
	return desktop.PickFolder(title, start)
}
func (d *desk) Shortcut(name, plugin, icon string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return desktop.Shortcut(name, exe, "--"+projectFlag+"="+plugin, icon)
}
func (d *desk) LoginStart() (bool, bool) {
	if d.headless {
		return false, false
	}
	return desktop.LoginStart()
}
func (d *desk) SetLoginStart(on bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return desktop.SetLoginStart(on, []string{exe, "--hidden"})
}
func (d *desk) Quit() { d.once.Do(func() { close(d.quit) }) }

// restart lets a new version take over.
func (d *desk) restart(p *update.Plan) {
	d.once.Do(func() { d.plan = p; close(d.quit) })
}

// status words the state of everything for the tray icon.
func status(h hub.Health, chinese bool) (string, bool) {
	pick := func(zh, en string) string {
		if chinese {
			return zh
		}
		return en
	}
	list := func(names []string) string {
		if len(names) > 2 {
			return fmt.Sprintf(pick("%s 等 %d 个", "%s and %d in all"), names[0], len(names))
		}
		return strings.Join(names, pick("、", ", "))
	}
	switch {
	case h.PortBad:
		return pick("外面连不进来，点开看原因", "Nothing can connect, open the page to see why"), true
	case len(h.Pulled) > 0:
		return fmt.Sprintf(pick("%s 被市场下架，先停了，点开看原因", "%s was withdrawn and stopped, open the page to see why"), list(h.Pulled)), true
	case len(h.Bad) > 0:
		return fmt.Sprintf(pick("%s 没在运行，点开看原因", "%s stopped, open the page to see why"), list(h.Bad)), true
	case h.Running+h.Waiting == 0:
		return pick("还没有开着的插件", "No plugin is on"), false
	case h.Waiting > 0:
		return fmt.Sprintf(pick("正常：%d 个在运行，%d 个在等程序打开", "Fine: %d running, %d waiting for a program"), h.Running, h.Waiting), false
	}
	return fmt.Sprintf(pick("全部正常：%d 个在运行", "All fine: %d running"), h.Running), false
}

// handOver asks a copy that is already running to open its page.
func handOver(addr, keyFile, project string) (done bool, err error) {
	c := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}} // no proxy
	resp, err := c.Get("http://" + addr + "/api/hello")
	if err != nil {
		return false, nil
	}
	defer resp.Body.Close()
	var hello struct{ App string }
	json.NewDecoder(resp.Body).Decode(&hello)
	if slices.Contains(brand.Earlier, hello.App) {
		return false, errors.New("旧版还开着。先从它的图标那里退出，再打开 " + brand.Name)
	}
	key, err := os.ReadFile(keyFile)
	if hello.App != brand.ID || err != nil {
		return false, nil
	}
	desktop.LetFront()
	req, _ := http.NewRequest(http.MethodPost, "http://"+addr+"/api/show?project="+url.QueryEscape(project), nil)
	req.Header.Set("X-Key", string(key))
	if resp, err = c.Do(req); err != nil {
		return false, nil
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK, nil
}

const projectFlag = "open-project"

// onlyRead names tools of our own plugins that change nothing and whose servers
// do not say so.
var onlyRead = map[string][]string{"blender": {"get_addon_status", "get_scene_info", "look", "search_assets"}}

// onFiles names the plugins in market/ that work on files, or on nothing at
// all. In a project folder their work needs no question. Not in here: fetch,
// which goes online.
var onFiles = []string{"excel", "filesystem", "git", "memory", "time"}

// bundledBefore holds the SHA-256 of every plugin.json that earlier builds came
// with. One that is still as it was delivered is brought up to date; one that
// someone changed is left alone.
var bundledBefore = []string{
	"f8941b6f16d58645ec8567f9fad3af37bcfdc221711c63ec52ccd9da1dbf098d", // app-sandbox, to 0.1.2
	"9d7a60e5e28852c5fc6d6aa32b127ca07d161eaeafb0eff336d9576b44dacfea", // blender, to 0.1.2
	"e915e6befe20f30bd5a4c3e617158ccf0d8436cdaaf9f12ea6a42ac66c75a01c", // openchatcut, to 0.1.2
	"ca5ebd65a735450bc588268a0aad0008f45ad2b9fb73f4b4da3ae5885280b3ec", // telegram, to 0.1.2
	"7a82b64d7c011422b50b9de46e80edce82bf2f2fec88c3906f5261f6eb59a746", // blender, 0.2.0
}

func renew(dir string) error {
	mine, err := fs.Glob(pluginsFS, "plugins/*/"+plugin.ManifestName)
	if err != nil {
		return err
	}
	for _, p := range mine {
		to := filepath.Join(dir, path.Base(path.Dir(p)), plugin.ManifestName)
		old, err := os.ReadFile(to)
		if err != nil || !slices.Contains(bundledBefore, fmt.Sprintf("%x", sha256.Sum256(old))) {
			continue
		}
		b, err := pluginsFS.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.WriteFile(to, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// question words an Ask for the confirmation window.
func question(a *hub.Ask, chinese bool) desktop.Question {
	say := func(t plugin.Text) string {
		order := []string{"en", "", "zh"}
		if chinese {
			order = []string{"zh", "", "en"}
		}
		for _, l := range order {
			if t[l] != "" {
				return t[l]
			}
		}
		return ""
	}
	pick := func(zh, en string) string {
		if chinese {
			return zh
		}
		return en
	}
	lines := strings.Count(a.Text, "\n") + 1
	q := desktop.Question{Head: a.Name + " · " + a.Tool, Body: a.Text, Until: a.Until,
		Title: pick(brand.Name+"：允许吗？", brand.Name+": allow this?"),
		Deny:  pick("拒绝", "Refuse"), Once: pick("仅本次允许", "Allow once"),
		Countdown: pick("还剩 %d 秒，不回答就当拒绝", "%d s left; no answer means no") + pick(fmt.Sprintf("  ·  下面共 %d 行，拉到底看完", lines), fmt.Sprintf("  ·  %d lines below, read to the end", lines))}
	q.Name, q.Wants = a.Name, pick("AI 想用它做这件事：", "An AI wants to use it to:")
	if a.From != "" {
		q.Head += " · " + a.From
		q.Wants = pick("「"+a.From+"」想用它做这件事：", a.From+" wants to use it to:")
	}
	q.Queue = pick("还有 %d 个在等", "%d more waiting")
	q.Details = pick(fmt.Sprintf("看完整内容（%d 行）", lines), fmt.Sprintf("See everything (%d lines)", lines))

	q.Level = int(a.Level)
	q.LevelText = [...]string{pick("普通", "Ordinary"), pick("留意", "Take a look"), pick("危险", "Dangerous")}[a.Level]
	switch {
	case a.Unsure && a.Level == review.Danger:
		q.LevelNote = pick("软件看不准，先当危险处理", "It cannot be judged, so it counts as dangerous")
	case a.Unsure:
		q.LevelNote = pick("有软件不认识的地方", "Some of it is unknown to this program")
	case a.Level == review.Danger:
		q.LevelNote = pick("想清楚再点", "Think before you click")
	case a.Level == review.Care:
		q.LevelNote = pick("看一眼再点", "Read it before you click")
	default:
		q.LevelNote = pick("没发现要小心的地方", "Nothing found to be careful about")
	}
	for i, d := range a.Do {
		if n := len(a.Do); i == 2 && n > 3 {
			q.Do = append(q.Do, pick(fmt.Sprintf("还有 %d 件事，看完整内容", n-2), fmt.Sprintf("and %d more things, see everything", n-2)))
			break
		}
		q.Do = append(q.Do, say(d))
	}
	q.Facts = [][2]string{{pick("文件", "Files"), say(a.Files)}, {pick("联网", "Online"), say(a.Net)}}
	mind := []string{}
	for _, c := range a.Care {
		mind = append(mind, say(c))
	}
	if n := say(a.Note); n != "" && a.Tooled {
		mind = append(mind, strings.TrimRight(n, "。."))
	}
	if len(mind) > 0 {
		q.Facts = append(q.Facts, [2]string{pick("注意", "Note"), strings.Join(mind, pick("；", "; "))})
	}
	if a.Reason != "" {
		q.Reason, q.Unproved = pick("AI 说："+a.Reason, "The AI says: "+a.Reason), pick("这句是 AI 自己写的，软件没有核对", "These are the AI's own words, and nobody checked them")
	} else {
		q.Unproved = pick("AI 没说为什么要做这件事", "The AI did not say what this is for")
	}
	var often []string
	for _, o := range a.Often {
		often = append(often, say(o))
	}
	if len(often) > 0 {
		q.Always = pick("始终允许", "Always allow")
		q.Hint = pick("点「始终允许」，以后不再问你："+strings.Join(often, "；"), "\"Always allow\" stops these questions: "+strings.Join(often, "; "))
	} else if a.Unsure {
		q.Hint = pick("这类事每次都会问你。拿不准就点「拒绝」，让 AI 把要做的事直接写出来再发。", "This kind is asked about every time. If in doubt, refuse and have the AI write out what it wants to do.")
	} else {
		q.Hint = pick("这类事每次都会问你。拿不准就点「拒绝」，让 AI 先说清楚。", "This kind is asked about every time. If in doubt, refuse and have the AI explain first.")
	}

	if t := say(a.Tip); t != "" {
		q.Hint = t
	}

	// The large window says the same and then goes into the code.
	q.Note = "【" + q.LevelText + "】" + strings.Join(q.Do, pick("；", "; "))
	for _, f := range q.Facts {
		q.Why = append(q.Why, f[0]+pick("：", ": ")+f[1])
	}
	if q.Reason != "" {
		q.Why = append(q.Why, q.Reason+pick("（", " (")+q.Unproved+pick("）", ")"))
	} else {
		q.Why = append(q.Why, q.Unproved)
	}
	for _, w := range a.Why {
		q.Why = append(q.Why, "· "+say(w))
	}
	if n := say(a.Note); n != "" && !a.Tooled {
		q.Why = append(q.Why, n)
	}
	q.Why = append(q.Why, q.Hint)
	if len(a.Always) > 0 {
		var what []string
		for _, w := range a.Always {
			what = append(what, say(w))
		}
		q.Why = append(q.Why, "· "+strings.Join(what, pick("；", "; ")))
	}
	return q
}

// unpack writes the plugins that come with the program, the first time only.
func unpack(dir string) error {
	if _, err := os.Stat(dir); err == nil {
		return renew(dir)
	}
	return fs.WalkDir(pluginsFS, "plugins", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("plugins", filepath.FromSlash(p))
		to := filepath.Join(dir, rel)
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		b, err := pluginsFS.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(to, b, 0o644)
	})
}

// news is the line in the tray menu about a new version.
func news(v update.View, chinese bool) string {
	switch {
	case v.Version == "":
		return ""
	case v.Doing == "downloading" && chinese:
		return "正在下载新版 " + v.Version
	case v.Doing == "downloading":
		return "Downloading version " + v.Version
	case chinese:
		return "有新版 " + v.Version + "，点开看"
	}
	return "Version " + v.Version + " is out, open the page"
}

// listen takes a port. After an update the version before may need a moment to
// let go of it.
func listen(addr string, wait bool) (l net.Listener, err error) {
	for until := time.Now().Add(20 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		if l, err = net.Listen("tcp", addr); err == nil || !wait || time.Now().After(until) {
			return l, err
		}
	}
}

// before is the version that this one takes over from, if it does.
var before *update.Successor

func run() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	home := filepath.Dir(exe)
	// What lies in an app belongs to its signature, and goes with it; and a
	// program put where its user cannot write, as in /opt, keeps its plugins
	// with the settings.
	if runtime.GOOS == "darwin" || !writable(home) {
		home = defaultData()
	}
	var (
		headless  = flag.Bool("headless", env("HEADLESS", "") != "", "no window and no tray icon")
		hidden    = flag.Bool("hidden", false, "never open the page by itself, not even the first time")
		dataDir   = flag.String("data", env("DATA", defaultData()), "folder for settings, tokens and logs")
		plugins   = flag.String("plugins", env("PLUGINS", filepath.Join(home, "plugins")), "plugins folder")
		mcpAddr   = flag.String("mcp-listen", env("MCP_LISTEN", "127.0.0.1:9192"), "address for MCP clients")
		adminAddr = flag.String("admin-listen", env("ADMIN_LISTEN", "127.0.0.1:9191"), "address of the management page, on this computer only")
		project   = flag.String(projectFlag, "", "open the program of this plugin in its project folder; used by the shortcut")
		showVer   = flag.Bool("version", false, "print the version")
		trial     = flag.Bool(update.TryFlag[2:], false, "used by an update: check that this version starts, and print its version")
		takesOver = flag.Bool(update.TakeOverFlag[2:], false, "used by an update: take over from the version before")
	)
	flag.Parse()
	if *trial {
		if _, err := hub.OpenStore(*dataDir); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		*showVer = true
	}
	if *showVer {
		fmt.Println(version)
		return nil
	}
	if host, _, err := net.SplitHostPort(*adminAddr); err != nil || host != "127.0.0.1" {
		return errors.New("the management page has no login yet, so --admin-listen must be 127.0.0.1:<port>")
	}
	if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		return err
	}
	keyFile := filepath.Join(*dataDir, "window.key")

	if *takesOver {
		before = update.TakeOver()
	}
	if s := desktop.Misplaced(exe); s != "" && !*headless {
		return errors.New(s)
	}
	adminL, err := listen(*adminAddr, before != nil)
	if err != nil {
		if before != nil {
			return err
		}
		if done, problem := handOver(*adminAddr, keyFile, *project); done || problem != nil {
			return problem
		}
		return fmt.Errorf("端口 %s 被别的程序占用，管理页面打不开。\n%w", *adminAddr, err)
	}
	if took, err := takeOver(*dataDir); err != nil {
		return err
	} else if took && !*headless {
		// An earlier build that starts at login would hold the ports.
		if err := desktop.MoveLoginStart(brand.EarlierLogin, []string{exe, "--hidden"}); err != nil {
			return err
		}
	}
	if !*headless {
		if err := desktop.KeepLoginStart([]string{exe, "--hidden"}); err != nil {
			return err
		}
	}
	proc.Setup()
	if err := unpack(*plugins); err != nil {
		return err
	}
	builtin, _ := fs.Sub(pluginsFS, "plugins")
	own, err := market.Own(ownFS{})
	if err != nil {
		return err
	}
	var fence hub.Fence
	if cage.Supported && !*headless {
		fence = cage.System{}
		if err := cage.Guard(); err != nil {
			return err
		}
	}
	var jobs hub.Fence // for the commands of another computer
	if cage.Usable() == nil {
		jobs = cage.System{}
	}
	var h *hub.Hub
	h, err = hub.New(hub.Options{Version: version, DataDir: *dataDir, PluginsDir: *plugins, Headless: *headless, Builtin: builtin, Own: marketFS, Reads: onlyRead, OnFiles: onFiles, Fence: fence, Jobs: jobs, Bin: map[bool]string{true: bin.Chinese, false: bin.English}[desktop.Chinese()],
		Market:    market.New(market.Options{DataDir: *dataDir, Builtin: own, Log: func(s string) { h.Log.Print(s) }}),
		Catalogue: market.NewShelf(market.Options{DataDir: *dataDir, Log: func(s string) { h.Log.Print(s) }})})
	if err != nil {
		return err
	}
	if err := h.Store().Seed(filepath.Join(home, localFile), plugin.ExpandPath); err != nil {
		return err
	}
	d := &desk{headless: *headless, quit: make(chan struct{})}
	web, _ := fs.Sub(webFS, "web")
	d.srv = admin.New(h, d, *adminAddr, web)
	if err := os.WriteFile(keyFile, []byte(d.srv.Key()), 0o600); err != nil {
		return err
	}
	whole, can := update.Whole(exe)
	updater := update.New(update.Options{Version: version, DataDir: *dataDir, Exe: whole, Can: can && desktop.Has && !*headless,
		Client: dial.Client, Prefix: func() string { return dial.Get().Prefix }, Log: h.Log.Print,
		Idle:    func() bool { return h.Idle(5*time.Minute) && !d.srv.Watched() },
		Restart: d.restart, Also: func(ctx context.Context) { h.RefreshMarket(ctx, false); h.CheckPlugins(ctx) }})
	d.srv.Update = updater
	if before != nil {
		d.srv.Resume(before.Sessions)
	}
	h.OnAsk(func(a *hub.Ask) {
		if *headless {
			return
		}
		go func() {
			answer, err := desktop.Prompt(question(a, desktop.Chinese()), a.Gone())
			if err != nil { // no window of its own here, so the page asks
				if !d.srv.Watched() {
					d.OpenPage()
				}
			} else if answer != "" {
				h.Answer(a.ID, answer)
			}
		}()
	})
	h.OnPairing(func(a pair.Asking) {
		if *headless {
			fmt.Printf("%s (%s) wants to use this computer. To allow it, run:\n  %s helper yes\nTo refuse: %s helper no\n", a.Name, a.From, os.Args[0], os.Args[0])
			return
		}
		go func() {
			answer, err := desktop.Prompt(pairQuestion(a, h.Pairing().Folder, desktop.Chinese()), nil)
			if err != nil {
				if !d.srv.Watched() {
					d.OpenPage()
				}
			} else if answer != "" {
				h.AnswerPairing(a.ID, answer == desktop.AnswerOnce)
			}
		}()
	})
	page := &http.Server{Handler: d.srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go page.Serve(cage.Listener(adminL))
	ctx, cancel := context.WithCancel(context.Background())
	var mcp sync.WaitGroup
	mcp.Go(func() { listenMCP(ctx, h, *mcpAddr) })
	mcp.Go(func() { updater.Run(ctx) })

	h.Rescan()
	h.EnsureHelpers()
	h.Autostart()
	h.StartHelper()
	end := sync.OnceFunc(func() {
		cancel()
		page.Close()
		h.Close()
		mcp.Wait()
		os.Remove(keyFile)
	})
	if *headless {
		defer end()
		d.OpenPage()
		desktop.Wait(d.quit)
		return nil
	}
	// It starts quietly and waits in the tray. Only the very first time does it
	// open the page, because a new icon there is easy to miss.
	if !*hidden && before == nil && h.Store().First() {
		d.OpenPage()
	}
	if *project != "" {
		go d.srv.Launch(*project)
	}
	desktop.Tray(desktop.TrayOptions{Open: d.OpenPage, SetLoginStart: d.SetLoginStart,
		Status: func(chinese bool) (string, bool) {
			if who, n := h.Working(); len(who) > 0 || n > 0 {
				return working(who, n, chinese), false
			}
			return status(h.Health(), chinese)
		},
		Busy:     func() bool { _, n := h.Working(); return n > 0 },
		StopJobs: func() { h.StopJobs() },
		News:     func(chinese bool) string { return news(updater.View(), chinese) },
		Last:     end,
		Ready: func() {
			if before != nil {
				before.Ready()
			}
		}}, d.quit)
	end()
	if d.plan == nil {
		return nil
	}
	settings := []string{filepath.Join(*dataDir, "config.json"), filepath.Join(*dataDir, "secrets.json")}
	manifests, _ := filepath.Glob(filepath.Join(*plugins, "*", plugin.ManifestName))
	args := slices.DeleteFunc(slices.Clone(os.Args[1:]), func(a string) bool { return a == update.TakeOverFlag || strings.HasPrefix(a, "--"+projectFlag) })
	return updater.Replace(d.plan, args, append(settings, manifests...), update.Handover{Sessions: d.srv.Sessions()})
}

// listenMCP keeps trying, because the port may be held by a program that the
// user is about to close.
func listenMCP(ctx context.Context, h *hub.Hub, addr string) {
	for {
		l, err := net.Listen("tcp", addr)
		if err == nil {
			h.SetMCP(addr, "")
			h.Log.Print("MCP on " + addr)
			s := http.Server{Handler: h.MCP(), ReadHeaderTimeout: 10 * time.Second}
			defer context.AfterFunc(ctx, func() { s.Close() })()
			s.Serve(cage.Listener(l))
			return
		}
		h.SetMCP(addr, err.Error())
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// trial is what this program does when it was started in a cage by itself, to
// see that the cage holds.
func trial() bool {
	if len(os.Args) != 3 || os.Args[1] != hub.TrialFlag {
		return false
	}
	var t hub.Trial
	if err := json.Unmarshal([]byte(os.Args[2]), &t); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	wrong, seen := t.Try()
	if len(wrong) > 0 {
		fmt.Println(strings.Join(wrong, "\n"))
		os.Exit(1)
	}
	json.NewEncoder(os.Stdout).Encode(seen)
	return true
}

func main() {
	cage.Step() // when it was started to hold another program on Linux
	if len(os.Args) > 1 && os.Args[1] == "helper" {
		if err := helperCommand(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if trial() {
		return
	}
	if len(os.Args) == 3 && os.Args[1] == pipes.Flag {
		os.Exit(pipes.Helper(os.Args[2]))
	}
	if err := run(); err != nil {
		if before != nil && before.Failed(err) {
			os.Exit(1) // the version before is told, and comes back
		}
		desktop.Alert(err.Error())
		os.Exit(1)
	}
}
