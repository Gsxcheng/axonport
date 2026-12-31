package icon

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func draw(w, h int, c color.Color) image.Image {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w / 2 { // the right half stays clear
			m.Set(x, y, c)
		}
	}
	return m
}

func packed(t *testing.T, m image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestClean(t *testing.T) {
	red := color.NRGBA{200, 30, 40, 255}
	b, err := Clean(append(packed(t, draw(400, 200, red)), "<script>more</script>"...))
	if err != nil || bytes.Contains(b, []byte("script")) {
		t.Fatal(err)
	}
	m, err := png.Decode(bytes.NewReader(b))
	if err != nil || m.Bounds().Dx() != 96 || m.Bounds().Dy() != 48 {
		t.Fatal(m.Bounds(), err)
	}
	if c := color.NRGBAModel.Convert(m.At(5, 5)).(color.NRGBA); c != red {
		t.Error("another color:", c)
	}
	if _, _, _, a := m.At(90, 5).RGBA(); a != 0 {
		t.Error("what was clear is not")
	}
	var j bytes.Buffer
	jpeg.Encode(&j, draw(50, 50, red), nil)
	if _, err := Clean(j.Bytes()); err != nil {
		t.Error("JPEG:", err)
	}
	for name, bad := range map[string][]byte{
		"a drawing with code": []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>1</script></svg>`),
		"a page":              []byte("<html>"),
		"nothing":             nil,
		"huge":                packed(t, image.NewGray(image.Rect(0, 0, 4000, 10))),
		"a dot":               packed(t, draw(2, 2, red)),
		"nothing to see":      packed(t, image.NewNRGBA(image.Rect(0, 0, 64, 64))),
	} {
		if _, err := Clean(bad); err == nil {
			t.Error("taken for a picture:", name)
		}
	}
}

func TestLook(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	pic := packed(t, draw(128, 128, color.NRGBA{0, 90, 200, 255}))
	put := func(b []byte, parts ...string) string {
		f := filepath.Join(append([]string{home}, parts...)...)
		os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return f
	}
	put([]byte(`{"icon":"media/icon.png"}`), ".vscode", "extensions", "maker.tool-1.2.3", "package.json")
	put(pic, ".vscode", "extensions", "maker.tool-1.2.3", "media", "icon.png")
	put([]byte(`{"icon":"../../../own.png"}`), ".vscode", "extensions", "maker.sly-1.0.0", "package.json")
	own := put(pic, "own.png")
	list := []Program{{Extension: "maker.tool"}, {Extension: "maker.sly"}, {Own: own}, {Names: []string{"No Such Program 7"}}}
	if runtime.GOOS == "linux" {
		t.Setenv("XDG_DATA_HOME", filepath.Join(home, "share"))
		put([]byte("[Desktop Entry]\nName=Some App 2\nIcon=some\n[Desktop Action x]\nName=Other\n"), "share", "applications", "some.desktop")
		put(pic, "share", "icons", "hicolor", "128x128", "apps", "some.png")
		list = append(list, Program{Names: []string{"nothing", "some app*"}})
	}
	for i, b := range all(list) {
		if want := i != 1 && i != 3; (b != nil) != want {
			t.Error(i, "found:", b != nil)
		}
	}
}

func TestGet(t *testing.T) {
	pic := packed(t, draw(96, 96, color.Black))
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Write(pic)
		case "/away":
			http.Redirect(w, r, "https://example.com/x.png", http.StatusFound)
		case "/page":
			w.Write([]byte("<html>"))
		case "/busy":
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	if b, err := Get(t.Context(), s.URL+"/ok"); err != nil || len(b) == 0 {
		t.Error(err)
	}
	for _, p := range []string{"/none", "/page"} {
		if _, err := Get(t.Context(), s.URL+p); err != ErrNone {
			t.Error(p, err)
		}
	}
	for _, p := range []string{"/away", "/busy"} {
		if _, err := Get(t.Context(), s.URL+p); err == nil || err == ErrNone {
			t.Error(p, err)
		}
	}
}

// all waits for every picture.
func all(list []Program) [][]byte {
	out := make([][]byte, len(list))
	Look(list, func(i int, b []byte) { out[i] = b })
	return out
}

// TestReal looks at the computer it runs on, for programs that GitHub's
// machines have. ICONS is the folder that takes the pictures.
func TestReal(t *testing.T) {
	dir := os.Getenv("ICONS")
	if dir == "" {
		t.Skip("ICONS is not set")
	}
	apps(func(l []app) {
		for _, a := range l {
			t.Log(a.name)
		}
	})
	names := map[string][]string{
		"windows": {"Google Chrome", "Microsoft Edge", "Visual Studio Code", "Visual Studio 20*", "Settings", "PowerShell 7*"},
		"darwin":  {"Google Chrome", "Safari", "Visual Studio Code", "Xcode*"},
	}[runtime.GOOS]
	var list []Program
	for _, n := range names {
		list = append(list, Program{Names: []string{n}})
	}
	if f := os.Getenv("ICONFILE"); f != "" {
		names, list = append(names, "file"), append(list, Program{Files: []string{f}})
	}
	some := 0
	for i, b := range all(list) {
		t.Log(names[i], len(b))
		if b != nil {
			some++
			os.WriteFile(filepath.Join(dir, string(rune('a'+i))+".png"), b, 0o644)
		}
	}
	if some == 0 {
		t.Error("no icon at all")
	}
	if f := os.Getenv("ICONFILE"); f != "" && all(list)[len(list)-1] == nil {
		t.Error("none of", f)
	}
}
