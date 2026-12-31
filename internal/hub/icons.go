package hub

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"hub.local/internal/icon"
	"hub.local/internal/market"
	"hub.local/internal/plugin"
)

// The page shows AI programs and plugins with the pictures that their makers
// gave them. What to look at is written as a list with | between, the best
// first:
//
//	ai:codex               the program on this computer
//	app:blender            the program that one of our plugins works with
//	own:hello              icon.png in the folder of a plugin that is in place
//	in:who/repo@commit/dir icon.png next to a plugin.json on GitHub
//	by:9919, by:who        what an account on GitHub shows, by number or name
//
// The page draws a tile of its own until there is one, and where there is none.
// Nothing waits for a picture.

type look struct {
	icon.Program
	stand string // a file of our page for when the program is not here
}

var aiLooks = map[string]look{
	"claude-desktop": {Program: icon.Program{Names: []string{"Claude"}}},
	"claude-code":    {Program: icon.Program{Names: []string{"Claude Code", "Claude"}, Extension: "anthropic.claude-code"}},
	"codex":          {Program: icon.Program{Names: []string{"Codex", "ChatGPT"}, Extension: "openai.chatgpt"}},
	"antigravity":    {Program: icon.Program{Names: []string{"Antigravity", "Google Antigravity", "Antigravity *"}}},
	"workbuddy":      {Program: icon.Program{Names: []string{"WorkBuddy*"}}},
	"cursor":         {Program: icon.Program{Names: []string{"Grok Build", "Cursor"}}},
	"copilot":        {Program: icon.Program{Names: []string{"Visual Studio Code", "Visual Studio Code*"}}, stand: "makers/github.svg"},
	"gemini":         {Program: icon.Program{Names: []string{"Gemini CLI"}, Extension: "google.gemini-cli-vscode-ide-companion"}},
	"codebuddy":      {Program: icon.Program{Names: []string{"CodeBuddy*"}}},
	"trae":           {Program: icon.Program{Names: []string{"Trae", "Trae *"}}},
	"qoder":          {Program: icon.Program{Names: []string{"Qoder", "QoderWork*"}}},
	"qoder-cli":      {Program: icon.Program{Names: []string{"Qoder CLI", "Qoder"}}},
	"kimi":           {Program: icon.Program{Names: []string{"Kimi Code", "Kimi"}, Extension: "moonshot-ai.kimi-code"}},
	"qwen":           {Program: icon.Program{Names: []string{"Qwen Code"}, Extension: "qwenlm.qwen-code-vscode-ide-companion"}},
	"opencode":       {Program: icon.Program{Names: []string{"OpenCode"}, Extension: "sst-dev.opencode"}, stand: "makers/opencode.svg"},
	"cherry":         {Program: icon.Program{Names: []string{"Cherry Studio"}}},
}

// The programs that plugins of our own repository work with, by plugin. Other
// authors' plugins never get these: anybody can call a plugin "slack".
var appLooks = map[string]look{
	"after-effects":   {Program: icon.Program{Names: []string{"Adobe After Effects*"}}},
	"app-sandbox":     {Program: icon.Program{Names: []string{"App Sandbox*", "AppSandbox*"}}},
	"blender":         {Program: icon.Program{Names: []string{"Blender", "Blender [0-9]*"}}},
	"chrome-devtools": {Program: icon.Program{Names: []string{"Google Chrome"}}},
	"excel":           {Program: icon.Program{Names: []string{"Excel", "Microsoft Excel*", "Excel 20*"}}},
	"feishu":          {Program: icon.Program{Names: []string{"飞书", "Feishu", "Lark"}}},
	"figma":           {Program: icon.Program{Names: []string{"Figma"}}},
	"notion":          {Program: icon.Program{Names: []string{"Notion"}}},
	"openchatcut":     {Program: icon.Program{Names: []string{"OpenChatCut*"}}},
	"photoshop":       {Program: icon.Program{Names: []string{"Adobe Photoshop 20*", "Adobe Photoshop"}}},
	"premiere-pro":    {Program: icon.Program{Names: []string{"Adobe Premiere Pro*", "Adobe Premiere 20*"}}},
	"slack":           {Program: icon.Program{Names: []string{"Slack"}}},
	"telegram":        {Program: icon.Program{Names: []string{"Telegram", "Telegram Desktop"}}},
}

// Ours whose server comes from those who made the thing itself, so that the
// picture of their account says what the plugin is for. The others would show
// the face of a stranger on "Photoshop"; our own drawing says more.
var makersOwn = []string{"chrome-devtools", "feishu", "fetch", "filesystem", "git", "github", "google-maps", "memory", "notion", "playwright", "time"}

// ourLook is for a plugin of our own repository: what it works with, or else
// who made both that and its server.
func ourLook(id, home string, account int64) string {
	var l []string
	if _, ok := appLooks[id]; ok {
		l = append(l, "app:"+id)
	}
	if !slices.Contains(makersOwn, id) {
		return strings.Join(l, "|")
	}
	if home == "" && id == "google-maps" { // a service, whose maker is there all the same
		home = "googlemaps/"
	}
	return strings.Join(append(l, avatar(home, account)...), "|")
}

func avatar(repo string, account int64) []string {
	who, _, _ := strings.Cut(repo, "/")
	switch {
	case account > 0:
		return []string{"by:" + strconv.FormatInt(account, 10)}
	case loginRe.MatchString(who):
		return []string{"by:@" + who}
	}
	return nil
}

func listingLook(l *market.Listing) string {
	if l.Repo == market.Ours {
		return ourLook(path.Base(l.Path), l.Home(), l.Account)
	}
	var out []string
	if l.Commit != "" {
		out = append(out, "in:"+l.Key()[:len(l.Repo)]+"@"+l.Commit+"/"+l.Path)
	}
	return strings.Join(append(out, avatar(l.Repo, l.Account)...), "|")
}

// entryLook goes by the account that made the entry. The repository that it
// names may be somebody else's, whose picture it must not borrow.
func entryLook(name, repo string, sure bool, account int64) string {
	if sure {
		return strings.Join(avatar(repo, account), "|")
	}
	if who, ok := strings.CutPrefix(name, "io.github."); ok {
		return strings.Join(avatar(who, 0), "|")
	}
	return ""
}

// pluginLook is for one that is in place.
func (h *Hub) pluginLook(p *plugin.Plugin, s *Source) string {
	at, _ := h.from(p.ID)
	l := market.Listing{Repo: at}
	if a, dir, ok := market.Split(at); ok {
		if l = (market.Listing{Repo: a, Path: dir, Plugin: p.Manifest}); strings.EqualFold(a, market.Ours) {
			return ourLook(path.Base(dir), market.Repository(p.Homepage), 0)
		}
	}
	out := []string{"own:" + p.ID}
	if s != nil && s.Kind == registered {
		if e := entryLook(s.URL, "", false, 0); e != "" {
			out = append(out, e)
		}
	} else if at != "" {
		out = append(out, avatar(l.Repo, 0)...)
	}
	return strings.Join(out, "|")
}

const (
	webFor     = 30 * 24 * time.Hour // before a picture from GitHub is loaded again
	noneFor    = 24 * time.Hour      // before one that was not there is asked for again
	failedFor  = 5 * time.Minute     // before GitHub is asked again when it did not answer
	hereFor    = 10 * time.Minute    // before the programs here are looked through again
	mostIcons  = 400                 // in one question, and
	mostInMind = 2000                // kept in memory
)

type picture struct {
	src   string // for the page; empty when there is none
	until time.Time
}

type icons struct {
	mu   sync.Mutex
	have map[string]picture
	busy map[string]bool
	slot chan struct{} // for GitHub
	here sync.Mutex    // one look through the programs at a time

	look func([]icon.Program, func(int, []byte)) // changed by tests
	get  func(context.Context, string) ([]byte, error)
}

func newIcons() *icons {
	return &icons{have: map[string]picture{}, busy: map[string]bool{}, slot: make(chan struct{}, 6), look: icon.Look, get: icon.Get}
}

var (
	loginRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)
	insideR = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100})@([0-9a-f]{40}|[0-9a-f]{64})/(.*)$`)
)

// webAddress is where a picture is on GitHub.
func webAddress(what string) (string, bool) {
	kind, v, _ := strings.Cut(what, ":")
	switch kind {
	case "by":
		if who, ok := strings.CutPrefix(v, "@"); ok {
			return "https://github.com/" + who + ".png?size=" + strconv.Itoa(icon.Side), loginRe.MatchString(who)
		}
		n, err := strconv.ParseInt(v, 10, 64)
		return fmt.Sprintf("https://avatars.githubusercontent.com/u/%d?s=%d&v=4", n, icon.Side), err == nil && n > 0
	case "in":
		m := insideR.FindStringSubmatch(v)
		if m == nil || path.Clean("/"+m[3]) != "/"+m[3] || strings.ContainsAny(m[3], `?#%\`) {
			return "", false
		}
		return market.Raw + "/" + m[1] + "/" + m[2] + path.Join("/"+m[3], "icon.png"), true
	}
	return "", false
}

// Icons gives the pictures that are here, by what was asked for, and says
// whether more are on their way.
func (h *Hub) Icons(ask []string) (out map[string]string, more bool) {
	x := h.icons
	out = map[string]string{}
	var here, web []string
	x.mu.Lock()
	defer x.mu.Unlock()
	for _, k := range ask[:min(len(ask), mostIcons)] {
		out[k] = ""
		for _, what := range strings.Split(k, "|") {
			p, known := x.have[what]
			address, onWeb := webAddress(what)
			if !known && onWeb {
				if p = h.kept(what); p.src != "" {
					x.have[what], known = p, true
				}
			}
			if (!known || time.Now().After(p.until)) && !x.busy[what] {
				if onWeb {
					web, x.busy[what] = append(web, what, address), true
				} else if h.local(what) != nil {
					here, x.busy[what] = append(here, what), true
				}
			}
			if p.src != "" {
				out[k] = p.src
				break
			}
			if !known && x.busy[what] { // the next best has to wait for this answer
				more = true
				break
			}
		}
	}
	if len(here) > 0 {
		go h.lookHere(here)
	}
	for i := 0; i < len(web); i += 2 {
		go h.lookOut(web[i], web[i+1])
	}
	return out, more
}

// local gives the way to a picture on this computer, if what means one.
func (h *Hub) local(what string) func() (icon.Program, string) {
	kind, id, _ := strings.Cut(what, ":")
	switch kind {
	case "ai", "app":
		l, ok := map[string]map[string]look{"ai": aiLooks, "app": appLooks}[kind][id]
		if !ok {
			return nil
		}
		return func() (icon.Program, string) {
			p := l.Program
			if id == "claude-code" && runtime.GOOS == "windows" { // the program itself has one
				if exe, err := exec.LookPath("claude.exe"); err == nil {
					p.Files = append(p.Files, exe)
				}
				p.Files = append(p.Files, filepath.Join(h.place().Home, ".local", "bin", "claude.exe"))
			}
			if id == "blender" && kind == "app" { // often a portable one
				if v := h.store.Plugin(id).Project; v != nil && v.Program != "" {
					p.Files = append(p.Files, v.Program)
				}
			}
			return p, l.stand
		}
	case "own":
		if r, err := h.runner(id); err == nil {
			r.mu.Lock()
			dir := r.plug.Dir
			r.mu.Unlock()
			return func() (icon.Program, string) { return icon.Program{Own: filepath.Join(dir, "icon.png")}, "" }
		}
	}
	return nil
}

func (h *Hub) lookHere(ask []string) {
	h.icons.here.Lock()
	defer h.icons.here.Unlock()
	var list []icon.Program
	var stand []string
	for _, what := range ask {
		p, s := icon.Program{}, ""
		if f := h.local(what); f != nil {
			p, s = f()
		}
		list, stand = append(list, p), append(stand, s)
	}
	h.icons.look(list, func(i int, b []byte) {
		p := picture{stand[i], time.Now().Add(hereFor)}
		if b != nil {
			p.src = asText(b)
		}
		h.icons.keep(ask[i], p)
	})
}

func (h *Hub) lookOut(what, address string) {
	x := h.icons
	x.slot <- struct{}{}
	defer func() { <-x.slot }()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := x.get(ctx, address)
	if err == nil {
		f := h.iconFile(what)
		os.MkdirAll(filepath.Dir(f), 0o700)
		if os.WriteFile(f+".tmp", b, 0o600) == nil {
			os.Rename(f+".tmp", f)
		}
		x.keep(what, picture{asText(b), time.Now().Add(webFor)})
		return
	}
	x.mu.Lock()
	p := x.have[what] // an old one is better than none
	x.mu.Unlock()
	if p.until = time.Now().Add(failedFor); errors.Is(err, icon.ErrNone) {
		p.until = time.Now().Add(noneFor)
	}
	x.keep(what, p)
}

func (x *icons) keep(what string, p picture) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if len(x.have) > mostInMind { // those from GitHub are on the disk too
		clear(x.have)
	}
	x.have[what] = p
	delete(x.busy, what)
}

func asText(b []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
}

func (h *Hub) iconsDir() string { return filepath.Join(h.opt.DataDir, "icons") }
func (h *Hub) iconFile(what string) string {
	return filepath.Join(h.iconsDir(), fmt.Sprintf("%x.png", sha256.Sum256([]byte(what)))[8:])
}

// kept is a picture from an earlier day.
func (h *Hub) kept(what string) picture {
	f := h.iconFile(what)
	s, err := os.Stat(f)
	if err != nil {
		return picture{}
	}
	b, err := os.ReadFile(f)
	if err != nil || len(b) == 0 {
		return picture{}
	}
	return picture{asText(b), s.ModTime().Add(webFor)}
}

// tidyIcons takes away the pictures that nobody has loaded for a long time.
func (h *Hub) tidyIcons() {
	files, _ := os.ReadDir(h.iconsDir())
	for _, f := range files {
		if i, err := f.Info(); err == nil && time.Since(i.ModTime()) > 3*webFor {
			os.Remove(filepath.Join(h.iconsDir(), f.Name()))
		}
	}
}
