package hub

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"hub.local/internal/fetch"
	"hub.local/internal/plugin"
)

func zipped(comment string, files map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, text := range files {
		w, _ := z.Create(name)
		w.Write([]byte(text))
	}
	z.SetComment(comment)
	z.Close()
	return b.Bytes()
}

func simple(id, version, command string) string {
	return fmt.Sprintf(`{"schema":1,"id":%q,"name":%q,"version":%q,"transport":"stdio","run":{"command":%q},"settings":[{"key":"k","label":"K","secret":true}]}`, id, strings.ToUpper(id), version, command)
}

func (r *rig) zip(files map[string]string) (*Preview, error) {
	b := zipped("", files)
	return r.h.PrepareFiles("zip", func(f *fetch.Folder) error { _, err := f.Zip(bytes.NewReader(b), int64(len(b))); return err })
}

func (r *rig) staged() int {
	e, _ := os.ReadDir(r.h.stagesDir())
	return len(e)
}

func TestInstallText(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	v, err := r.h.PrepareText("KEY=sekrit-value no-such-program one", "天气", "")
	if err != nil {
		t.Fatal(err)
	}
	if v.ID != "no-such-program" || v.Name != "天气" || !v.Settings[0].Set || v.Settings[0].Value != "" || r.h.Has(v.ID) {
		t.Fatalf("%+v", v)
	}
	if _, err := r.h.Install(v.Stage, "", nil); err == nil || r.h.Has(v.ID) {
		t.Fatal("installed without a yes to what was shown")
	}
	if _, err := r.h.Install(v.Stage, v.Digest, nil); err != nil {
		t.Fatal(err)
	}
	r.wait(v.ID, Failed)
	b, _ := os.ReadFile(filepath.Join(r.h.PluginsDir(), v.ID, plugin.ManifestName))
	if got, _ := r.h.Store().Settings(v.ID, nil); strings.Contains(string(b), "sekrit") || got["KEY"] != "sekrit-value" {
		t.Fatalf("%s %v", b, got)
	}
	tok := r.token(v.ID)
	if c, err := r.h.Command(v.ID); err != nil || c != "no-such-program one" {
		t.Fatal(c, err)
	}
	// The same again is another plugin; with the id it changes the command.
	if w, err := r.h.PrepareText("no-such-program", "", ""); err != nil || w.ID != "no-such-program-2" {
		t.Fatal(w, err)
	}
	w, err := r.h.PrepareText("other-program two", "", v.ID)
	if err != nil || w.Name != "天气" || w.Replaces == nil || w.Replaces.Moved || strings.Join(w.Replaces.Command, " ") != "no-such-program one" {
		t.Fatalf("%+v %v", w, err)
	}
	if _, err := r.h.Install(w.Stage, w.Digest, nil); err != nil {
		t.Fatal(err)
	}
	p, err := plugin.Load(filepath.Join(r.h.PluginsDir(), v.ID))
	if err != nil || p.Run.Command != "other-program" || p.Run.Env["KEY"] != "${set:KEY}" || r.token(v.ID) != tok {
		t.Fatal(p, err)
	}
}

func TestInstallFiles(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	v, err := r.zip(map[string]string{"top/plugin.json": simple("a", "1", "no-such-a"), `top\sub\x.py`: "x", "top/.git/config": "evil", "top/__pycache__/x.pyc": "evil"})
	if err != nil || v.ID != "a" || v.Files != 2 || v.Replaces != nil {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := r.h.Install(v.Stage, v.Digest, map[string]string{"k": "v-1", "other": "ignored"}); err != nil {
		t.Fatal(err)
	}
	tok := r.token("a")
	if err := r.h.SetAccess("a", "x", plugin.Off); err != nil {
		t.Fatal(err)
	}
	if v, err = r.zip(map[string]string{"plugin.json": simple("a", "2", "no-such-b")}); err != nil || v.Replaces == nil || v.Replaces.Version != "1" || v.Replaces.Command[0] != "no-such-a" || !v.Settings[0].Set || v.Same {
		t.Fatalf("%+v %v", v, err)
	}
	// What was agreed to and what is there must be the same.
	f := filepath.Join(v.Folder, "late.py")
	os.WriteFile(f, []byte("x"), 0o644)
	if _, err := r.h.Install(v.Stage, v.Digest, nil); err == nil {
		t.Fatal("files that changed were installed")
	}
	os.Remove(f)
	if _, err := r.h.Install(v.Stage, v.Digest, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := r.h.Store().Settings("a", nil)
	if old, _ := filepath.Glob(filepath.Join(r.h.PluginsDir(), ".removed", "a-*", "sub", "x.py")); len(old) != 1 || r.token("a") != tok || got["k"] != "v-1" || r.h.Store().Plugin("a").Access["x"] != plugin.Off {
		t.Fatal("an update should keep the old folder aside and the token, settings and levels", old, got)
	}
	if v, err = r.zip(map[string]string{"x/a/plugin.json": simple("a", "2", "no-such-b"), "x/b/plugin.json": simple("b", "1", "c"), "x/c/plugin.json": "{"}); err != nil || len(v.Choices) != 2 || v.ID != "" {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := r.h.Choose(v.Stage, "x/c"); err == nil {
		t.Fatal("chose what was not offered")
	}
	if v, err = r.h.Choose(v.Stage, "x/a"); err != nil || !v.Same {
		t.Fatalf("%+v %v", v, err)
	}
	r.h.Discard(v.Stage)

	for what, files := range map[string]map[string]string{
		"up":        {"plugin.json": simple("z", "1", "c"), "../../evil.txt": "x"},
		"absolute":  {"plugin.json": simple("z", "1", "c"), "/evil.txt": "x"},
		"drive":     {"plugin.json": simple("z", "1", "c"), `C:\evil.txt`: "x"},
		"backslash": {"plugin.json": simple("z", "1", "c"), `a\..\..\..\evil.txt`: "x"},
		"stream":    {"plugin.json": simple("z", "1", "c"), "a.txt:evil": "x"},
		"case":      {"plugin.json": simple("z", "1", "c"), "PLUGIN.json": "x"},
		"dot":       {"plugin.json": simple("z", "1", "c"), "plugin.json.": "x"},
		"none":      {"readme.md": "x"},
		"broken":    {"plugin.json": `{"schema":1}`},
	} {
		if v, err := r.zip(files); err == nil {
			t.Errorf("%s: %+v", what, v)
		}
	}
	if _, err := r.h.PrepareFiles("zip", func(f *fetch.Folder) error { _, err := f.Zip(strings.NewReader("no zip"), 6); return err }); err == nil {
		t.Error("no zip")
	}
	if n := r.staged(); n != 0 {
		t.Errorf("%d folders left over", n)
	}
	if left, _ := filepath.Glob(filepath.Join(r.dir, "*evil*")); len(left) > 0 {
		t.Error(left)
	}
}

func TestInstallGit(t *testing.T) { // not parallel: it replaces fetch.GitHub
	version, commit := "1", strings.Repeat("ab", 20)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/o/one/archive/HEAD.zip":
			w.Write(zipped(commit, map[string]string{"one-HEAD/plugin.json": simple("one", version, "no-such-x")}))
		case "/o/many/archive/main.zip":
			w.Write(zipped(commit, map[string]string{"many-main/p/a/plugin.json": simple("a", version, "x"), "many-main/p/b/plugin.json": simple("b", "1", "x"), "many-main/pa/plugin.json": simple("c", "1", "x")}))
		default:
			http.NotFound(w, q)
		}
	}))
	defer s.Close()
	defer func(old string) { fetch.GitHub = old }(fetch.GitHub)
	fetch.GitHub = s.URL
	t.Setenv("PATH", t.TempDir()) // no Git here
	r, ctx := newRig(t), context.Background()
	v, err := r.h.PrepareGit(ctx, "github.com/o/one.git")
	if err != nil || v.From.URL != "https://github.com/o/one" || v.From.Commit != commit {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := r.h.Install(v.Stage, v.Digest, nil); err != nil {
		t.Fatal(err)
	}
	if v, err = r.h.PrepareUpdate(ctx, "one"); err != nil || !v.Same || v.Replaces.Moved {
		t.Fatalf("%+v %v", v, err)
	}
	version = "2"
	if v, err = r.h.PrepareUpdate(ctx, "one"); err != nil || v.Same || v.Version != "2" || v.Replaces.Moved {
		t.Fatalf("%+v %v", v, err)
	}
	if v, err = r.zip(map[string]string{"plugin.json": simple("one", "3", "y")}); err != nil || !v.Replaces.Moved {
		t.Fatalf("someone else's plugin with the same id must be marked: %+v %v", v, err)
	}
	if v, err = r.h.PrepareGit(ctx, "https://github.com/o/many/tree/main/p"); err != nil || len(v.Choices) != 2 {
		t.Fatalf("%+v %v", v, err)
	}
	if v, err = r.h.PrepareGit(ctx, "https://github.com/o/many/blob/main/p/a/plugin.json"); err != nil || v.ID != "a" || v.From.URL != "https://github.com/o/many/tree/main/p/a" {
		t.Fatalf("%+v %v", v, err)
	}
	var p *plugin.Problem
	if _, err = r.h.PrepareGit(ctx, "https://github.com/o/none"); !errors.As(err, &p) {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "x", "file:///etc", "ssh://a.b/c/d", "ext::sh -c x", "https://u:p@github.com/a/b", "https://github.com/a", "http://a.example/b/c", "https://github.com/a/b/tree/--upload-pack=x", "https://github.com/a/b#../../x", "https://a.example/b/c?d=e"} {
		if a, err := fetch.ParseAddress(bad); err == nil {
			t.Errorf("%q: %+v", bad, a)
		}
	}
}

func TestBuiltin(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.h.opt.Builtin = fstest.MapFS{"b/plugin.json": {Data: []byte(simple("b", "1", "no-such-x"))}}
	if l := r.h.Builtin(); len(l) != 1 || l[0].Name != "B" {
		t.Fatal(l)
	}
	v, err := r.h.PrepareBuiltin("b")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.h.Install(v.Stage, v.Digest, nil); err != nil || len(r.h.Builtin()) != 0 {
		t.Fatal(err)
	}
	if s := r.h.View().Plugins[0].Source; s == nil || s.Kind != "builtin" {
		t.Fatal(s)
	}
	for _, bad := range []string{"", ".", "..", "../b", "b/plugin.json", "x"} {
		if _, err := r.h.PrepareBuiltin(bad); err == nil {
			t.Errorf("%q", bad)
		}
	}
}

func TestExplain(t *testing.T) {
	for want, c := range map[string]struct {
		err string
		log []string
	}{
		"端口被":    {"the program ended (exit status 1)", []string{"Error: listen EADDRINUSE: address already in use 127.0.0.1:3000"}},
		"找不到这个包": {"x", []string{"npm error 404 Not Found", "npm error code E404"}},
		"连不上网":   {"x", []string{"error: Failed to fetch: `https://pypi.org/simple/x/`"}},
		"密钥":     {"HTTP 401 from the MCP server: ", nil},
		"自己退出了":  {"the program ended (exit status 1)", []string{"EADDRINUSE", "01-01 00:00:00 ── start X 1", "hello"}},
		"没有回应":   {"context deadline exceeded", nil},
	} {
		got := explain(c.err, c.log)["zh"]
		if !strings.Contains(strings.ReplaceAll(got, "要用的端口被", "端口被"), want) {
			t.Errorf("%s: %s", want, got)
		}
	}
	if explain("something else", nil) != nil {
		t.Error("made up a reason")
	}
}
