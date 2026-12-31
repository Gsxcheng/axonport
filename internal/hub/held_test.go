package hub

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"hub.local/internal/plugin"
)

func (r *rig) box(id string) *ProjectView {
	r.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if v := r.view(id).Project; v == nil || v.Busy == "" {
			return v
		}
	}
	r.Fatal("it is never done")
	return nil
}

func TestHoldable(t *testing.T) {
	r, _, dir := projectRig(t)
	for id, c := range map[string]struct {
		why    string
		change func(*plugin.Manifest)
	}{
		"plain": {"", func(*plugin.Manifest) {}},
		"below": {"", func(m *plugin.Manifest) { m.Run.Cwd = "server" }},
		"dir":   {"", func(m *plugin.Manifest) { m.Run.Cwd = "${dir}/server" }},
		"connects": {whyConnects, func(m *plugin.Manifest) {
			m.Run, m.Transport, m.HTTP = nil, "http", &plugin.HTTP{URL: "http://127.0.0.1:9/mcp"}
		}},
		"set": {whyAway, func(m *plugin.Manifest) {
			m.Run.Cwd, m.Settings = "${set:folder}", []plugin.Setting{{Key: "folder"}}
		}},
		"up":   {whyAway, func(m *plugin.Manifest) { m.Run.Cwd = "../elsewhere" }},
		"home": {whyAway, func(m *plugin.Manifest) { m.Run.Cwd = "~/tool" }},
	} {
		r.add(id, c.change)
		v := r.view(id).Project
		if v == nil || v.Why != c.why || v.Kind != "plugin" || v.State != "none" {
			t.Errorf("%s: %+v", id, v)
		}
		if err := r.h.SetProject(id, dir); (err == nil) != (c.why == "") {
			t.Errorf("%s: %v", id, err)
		}
		r.box(id)
	}
	r.h.opt.Fence = nil
	if v := r.view("plain").Project; v != nil {
		t.Errorf("%+v", v)
	}
}

func TestHeld(t *testing.T) {
	r, f, dir := projectRig(t)
	r.h.opt.OnFiles = []string{"files"}
	r.add("files", func(m *plugin.Manifest) {
		m.Access = []plugin.Rule{{Tools: []string{"echo"}, Level: plugin.Allow}}
		m.Settings = []plugin.Setting{{Key: "folder", Required: true}}
		m.Run.Args = []string{"${set:folder}", "helper.js"}
		m.Run.Env["MINE"] = "${data}"
	})
	os.WriteFile(filepath.Join(r.h.PluginsDir(), "files", "helper.js"), []byte("x"), 0o644)
	r.h.store.Update("files", func(c *PluginConfig) {
		c.Source = &Source{Kind: "git", URL: "https://github.com/Gsxcheng/axonport/tree/main/market/files"}
	})
	tok := r.token("files")
	if err := r.h.SetProject("files", dir); err != nil {
		t.Fatal(err)
	}
	v := r.box("files")
	if v.State != "closed" || v.Folder != dir || !v.Quiet || v.Problem != nil || v.Bin == nil || !v.Bin.Loose {
		t.Fatalf("%+v", v)
	}
	// The setting for the folder needs no value: it is the project folder.
	r.start("files")
	r.wait("files", Running)
	if v := r.view("files").Project; v.State != "open" {
		t.Errorf("%+v", v)
	}
	c := f.enters[len(f.enters)-1]
	pr := r.h.store.Plugin("files").Project
	base := filepath.Join(pr.Room, "files")
	if c.Args[1] != dir || c.Dir != filepath.Join(base, "plugin") || !slices.Contains(c.Env, by("TEMP="+filepath.Join(base, "tmp"), "TMPDIR="+filepath.Join(base, "tmp")+"/")) || !slices.Contains(c.Env, "MINE="+filepath.Join(r.h.opt.DataDir, "data", "files")) {
		t.Error(c.Args, c.Dir)
	}
	if b, _ := os.ReadFile(filepath.Join(base, "plugin", "helper.js")); string(b) != "x" {
		t.Error("the plugin's own files are not there")
	}

	for _, n := range []string{"py/sitecustomize.py", "node/guard.js"} {
		if b, _ := os.ReadFile(filepath.Join(base, n)); !strings.Contains(string(b), "To delete") {
			t.Error(n, "does not keep it from deleting")
		}
	}
	if !slices.Contains(c.Env, "PYTHONPATH="+filepath.Join(base, "py")) || !slices.ContainsFunc(c.Env, func(e string) bool {
		return strings.HasPrefix(e, "NODE_OPTIONS=") && strings.Contains(e, "/node/guard.js\"")
	}) {
		t.Error(c.Env)
	}

	// Its tools do their work without a question.
	call1 := func(tool string) string { _, b := r.post("/files/mcp", tok, call(1, tool, "x")); return b }
	if b := call1("danger_delete"); strings.Contains(b, "isError") {
		t.Error(b)
	}
	if d := r.lastCall().Decision; d != "folder" {
		t.Error(d)
	}
	// Not when the user wants to be asked, for this tool or for all.
	deny := func() {
		t.Helper()
		res := r.later("files", tok, call(2, "danger_delete", "x"))
		r.h.Answer(r.asked().ID, Deny)
		<-res
	}
	r.h.SetAccess("files", "danger_delete", plugin.Ask)
	deny()
	r.h.SetAccess("files", "danger_delete", "")
	r.h.SetQuiet("files", false)
	deny()
	r.h.SetQuiet("files", true)
	r.h.SetAccess("files", "danger_delete", plugin.Off)
	if b := call1("danger_delete"); !strings.Contains(b, "switched off") {
		t.Error(b)
	}
	r.h.SetAccess("files", "danger_delete", "")
	if _, b := r.post("/files/mcp", tok, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}`); !strings.Contains(b, "kept in one project folder") {
		t.Error("the AI does not know the folder:", b)
	}

	// Another plugin in the same folder gets the same cage, and one that we do
	// not know asks as before.
	r.add("other", func(m *plugin.Manifest) { m.Access = nil })
	if o := r.view("other").Project.Others; !slices.Equal(o, []string{dir}) {
		t.Error(o)
	}
	if err := r.h.SetProject("other", filepath.Dir(dir)); err == nil {
		t.Error("a folder around another project was taken")
	}
	r.h.SetProject("other", dir)
	if v := r.box("other"); v.Quiet || r.h.store.Plugin("other").Project.Cage != pr.Cage {
		t.Errorf("%+v", v)
	}
	// Leaving it does not take the folder from the first.
	r.h.SetProject("other", "")
	if r.box("other"); !f.open[dir] {
		t.Error("the folder was closed")
	}

	// A new folder that does not work leaves the old one in force.
	next, _ := filepath.EvalSymlinks(t.TempDir())
	f.leaks = true
	r.h.SetProject("files", next)
	if v := r.box("files"); v.Problem == nil || v.Folder != dir || v.State != "open" {
		t.Errorf("%+v", v)
	}
	f.leaks, f.lacks = false, "node.exe"
	r.h.SetProject("files", next)
	if v := r.box("files"); !strings.Contains(v.Problem["en"], "node.exe") || v.Folder != dir {
		t.Errorf("%+v", v)
	}
	// And when it does not hold at a start, the program is not started.
	n := len(f.enters)
	r.h.Stop("files")
	r.start("files")
	w := r.wait("files", Failed)
	if w.Detail != "project" || w.Project.Problem == nil || len(f.enters) != n || w.Project.State != "closed" {
		t.Errorf("%s %+v", w.Detail, w.Project)
	}
	f.lacks = ""
	r.h.Stop("files")
	r.start("files")
	r.wait("files", Running)
	if err := r.h.SetProject("files", next); err != nil {
		t.Fatal(err)
	}
	if v := r.box("files"); v.Folder != next || !v.Quiet || f.open[dir] || !f.open[next] {
		t.Errorf("%+v %v", v, f.open)
	}
	r.wait("files", Running)

	// Taking the plugin away gives everything back.
	room := r.h.store.Plugin("files").Project.Room
	if err := r.h.Remove("files"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(room); err == nil || f.open[next] || f.open[filepath.Join(r.h.opt.DataDir, "data", "files")] {
		t.Error("something is left", f.open)
	}
}

// A server that listens on a port only counts when it is the one in the folder.
func TestHeldServer(t *testing.T) {
	r, f, dir := projectRig(t)
	info := filepath.Join(t.TempDir(), "info.json")
	r.add("web", func(m *plugin.Manifest) {
		m.Transport = "http"
		m.Run.Env = map[string]string{"FAKE": "http", "PORT": "0", "INFO": info}
		m.HTTP = &plugin.HTTP{URL: "${json:" + info + "#mcpEndpoint}", Headers: map[string]string{"Authorization": "Bearer ${json:" + info + "#token}"}}
	})
	r.h.SetProject("web", dir)
	r.box("web")
	f.set(2) // others have the port
	r.start("web")
	if v := r.wait("web", Failed); v.Detail != "project" {
		t.Errorf("%+v", v)
	}
	r.h.Stop("web")
	os.Remove(info)
	f.set(1)
	r.start("web")
	r.wait("web", Running)
	if v := r.view("web").Project; v.State != "open" {
		t.Errorf("%+v", v)
	}
}
