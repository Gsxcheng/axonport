package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"hub.local/internal/brand"
	"hub.local/internal/bridge"
	"hub.local/internal/cage"
	"hub.local/internal/dial"
	"hub.local/internal/plugin"
	"hub.local/internal/proc"
)

// State of a plugin, as the interface shows it.
type State string

const (
	Stopped  State = "stopped"
	Starting State = "starting"
	Running  State = "running"
	Waiting  State = "waiting"  // for a program the user opens
	Retrying State = "retrying" // it ended by itself
	Failed   State = "failed"
)

const (
	initTimeout = 15 * time.Minute // a first start may download a lot
	portTimeout = 3 * time.Minute
	maxFailures = 5
)

// runner keeps one plugin going. Each start gets a goroutine of its own, so
// what happens to one plugin does not touch another.
type runner struct {
	h   *Hub
	log *Log

	mu      sync.Mutex
	plug    *plugin.Plugin
	state   State
	detail  string // code for the interface, see detail* below
	arg     string // what goes with it
	since   time.Time
	own     bool          // we started the program ourselves
	tools   []bridge.Tool // the last list, kept after the plugin stops
	extra   []string      // other names the gate asks about
	backend bridge.Backend
	cage    cage.ID       // that its program was started in, if any
	changed chan struct{} // closes on the next change of state
	cancel  context.CancelFunc
	ended   chan struct{}
}

// waitErr means that nothing is wrong, but a program is not open yet.
type waitErr struct{ detail, arg string }

func (w *waitErr) Error() string { return w.detail + ": " + w.arg }

func newRunner(h *Hub, p *plugin.Plugin) *runner {
	return &runner{h: h, plug: p, state: Stopped, since: time.Now(), changed: make(chan struct{}),
		log: NewLog(filepath.Join(h.opt.DataDir, "logs"), p.ID)}
}

func (r *runner) dir() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.plug.Dir
}

func (r *runner) id() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.plug.ID
}

func (r *runner) name() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.plug.Name
}

// on says whether it runs or tries to.
func (r *runner) on() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cancel != nil
}

// inCage notes which cage the program was started in, empty for none.
func (r *runner) inCage(c cage.ID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cage = c
}

func (r *runner) set(s State, detail, arg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.state != s {
		r.since = time.Now()
	}
	if (r.state == Running) != (s == Running) {
		defer r.h.other.Fire()
	}
	r.state, r.detail, r.arg = s, detail, arg
	close(r.changed)
	r.changed = make(chan struct{})
}

// start begins with the plugin as it is on disk now.
func (r *runner) start(p *plugin.Plugin) {
	r.mu.Lock()
	if r.cancel != nil {
		r.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.plug, r.cancel, r.ended = p, cancel, make(chan struct{})
	ended := r.ended
	r.mu.Unlock()
	r.set(Starting, "", "")
	r.log.Print("── start " + p.Name + " " + p.Version)
	go func() {
		defer close(ended)
		r.loop(ctx, p)
	}()
}

func (r *runner) stop() { r.halt(Stopped) }

// halt ends it. When it starts again at once the next state is Starting, and
// callers wait instead of being told that it is off.
func (r *runner) halt(next State) {
	r.mu.Lock()
	cancel, ended := r.cancel, r.ended
	r.mu.Unlock()
	if cancel == nil {
		return
	}
	r.h.drop(r.plug.ID, "")
	cancel()
	<-ended
	r.mu.Lock()
	r.cancel = nil
	r.mu.Unlock()
	r.set(next, "", "")
	r.log.Print("── stopped")
}

func (r *runner) loop(ctx context.Context, p *plugin.Plugin) {
	failures := 0
	for {
		began := time.Now()
		err := r.once(ctx, p)
		if ctx.Err() != nil {
			return
		}
		var w *waitErr
		var nr *plugin.NotReady
		switch {
		case errors.As(err, &nr):
			w = &waitErr{"file", nr.Path}
			fallthrough
		case errors.As(err, &w):
			r.set(Waiting, w.detail, w.arg)
			failures = 0
			if !sleep(ctx, 3*time.Second) {
				return
			}
			continue
		}
		if time.Since(began) > time.Minute {
			failures = 0
		}
		failures++
		var se *settingErr
		wrong := errors.As(err, &se) || errors.Is(err, proc.ErrNotFound) // trying again would not help
		if last := r.log.Last(); last != "" && !wrong {
			err = fmt.Errorf("%w: %s", err, last)
		}
		r.log.Print("── ended: " + err.Error())
		if wrong || failures >= maxFailures {
			detail, arg := "error", err.Error()
			if errors.Is(err, proc.ErrNotFound) {
				detail = "command"
			} else if errors.As(err, &se) {
				detail, arg = se.detail, se.arg
			}
			r.set(Failed, detail, arg)
			// Leave the loop but stay "wanted", so that stop and start still work.
			<-ctx.Done()
			return
		}
		r.set(Retrying, "error", err.Error())
		if !sleep(ctx, time.Duration(1<<failures)*time.Second) {
			return
		}
		r.set(Starting, "", "")
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// settingErr means the user has to change a setting: one that is empty, or a
// folder that does not exist.
type settingErr struct{ detail, arg string }

func (e *settingErr) Error() string {
	if e.detail == "folder" {
		return "folder does not exist: " + e.arg
	}
	if e.detail == "project" {
		return "not started, because the project folder does not hold it: " + e.arg
	}
	return "a setting is missing: " + e.arg
}

func (r *runner) vars(p *plugin.Plugin) (plugin.Vars, error) {
	v := plugin.Vars{Dir: p.Dir, Data: filepath.Join(r.h.opt.DataDir, "data", p.ID), Defaults: map[string]string{}}
	var keys []string
	for _, s := range p.Settings {
		keys = append(keys, s.Key)
		v.Defaults[s.Key] = s.Default
	}
	got, err := r.h.store.Settings(p.ID, keys)
	if err != nil {
		return v, err
	}
	v.Settings = got
	for _, s := range p.Settings {
		if s.Secret {
			r.log.Hide(got[s.Key])
		}
		if s.Required && got[s.Key] == "" && s.Default == "" && !(s.Key == folderSetting && r.h.heldIn(p) != nil) {
			return v, &settingErr{"setting", s.Key}
		}
	}
	return v, nil
}

// once starts the plugin and returns when the connection to it is over.
func (r *runner) once(ctx context.Context, p *plugin.Plugin) error {
	r.inCage("")
	for _, n := range p.Needs {
		if _, err := proc.Look(n.Command); err != nil {
			return fmt.Errorf("%w: %s", err, n.Command)
		}
	}
	v, err := r.vars(p)
	if err != nil {
		return err
	}
	if p.Transport == "stdio" {
		b, err := r.openStdio(ctx, p, v)
		if err != nil {
			return err
		}
		return r.serve(ctx, p, b, true, nil)
	}
	var pr *proc.Proc
	defer func() {
		if pr != nil {
			pr.Stop(3 * time.Second)
		}
	}()
	for {
		b, started, err := r.openHTTP(ctx, p, v, pr)
		if started != nil {
			pr = started
		}
		if err != nil {
			return err
		}
		began := time.Now()
		err = r.serve(ctx, p, b, pr != nil, pr)
		// A lost session is no reason to restart the program behind it.
		if !errors.Is(err, bridge.ErrStale) || time.Since(began) < 2*time.Second || ended(pr) {
			return err
		}
		r.log.Print("── reconnecting")
		r.set(Starting, "", "")
	}
}

func ended(pr *proc.Proc) bool {
	if pr == nil {
		return false
	}
	select {
	case <-pr.Done():
		return true
	default:
		return false
	}
}

// serve offers an open connection to callers until it is over.
func (r *runner) serve(ctx context.Context, p *plugin.Plugin, b bridge.Backend, own bool, pr *proc.Proc) error {
	defer b.Close()
	lctx, cancel := context.WithTimeout(ctx, time.Minute)
	tools, err := bridge.ListTools(lctx, b)
	cancel()
	if err != nil {
		return err
	}
	shown := tools[:0]
	for _, t := range tools {
		if p.ToolAllowed(t.Name) {
			shown = append(shown, t)
		}
	}
	r.mu.Lock()
	r.backend, r.tools, r.own, r.extra = b, shown, own, extras(b.Info())
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.backend, r.own = nil, false
		r.mu.Unlock()
	}()
	r.log.Print(fmt.Sprintf("── ready, %d tools", len(shown)))
	r.set(Running, "", "")
	var gone <-chan struct{}
	if pr != nil {
		gone = pr.Done()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-gone:
		return fmt.Errorf("the program ended (%v)", pr.Err())
	case <-b.Done():
		if err := b.Err(); err != nil {
			return err
		}
		return bridge.ErrClosed
	}
}

func extras(info json.RawMessage) (out []string) {
	var i struct {
		Capabilities map[string]json.RawMessage `json:"capabilities"`
	}
	json.Unmarshal(info, &i)
	if _, ok := i.Capabilities["resources"]; ok {
		out = append(out, bridge.ReadResource)
	}
	if _, ok := i.Capabilities["prompts"]; ok {
		out = append(out, bridge.GetPrompt)
	}
	return out
}

func (r *runner) spec(p *plugin.Plugin, v plugin.Vars) (proc.Spec, error) {
	if pr := r.h.heldIn(p); pr != nil {
		s, err := r.h.heldSpec(p, pr, v, dial.Env())
		if err != nil {
			return s, &settingErr{"project", err.Error()}
		}
		r.inCage(pr.Cage)
		s.Stderr = r.log
		return s, nil
	}
	c, err := v.ExpandCommand(*p.Run)
	if err != nil {
		return proc.Spec{}, err
	}
	if info, err := os.Stat(c.Cwd); err != nil || !info.IsDir() {
		return proc.Spec{}, &settingErr{"folder", c.Cwd}
	}
	env := dial.Env() // what the plugin says itself comes first
	if r.h.store.Plugin(p.ID).Project != nil && r.h.projectable(p.ID) {
		tmp := r.h.exchange(p.ID, r.h.store.Plugin(p.ID).Project) // Blender can write nowhere else but in the project
		if err := os.MkdirAll(tmp, 0o700); err != nil {
			return proc.Spec{}, err
		}
		env["TEMP"], env["TMP"], env["TMPDIR"] = tmp, tmp, tmp
	}
	maps.Copy(env, c.Env)
	return proc.Spec{Command: c.Command, Args: c.Args, Dir: c.Cwd, Env: env, Stderr: r.log}, nil
}

func (r *runner) openStdio(ctx context.Context, p *plugin.Plugin, v plugin.Vars) (bridge.Backend, error) {
	s, err := r.spec(p, v)
	if err != nil {
		return nil, err
	}
	pr, err := proc.Start(s)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", err, s.Command)
	}
	ictx, cancel := context.WithTimeout(ctx, initTimeout)
	defer cancel()
	b, err := bridge.OpenStdio(ictx, pr, r.h.opt.Version, r.log.Print)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// openHTTP connects to a server that is already there, or starts it first. The
// program it returns is the caller's to stop, also when there is an error.
func (r *runner) openHTTP(ctx context.Context, p *plugin.Plugin, v plugin.Vars, pr *proc.Proc) (bridge.Backend, *proc.Proc, error) {
	if paired(p) {
		b, err := r.h.openPair(ctx, p)
		return b, nil, err
	}
	addr := func() (string, string, error) {
		u, err := v.Expand(p.HTTP.URL)
		if err != nil {
			return "", "", err
		}
		x, err := url.Parse(u)
		if err != nil || (x.Scheme != "http" && x.Scheme != "https") || x.Hostname() == "" {
			return "", "", fmt.Errorf("http.url is not an address: %s", u)
		}
		if ip := net.ParseIP(x.Hostname()); x.Scheme == "http" && x.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return "", "", errors.New("http.url must be https unless it is on this computer")
		}
		port := x.Port()
		if port == "" {
			port = map[string]string{"http": "80", "https": "443"}[x.Scheme]
		}
		return u, net.JoinHostPort(x.Hostname(), port), nil
	}
	target, host, err := addr()
	var nr *plugin.NotReady
	held := r.h.heldIn(p)
	if err == nil && held != nil && pr == nil && Listening(host) {
		return nil, nil, &settingErr{"project", "something else uses " + host + " already, so the program cannot be started in the folder"}
	}
	if err != nil && !(p.Run != nil && errors.As(err, &nr)) {
		return nil, nil, err
	}
	if err != nil || (!Listening(host) && pr == nil) {
		if p.Run == nil {
			return nil, nil, &waitErr{"port", host}
		}
		s, err := r.spec(p, v)
		if err != nil {
			return nil, nil, err
		}
		s.Stdout = r.log
		if pr, err = proc.Start(s); err != nil {
			return nil, nil, fmt.Errorf("%w: %s", err, s.Command)
		}
		deadline := time.Now().Add(portTimeout)
		if held != nil {
			deadline = deadline.Add(2 * portTimeout) // everything is downloaded once more
		}
		for {
			select {
			case <-ctx.Done():
				return nil, pr, ctx.Err()
			case <-pr.Done():
				return nil, pr, fmt.Errorf("the program ended before it opened its port (%v)", pr.Err())
			case <-time.After(500 * time.Millisecond):
			}
			if target, host, err = addr(); err == nil && Listening(host) {
				break
			}
			if time.Now().After(deadline) {
				return nil, pr, fmt.Errorf("nothing listens on %s", host)
			}
		}
	}
	if held != nil {
		_, port, _ := net.SplitHostPort(host)
		n, _ := strconv.Atoi(port)
		if who, err := r.h.opt.Fence.Port(held.Cage, n); err != nil || who != cage.Inside {
			return nil, pr, &settingErr{"project", "the program that answers at " + host + " is not the one in the folder"}
		}
	}
	headers, err := v.ExpandMap(p.HTTP.Headers)
	if err != nil {
		return nil, pr, err
	}
	for k, h := range headers {
		if !strings.EqualFold(k, "Host") {
			r.log.Hide(h, strings.TrimPrefix(h, "Bearer "))
		}
	}
	ictx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	b, err := bridge.OpenRemote(ictx, target, headers, p.HTTP.RenewOn, r.h.opt.Version)
	if err != nil {
		if pr == nil && errors.Is(err, bridge.ErrStale) && !Listening(host) {
			return nil, nil, &waitErr{"port", host}
		}
		return nil, pr, err
	}
	go b.Watch(host, Listening)
	return b, pr, nil
}

// How long a caller waits for a plugin that is starting. Proxies drop a silent
// request after about 100 s; one that shows signs of life may take longer, but
// the program on the other side gives up at some point as well.
const (
	startQuick = 25 * time.Second
	startSlow  = 2 * time.Minute
)

// get returns the open connection. While the plugin is starting it waits rather
// than turning the caller away.
func (r *runner) get(ctx context.Context, quick bool) (bridge.Backend, error) {
	wait := startSlow
	if quick {
		wait = startQuick
	}
	deadline := time.After(wait)
	for {
		r.mu.Lock()
		b, state, changed, name, arg := r.backend, r.state, r.changed, r.plug.Name, r.arg
		r.mu.Unlock()
		if b != nil && state == Running {
			select {
			case <-b.Done():
			default:
				return b, nil
			}
		}
		if state == Stopped || state == Failed {
			return nil, fmt.Errorf("%s is not running. Start it in %s on that computer", name, brand.Name)
		}
		if state == Waiting {
			return nil, fmt.Errorf("%s is not open on that computer (waiting for %s)", name, arg)
		}
		select {
		case <-changed:
		case <-time.After(200 * time.Millisecond):
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline:
			return nil, fmt.Errorf("%s is still starting on that computer, and a first start downloads a lot. Nothing was done. Try again in a minute", name)
		}
	}
}

// Listening says whether something accepts connections at an address.
func Listening(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}
