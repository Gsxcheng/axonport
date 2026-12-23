package hub

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hub.local/internal/dial"
	"hub.local/internal/fetch"
	"hub.local/internal/plugin"
)

func TestPluginUpdates(t *testing.T) { // not parallel: it replaces fetch.GitHub
	version, command, extra, commit, loads := "1", "no-such-x", "a", strings.Repeat("a", 40), 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/o/one.git/info/refs":
			l := commit + " HEAD\x00caps\n"
			fmt.Fprintf(w, "001e# service=git-upload-pack\n0000%04x%s0000", len(l)+4, l)
		case "/o/one/archive/HEAD.zip":
			loads++
			w.Write(zipped(commit, map[string]string{"one-HEAD/p/plugin.json": simple("one", version, command), "one-HEAD/other": extra}))
		default:
			http.NotFound(w, q)
		}
	}))
	defer func(old string) { fetch.GitHub = old }(fetch.GitHub)
	fetch.GitHub = s.URL
	t.Setenv("PATH", t.TempDir())
	r, ctx := newRig(t), t.Context()
	v, err := r.h.PrepareGit(ctx, "https://github.com/o/one")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.h.Install(v.Stage, v.Digest, nil); err != nil {
		t.Fatal(err)
	}
	look := func(want string, wantLoads int) {
		t.Helper()
		loads = 0
		found, failed := r.h.CheckPlugins(ctx)
		n, got := r.h.View().Plugins[0].Update, ""
		if n != nil {
			got = n.Version
		}
		if got != want || (found == 1) != (want != "") || len(failed) > 0 || loads != wantLoads {
			t.Errorf("found %q (%d), failed %v, %d downloads; want %q, %d", got, found, failed, loads, want, wantLoads)
		}
	}
	look("", 0)
	commit, extra = strings.Repeat("b", 40), "b" // something else in the repository
	look("", 1)
	look("", 0)
	commit, version = strings.Repeat("c", 40), "2"
	look("2", 1)
	look("2", 0)
	if v, err = r.h.PrepareUpdate(ctx, "one"); err != nil || !v.Replaces.Same {
		t.Fatalf("%+v %v", v.Replaces, err)
	}
	if _, err := r.h.Install(v.Stage, v.Digest, nil); err != nil {
		t.Fatal(err)
	}
	if n := r.h.View().Plugins[0].Update; n != nil {
		t.Error("the mark stays after the update")
	}
	look("", 0)
	commit = strings.Repeat("d", 40)
	version, command = "3", "another-x"
	if v, err = r.h.PrepareUpdate(ctx, "one"); err != nil || v.Replaces.Same {
		t.Errorf("another command has to be agreed to: %+v %v", v, err)
	}
	s.Close()
	if found, failed := r.h.CheckPlugins(ctx); found != 0 || len(failed) != 1 {
		t.Error(found, failed)
	}
	if r.h.View().Looked == 0 || r.h.View().Looking {
		t.Error("when it looked is not told")
	}
}

func TestAgreed(t *testing.T) {
	old := &NeedsApproval{Details{Command: []string{"uvx", "x@1"}, Env: map[string]string{"A": "1"}}}
	view := func(f func(*Preview)) *Preview {
		v := &Preview{Details: Details{Command: []string{"uvx", "x@1"}, Env: map[string]string{"A": "1"}}, Supported: true}
		f(v)
		return v
	}
	if !agreed(old, view(func(*Preview) {})) {
		t.Error("nothing changed, but it asks")
	}
	for name, f := range map[string]func(*Preview){
		"command": func(v *Preview) { v.Command = []string{"uvx", "x@2"} },
		"env":     func(v *Preview) { v.Env = nil },
		"address": func(v *Preview) { v.URL = "https://a.example" },
		"free":    func(v *Preview) { v.Free = []string{"run"} },
		"auto":    func(v *Preview) { v.Auto = []string{"run"} },
		"missing": func(v *Preview) { v.Missing = []NeedView{{}} },
		"setting": func(v *Preview) { v.Settings = []SettingView{{Setting: plugin.Setting{Required: true}}} },
	} {
		if agreed(old, view(f)) {
			t.Error("does not ask about a new " + name)
		}
	}
}

func TestIdle(t *testing.T) {
	r := newRig(t)
	if !r.h.Idle(time.Hour) {
		t.Error("busy without a call")
	}
	r.h.calls.put(Entry{ID: "1", Time: time.Now().UnixMilli()})
	if r.h.Idle(0) {
		t.Error("idle during a call")
	}
	r.h.calls.put(Entry{ID: "1", Time: time.Now().UnixMilli(), Status: "ok"})
	if r.h.Idle(time.Minute) || !r.h.Idle(0) {
		t.Error("a call that just ended")
	}
}

func TestNetworkIsKept(t *testing.T) {
	r := newRig(t)
	defer dial.Set(dial.Settings{})
	if err := r.h.Store().SetNetwork(dial.Settings{Proxy: "127.0.0.1:7890", China: true}); err != nil {
		t.Fatal(err)
	}
	st, err := OpenStore(r.h.opt.DataDir)
	if err != nil || st.Network().Proxy != "http://127.0.0.1:7890" || !st.Network().China || dial.Get() != st.Network() {
		t.Error(st.Network(), err)
	}
	if r.h.Store().SetNetwork(dial.Settings{Proxy: "x"}) == nil || dial.Get().Proxy == "" {
		t.Error("a bad proxy replaced a good one")
	}
}
