package update

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"hub.local/internal/plugin"
)

// The tests build small programs that behave like versions of this one.
const fake = `package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"hub.local/internal/update"
)

const version, how = %q, %q

func main() {
	for _, a := range os.Args[1:] {
		if a == update.TryFlag {
			if how == "wont try" {
				fmt.Println("no")
				os.Exit(3)
			}
			fmt.Println(version)
			return
		}
	}
	s := update.TakeOver()
	note := func(t string) {
		f, _ := os.OpenFile(os.Getenv("FAKE_LOG"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		fmt.Fprintln(f, t)
		f.Close()
	}
	note(version + " " + strings.Join(os.Args[1:], " ") + " " + fmt.Sprint(len(s.Sessions)))
	os.WriteFile(os.Getenv("FAKE_CONFIG"), []byte("changed by "+version), 0o600)
	switch how {
	case "fails":
		s.Failed(fmt.Errorf("no\nluck"))
		return
	case "crashes":
		panic("oh")
	case "hangs":
		time.Sleep(time.Minute)
	}
	s.Ready()
	fmt.Println("nobody reads this")
}
`

func build(t *testing.T, version, how string) []byte {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("needs the go command")
	}
	os.Mkdir("testdata", 0o755)
	src, err := os.MkdirTemp("testdata", "fake")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove("testdata")
	defer os.RemoveAll(src)
	os.WriteFile(filepath.Join(src, "main.go"), fmt.Appendf(nil, fake, version, how), 0o600)
	out := filepath.Join(t.TempDir(), "v.exe")
	if b, err := exec.Command("go", "build", "-o", out, "./"+filepath.ToSlash(src)).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// server offers releases the way GitHub does, and a mirror of itself.
type server struct {
	*httptest.Server
	files map[string][]byte
	asked []string
}

func (s *server) put(version string, exe []byte) {
	exe = packed(exe)
	r := Release{Version: version, Date: "2026-12-23", Notes: plugin.Text{"zh": "- 新", "en": "- new"}, File: mine, Size: int64(len(exe)), SHA256: fmt.Sprintf("%x", sha256.Sum256(exe))}
	r.Mac = &Part{r.File, r.Size, r.SHA256} // where it counts, the rest does not
	b, _ := json.Marshal(r)
	s.files = map[string][]byte{"/latest/download/" + ReleaseFile: b, "/download/v" + version + "/" + ProofFile: []byte("proof"), "/download/v" + version + "/" + mine: exe}
}

// packed is what a release has in it for this system.
func packed(exe []byte) []byte {
	if runtime.GOOS != "darwin" {
		return exe
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, what := range map[string][]byte{"Contents/MacOS/axonport": exe, "Contents/Info.plist": []byte("x")} {
		h := &zip.FileHeader{Name: "AxonPort.app/" + name}
		h.SetMode(0o755)
		w, _ := z.CreateHeader(h)
		w.Write(what)
	}
	z.Close()
	return b.Bytes()
}

func serve(t *testing.T) *server {
	s := &server{files: map[string][]byte{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.asked = append(s.asked, r.URL.Path)
		_, path, _ := strings.Cut(r.URL.Path, "/releases")
		if b, ok := s.files[path]; ok {
			w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

type world struct {
	*Updater
	s            *server
	dir, exe     string
	log, config  string
	plan         *Plan
	provenDigest []string
}

func setup(t *testing.T) *world {
	dir := t.TempDir()
	whole := filepath.Join(dir, "axonport.exe")
	if runtime.GOOS == "darwin" {
		whole = filepath.Join(dir, "AxonPort.app")
		os.MkdirAll(filepath.Dir(program(whole)), 0o755)
	}
	w := &world{s: serve(t), dir: dir, exe: program(whole), log: filepath.Join(dir, "log"), config: filepath.Join(dir, "config.json")}
	os.WriteFile(w.config, []byte("mine"), 0o600)
	t.Setenv("FAKE_LOG", w.log)
	t.Setenv("FAKE_CONFIG", w.config)
	w.Updater = New(Options{Version: "1.0.0", DataDir: dir, Exe: whole, Can: true, Client: func() *http.Client { return w.s.Client() }, Prefix: func() string { return "" },
		Idle: func() bool { return true }, Restart: func(p *Plan) { w.plan = p }, Log: func(s string) { t.Log(s) }, From: w.s.URL + "/releases",
		Prove: func(proof []byte, sum, ref string) error {
			w.provenDigest = append(w.provenDigest, sum+" "+ref)
			if string(proof) != "proof" {
				return errors.New("bad proof")
			}
			return nil
		}})
	return w
}

func (w *world) lines() []string {
	b, _ := os.ReadFile(w.log)
	return strings.Fields(strings.ReplaceAll(strings.TrimSpace(string(b)), " ", "_"))
}

func TestCheck(t *testing.T) {
	w := setup(t)
	if err := w.Check(t.Context(), true); err != nil || w.View().Version != "" || w.View().Checked == 0 {
		t.Error("no release at all:", err, w.View())
	}
	w.s.put("1.0.0", []byte("x"))
	if w.Check(t.Context(), true); w.View().Version != "" {
		t.Error("the same version counts as new")
	}
	w.s.put("0.9.9", []byte("x"))
	if w.Check(t.Context(), true); w.View().Version != "" {
		t.Error("an older version counts as new")
	}
	w.s.put("1.0.10", []byte("x"))
	if w.Check(t.Context(), true); w.View().Version != "1.0.10" || w.View().Notes["zh"] != "- 新" {
		t.Error("the new version is not there", w.View())
	}
	sum := fmt.Sprintf("%x", sha256.Sum256(w.s.files["/latest/download/"+ReleaseFile]))
	if len(w.provenDigest) != 1 || w.provenDigest[0] != sum+" refs/tags/v1.0.10" {
		t.Error("what was proven:", w.provenDigest)
	}
	w.s.files["/download/v1.0.10/"+ProofFile] = []byte("made up")
	if w.Check(t.Context(), true); w.View().Problem == nil || !strings.Contains(w.View().Problem["zh"], "核对") {
		t.Error("a bad proof is not told", w.View().Problem)
	}
	delete(w.s.files, "/download/v1.0.10/"+ProofFile)
	if w.Check(t.Context(), true); !strings.Contains(w.View().Problem["zh"], "核对") {
		t.Error("a missing proof is not told", w.View().Problem)
	}
	w.s.Close()
	if w.Check(t.Context(), true); !strings.Contains(w.View().Problem["zh"], "GitHub") {
		t.Error("no network is not told", w.View().Problem)
	}
	if w.Check(t.Context(), false); w.View().Problem != nil {
		t.Error("a look that nobody asked for bothers people")
	}
}

func TestMirror(t *testing.T) {
	w := setup(t)
	m := serve(t)
	w.s.put("1.1.0", []byte("x"))
	m.files = w.s.files
	w.opt.Prefix = func() string { return m.URL + "/" }
	if w.Check(t.Context(), true); w.View().Version != "1.1.0" || len(w.s.asked) != 0 || len(m.asked) != 2 {
		t.Error("the mirror was not used:", w.s.asked, m.asked)
	}
	m.Close()
	if err := w.Check(t.Context(), true); err != nil || len(w.s.asked) != 2 {
		t.Error("without the mirror it does not go on:", err, w.s.asked)
	}
}

func TestDownloadIsChecked(t *testing.T) {
	w := setup(t)
	w.s.put("1.1.0", []byte("good"))
	w.Check(t.Context(), true)
	for _, bad := range []string{"evil", "goo", "good and more"} {
		w.s.files["/download/v1.1.0/"+mine] = []byte(bad)
		if err := w.Install(t.Context()); err == nil || w.plan != nil || w.View().Problem == nil || w.View().Doing != "" {
			t.Errorf("%q went in: %v", bad, err)
		}
		if exists(beside(w.opt.Exe)) {
			t.Error("left over")
		}
	}
}

// TestTaken lets a scanner take the new version away at each step.
func TestTaken(t *testing.T) {
	real := rename
	defer func() { rename = real }()
	good := build(t, "1.1.0", "works")
	said := func(w *world) bool {
		f := w.View().Failed
		return f != nil && strings.Contains(f.Why["zh"], "杀毒软件") && f.Why[""] != ""
	}
	w := setup(t)
	os.WriteFile(w.exe, build(t, "1.0.0", "works"), 0o755)
	w.s.put("1.1.0", good)
	w.SetMode(Auto)
	w.Check(t.Context(), true)
	rename = func(from, to string) error {
		if strings.HasSuffix(from, ".part") {
			os.Remove(from)
		}
		return real(from, to)
	}
	if err := w.Install(t.Context()); err == nil || w.plan != nil || !said(w) {
		t.Errorf("after the download: %v, %+v", err, w.View())
	}
	if w.Check(t.Context(), true); w.ripe() {
		t.Error("it is tried again by itself")
	}
	rename = real
	if err := w.Install(t.Context()); err != nil || w.plan == nil {
		t.Fatal("a click does not try it again", err)
	}
	rename = func(from, to string) error {
		if from == w.plan.New {
			os.RemoveAll(from)
		}
		return real(from, to)
	}
	if err := w.Replace(w.plan, nil, nil, Handover{}); err != nil || !exists(w.opt.Exe) || New(w.opt).View().Failed == nil || !said(w) {
		t.Errorf("at the end: %v, %+v", err, w.View())
	}
	for err, want := range map[error]bool{syscall.Errno(225): true, syscall.Errno(226): true, syscall.Errno(13): false, errors.New("full"): false, nil: false} {
		if errors.As(taken(err), &errTaken{}) != want {
			t.Errorf("%v: not %v", err, want)
		}
	}
	if err := try(t.Context(), filepath.Join(w.dir, "gone.exe"), "1.1.0", w.dir); !errors.As(err, &errTaken{}) {
		t.Errorf("at the trial: %v", err)
	}
}

func TestReplace(t *testing.T) {
	for _, c := range []struct{ how, log, why string }{
		{"works", "1.1.0_--take-over_--data_d_1", ""},
		{"fails", "1.1.0_--take-over_--data_d_1 1.0.0_--take-over_--data_d_1", "no luck"},
		{"crashes", "1.1.0_--take-over_--data_d_1 1.0.0_--take-over_--data_d_1", "it ended at once"},
		{"hangs", "1.1.0_--take-over_--data_d_1 1.0.0_--take-over_--data_d_1", "no answer"},
	} {
		t.Run(c.how, func(t *testing.T) {
			if c.how == "hangs" {
				readyFor = 3 * time.Second
				defer func() { readyFor = 90 * time.Second }()
			}
			w := setup(t)
			was, next := build(t, "1.0.0", "works"), build(t, "1.1.0", c.how)
			os.WriteFile(w.exe, was, 0o755)
			w.s.put("1.1.0", next)
			w.Check(t.Context(), true)
			if err := w.Install(t.Context()); err != nil || w.plan == nil {
				t.Fatal(err)
			}
			if err := w.Replace(w.plan, []string{"--data", "d"}, []string{w.config}, Handover{map[string]time.Time{"a": time.Now()}}); err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(w.lines(), " "); got != c.log {
				t.Errorf("ran %q, want %q", got, c.log)
			}
			now, _ := os.ReadFile(w.exe)
			stem, end := parted(w.opt.Exe)
			old, _ := os.ReadFile(program(stem + end))
			v := New(w.opt).View() // as the version that runs now reads it
			if c.why == "" {
				if string(now) != string(next) || string(old) != string(was) || v.Done == nil || v.Done.To != "1.1.0" || v.Failed != nil {
					t.Error("the new version is not in place", v.Done, v.Failed)
				}
				return
			}
			if string(now) != string(was) || old != nil || v.Done != nil || v.Failed == nil || !strings.Contains(v.Failed.Why[""], c.why) {
				t.Error("the old version is not back", v.Done, v.Failed)
			}
			// What the old version's stand-in wrote after its return is its own.
			if b, _ := os.ReadFile(w.config); string(b) != "changed by 1.0.0" {
				t.Errorf("settings: %s", b)
			}
		})
	}
}

func TestSettingsComeBack(t *testing.T) {
	f := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(f, []byte("mine"), 0o600)
	back := Snapshot(f, f+".none")
	os.WriteFile(f, []byte("new"), 0o600)
	if err := back(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); string(b) != "mine" || exists(f+".none") {
		t.Errorf("%s", b)
	}
}

func TestTrial(t *testing.T) {
	w := setup(t)
	w.s.put("1.1.0", build(t, "1.1.0", "wont try"))
	w.Check(t.Context(), true)
	if err := w.Install(t.Context()); err == nil || w.plan != nil || w.View().Failed == nil {
		t.Error("a version that does not start went in", err)
	}
	if w.ripe() {
		t.Error("it is tried again by itself")
	}
	if w.SetMode(Auto); w.ripe() || w.Seen() != nil || w.View().Failed != nil || w.ripe() {
		t.Error("it is tried again by itself once it was seen")
	}
	w.s.put("1.2.0", build(t, "1.1.0", "works"))
	w.Check(t.Context(), true)
	if err := w.Install(t.Context()); err == nil || !strings.Contains(err.Error(), "1.1.0") {
		t.Error("a file that is another version went in", err)
	}
	w.SetMode(Auto)
	w.s.put("1.3.0", []byte("x"))
	if w.Check(t.Context(), true); !w.ripe() || w.SetMode(Tell) != nil || w.ripe() {
		t.Error("the mode does not count")
	}
	if w.SetMode("x") == nil {
		t.Error("an unknown mode was taken")
	}
}

func TestNotes(t *testing.T) {
	n, err := Notes("# x\r\n\r\n## 1.1.0\r\n\r\n### 中文\r\n- 一\r\n- 二\r\n\r\n### English\r\n- one\r\n\r\n## 1.0.0\r\n### 中文\r\n- old\r\n", "1.1.0")
	if err != nil || n["zh"] != "- 一\n- 二" || n["en"] != "- one" {
		t.Error(n, err)
	}
	if _, err := Notes("## 1.0.0\n### 中文\n- old\n", "1.0.0"); err == nil {
		t.Error("one language is enough")
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.10.0", "0.9.9", true}, {"0.5.0", "0.5.0", false}, {"0.4.9", "0.5.0", false}, {"1.0", "0.5.0", false}, {"1.0.0-x", "0.5.0", false}, {"", "0.5.0", false}} {
		if newer(c.a, c.b) != c.want {
			t.Error(c)
		}
	}
}

func TestProofHasToBeOne(t *testing.T) {
	sum := fmt.Sprintf("%x", sha256.Sum256(nil))
	for _, p := range []string{"", "{}", "null", `{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json"}`} {
		if prove([]byte(p), sum, "refs/tags/v1.0.0") == nil {
			t.Errorf("%q passes as a proof", p)
		}
	}
}

// The proof is a real one, from a run of the release workflow by hand.
func TestRealProof(t *testing.T) {
	proof, err := os.ReadFile("testdata/provenance.json")
	if err != nil {
		t.Fatal(err)
	}
	const exe, main = "4c19f094ae4e632a6f42ddaf4e79e1aad0a6933f645c8abfe21859d154c902fe", "refs/heads/main"
	if err := prove(proof, exe, main); err != nil {
		t.Fatal("a real proof does not pass:", err)
	}
	for name, err := range map[string]error{
		"another file":                    prove(proof, strings.Replace(exe, "4c", "4d", 1), main),
		"a version, though it was no tag": prove(proof, exe, refOf("0.5.0")),
		"another branch":                  prove(proof, exe, "refs/heads/main2"),
		"a changed signature":             prove(bytes.Replace(proof, []byte(`"sig":"M`), []byte(`"sig":"N`), 1), exe, main),
		"a changed statement":             prove(bytes.Replace(proof, []byte(`"payload":"ey`), []byte(`"payload":"eyB`), 1), exe, main),
	} {
		if err == nil {
			t.Errorf("it passes for %s", name)
		}
	}
}
