package hub

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"hub.local/internal/bridge"
	"hub.local/internal/plugin"
	"hub.local/internal/review"
)

const (
	maxKinds  = 8 // in one yes; more would be more than anyone reads
	maxKnown  = 200
	maxMade   = 5000
	maxReason = 80 // characters of what an AI says about its call
)

// Known is something that the user allowed for good.
type Known struct {
	Kind string      `json:"kind"`
	What plugin.Text `json:"what"`
}

func label(kind string) plugin.Text {
	t := review.Label(kind)
	for l := range t {
		t[l] = plain(t[l])
	}
	return t
}

func (h *Hub) disk(id string) review.Disk {
	exe, _ := os.Executable()
	return review.Disk{Avoid: []string{h.opt.DataDir, h.opt.PluginsDir}, Program: exe, Made: func(k string) bool { return h.made.has(id, k) }}
}

// look says what in a call needs the user's yes, what it comes to in everyday
// words, and what files it writes.
func (h *Hub) look(p *plugin.Plugin, ru plugin.Rule, c bridge.Call) (found []review.Finding, sum review.Summary, writes []review.Write) {
	call := review.Finding{Kind: "call", Zh: "这个工具每次用都要你同意", En: "this tool needs your yes each time", Act: review.Uses, What: c.Name}
	var long []review.Act
	rest := slices.Sorted(maps.Keys(c.Args))
	switch {
	case ru.Level == plugin.Allow: // it has other arguments than the plugin's author had in mind
		rest = slices.DeleteFunc(rest, func(k string) bool { return slices.Contains(ru.Only, k) })
	case ru.Shell != "" && (ru.Level == plugin.Ask || ru.Level == plugin.Auto):
		cmd, ok := c.Args[ru.Shell].(string)
		if !ok {
			found = []review.Finding{{Zh: "命令不是一段文字", En: "the command is not a text", Act: review.Garbled}}
			return found, review.Plainly(found, nil), nil
		}
		r := review.Shell(cmd)
		if ru.Level == plugin.Ask {
			return []review.Finding{{Zh: "这个工具设成了每次都问你", En: "this tool is set to ask each time"}}, review.Plainly(r.Findings, nil), nil
		}
		found = r.Findings
		rest = slices.DeleteFunc(rest, func(k string) bool { return k == ru.Shell || slices.Contains(ru.Claims, k) })
		for _, k := range rest {
			found = append(found, review.Finding{Kind: "arg:" + k, Zh: "带了参数 " + plain(k), En: "it has the argument " + plain(k), Act: review.Argument, What: k})
		}
		if sum = review.Plainly(found, nil); paired(p) {
			sum = review.Held(sum)
		}
		return found, sum, nil
	case ru.Level == plugin.Ask && ru.Code != "":
		// The user wants to see all code, so none can be allowed for good.
		code, _ := c.Args[ru.Code].(string)
		r := review.Python(code, h.disk(p.ID))
		return []review.Finding{{Zh: "这个工具设成了每次都问你", En: "this tool is set to ask each time"}}, review.Plainly(r.Findings, r.Long), nil
	case ru.Level == plugin.Ask || ru.Code == "":
		found = []review.Finding{call}
		return found, review.Plainly(found, nil), nil
	default:
		code, ok := c.Args[ru.Code].(string)
		if _, there := c.Args[ru.Code]; there && !ok {
			found = []review.Finding{{Zh: "代码不是一段文字", En: "the code is not a text", Act: review.Garbled}}
			return found, review.Plainly(found, nil), nil
		}
		r := review.Python(code, h.disk(p.ID))
		found, writes, long = r.Findings, r.Writes, r.Long
		rest = slices.DeleteFunc(rest, func(k string) bool { return k == ru.Code || slices.Contains(ru.Claims, k) })
	}
	for _, k := range rest {
		f := review.Finding{Kind: "arg:" + k, Zh: "带了参数 " + plain(k), En: "it has the argument " + plain(k), Act: review.Argument, What: k}
		if len(k) > 60 || plain(k) != k {
			f.Kind = ""
		}
		found = append(found, f)
	}
	return found, review.Plainly(found, long), writes
}

// first is the beginning of a text on one line.
func first(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return string(r)
}

// tidy keeps characters that do not show, or that turn text around, out of the
// window: names in it come from code.
func tidy(t map[string]string) plugin.Text {
	out := plugin.Text{}
	for l, v := range t {
		out[l] = plain(v)
	}
	return out
}

func tidyAll(l []map[string]string) (out []plugin.Text) {
	for _, t := range l {
		out = append(out, tidy(t))
	}
	return out
}

func question(note plugin.Text, left []review.Finding, sum review.Summary, c bridge.Call) *Ask {
	a := &Ask{Note: note, Level: sum.Level, Unsure: sum.Unsure, Do: tidyAll(sum.Do), Files: tidy(sum.Files), Net: tidy(sum.Net), Care: tidyAll(sum.Care), Reason: first(plain(c.Reason), maxReason)}
	a.Tooled = slices.ContainsFunc(left, func(f review.Finding) bool { return f.Kind == "call" || strings.HasPrefix(f.Kind, "arg:") })
	for i, f := range left {
		if len(left) > maxKinds && i == maxKinds-1 {
			a.Why = append(a.Why, plugin.Text{"zh": "还有别的，看下面的内容", "en": "and more, see below"})
			break
		}
		t := plugin.Text(f.Text())
		for l := range t {
			t[l] = plain(t[l])
		}
		a.Why = append(a.Why, t)
	}
	if len(left) > maxKinds || slices.ContainsFunc(left, func(f review.Finding) bool { return f.Kind == "" }) {
		return a
	}
	for _, f := range left {
		if !slices.Contains(a.kinds, f.Kind) {
			a.kinds = append(a.kinds, f.Kind)
			a.Always = append(a.Always, label(f.Kind))
			a.Often = append(a.Often, tidy(review.Often(f.Kind)))
		}
	}
	return a
}

func covered(kinds, known []string) bool {
	return !slices.ContainsFunc(kinds, func(k string) bool {
		return !slices.ContainsFunc(known, func(have string) bool { return review.Covers(have, k) })
	})
}

// remember keeps kinds for a tool. Only an answer in the window or on the page
// of this computer leads here.
func (h *Hub) remember(id, tool string, kinds []string) error {
	return h.store.Update(id, func(c *PluginConfig) {
		next := maps.Clone(c.Always) // Plugin hands out the old map, so replace it
		if next == nil {
			next = map[string][]string{}
		}
		l := slices.Clone(next[tool])
		for _, k := range kinds {
			if !covered([]string{k}, l) {
				l = append(l, k)
			}
		}
		next[tool] = l[max(0, len(l)-maxKnown):]
		c.Always = next
	})
}

// Forget takes back a yes for good; an empty kind takes back all of the tool's.
func (h *Hub) Forget(id, tool, kind string) error {
	if !h.Has(id) {
		return errors.New("no such plugin")
	}
	return h.store.Update(id, func(c *PluginConfig) { c.Always = without(c.Always, tool, kind) })
}

func without(m map[string][]string, tool, kind string) map[string][]string {
	next := map[string][]string{}
	for t, l := range m {
		if t == tool || tool == otherTools {
			l = slices.DeleteFunc(slices.Clone(l), func(k string) bool { return kind == "" || k == kind })
		}
		if len(l) > 0 {
			next[t] = l
		}
	}
	return next
}

// note tells the model how to write code that needs no window.
func (h *Hub) note(r *runner, from Connection) string {
	r.mu.Lock()
	p := r.plug
	r.mu.Unlock()
	c := h.store.Plugin(p.ID)
	var tools, dirs []string
	for _, x := range p.Access {
		for _, t := range x.Tools {
			if x.Code == "" || strings.ContainsAny(t, "*?[") || rule(p, c, t).Level != plugin.Auto {
				continue
			}
			tools = append(tools, t)
			for _, k := range c.Always[t] {
				if d, ok := strings.CutPrefix(k, "write:"); ok {
					dirs = append(dirs, d)
				}
			}
		}
	}
	if len(tools) == 0 {
		return h.heldNote(p)
	}
	s := "Code for " + strings.Join(tools, ", ") + " is read before it runs. Code that only works in the open scene runs at once. " +
		"Files, programs, network, installs, unknown modules, and code or names that are put together at run time wait for the user, so leave them out where you can. " +
		"Write each file path in full in the code and keep to one output folder. A file that is already there is never written over without asking, " +
		"so save under a new name with bpy.ops.wm.save_as_mainfile and not with save_mainfile. " +
		"Send the code itself instead of running a script that is stored in the .blend or in a file: the window tells the user what the code does, and it cannot see into a stored script, so it has to call it dangerous."
	if from.Handed {
		s += " On this connection the user leaves the review of ordinary calls to your own program: new files, reading files, opening a model, baking and rendering run without a window here. " +
			"Deleting or writing over files, programs, installs, network, passwords and whatever cannot be read still wait for the user."
	}
	if c.Project != nil && h.projectable(p.ID) {
		s += " The user keeps this work in one project folder: " + c.Project.Folder + ". Save everything there and nowhere else, with full paths. " +
			"When Blender was started in that folder, " + holder() + " itself refuses to write anywhere else" + about(c.Project) + ", and in return code runs there without a window, also when it changes or deletes files in the folder; " +
			"only network, installs and passwords still wait for the user. If something outside is refused, do not look for another way: tell the user which file is needed, and they can copy it into the folder. " +
			"Keep originals that the user put there: work on a copy with another name."
	}
	if len(dirs) > 0 {
		s += " New files may go to: " + strings.Join(dirs, "; ") + "."
	}
	return s
}

// made remembers which files came from calls that were allowed here, and when
// they were last written that way. Only those may be written over without
// asking, and only while nobody else has changed them.
type made struct {
	path string
	mu   sync.Mutex
	list map[string]map[string]int64 // plugin, file, time of its last change in ns; 0 is not known
}

func openMade(dir string) *made {
	m := &made{path: filepath.Join(dir, "made.json")}
	if readJSON(m.path, &m.list) != nil || m.list == nil {
		m.list = map[string]map[string]int64{} // then every file counts as the user's
	}
	return m
}

func changed(key string) int64 {
	i, err := os.Lstat(filepath.FromSlash(key))
	if err != nil {
		return 0
	}
	return i.ModTime().UnixNano()
}

func (m *made) has(id, key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	at, ok := m.list[id][key]
	return ok && (at == 0 || at == changed(key))
}

// writing is what a call is about to write.
type writing struct {
	id   string
	keys []string // files with a full name that are new, or on the list
	some []review.Write
	old  map[string]bool // files that fit one of some and were there before, not on the list
}

func (m *made) before(id string, writes []review.Write) writing {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := writing{id: id, old: map[string]bool{}}
	for _, x := range writes {
		if x.More {
			w.some = append(w.some, x)
			for _, k := range (review.Disk{}).Matching(x.Path, x.End) {
				if _, ok := m.list[id][k]; !ok {
					w.old[k] = true
				}
			}
			continue
		}
		k := review.Key(x.Path)
		_, ok := m.list[id][k]
		if _, err := os.Lstat(x.Path); ok || errors.Is(err, os.ErrNotExist) {
			w.keys = append(w.keys, k)
		}
	}
	return w
}

// after puts what the call has written on the list, with its time.
func (m *made) after(w writing) {
	keys := w.keys
	for _, x := range w.some {
		for _, k := range (review.Disk{}).Matching(x.Path, x.End) {
			if !w.old[k] {
				keys = append(keys, k)
			}
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.list[w.id]
	if l == nil || len(l) > maxMade {
		l = map[string]int64{}
	}
	n := 0
	for _, k := range keys {
		if at := changed(k); at != 0 { // a file that the call did not write after all stays off
			l[k] = at
			n++
		}
	}
	if n > 0 {
		m.list[w.id] = l
		writeJSON(m.path, m.list)
	}
}
