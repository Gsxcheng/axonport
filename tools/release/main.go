// This builds what a release holds: the program, a zip with it for a first
// install, and update.json, by which programs that are out there find out about
// it. Run it in the repository: go run ./tools/release -out dist
package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"hub.local/internal/brand"
	"hub.local/internal/update"
)

// first stands under the notes on GitHub, where people come for the files.
const first = `Mac：第一次打开会被系统拦下，[照这几步放行](https://github.com/Gsxcheng/axonport/blob/main/docs/reference.md#mac-第一次打开)。
Mac: the system stops the first opening; [this is how you let it through](https://github.com/Gsxcheng/axonport/blob/main/docs/reference.en.md#opening-it-on-a-mac-the-first-time).
`

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// part describes a file for update.json.
func part(path string) (*update.Part, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return &update.Part{File: filepath.Base(path), Size: int64(len(b)), SHA256: fmt.Sprintf("%x", sha256.Sum256(b))}, nil
}

func main() {
	out := flag.String("out", "dist", "folder for the files")
	tag := flag.String("tag", "", "the tag being released; it has to be v and the version")
	mac := flag.Bool("mac", false, "only build the app for the Mac, on a Mac")
	verify := flag.String("verify", "", "only check that the files in -out have a proof for this ref")
	flag.Parse()
	if *verify != "" {
		check(update.CheckFiles(*out, *verify, update.File, update.ReleaseFile, brand.ID+"-windows.zip", update.MacFile))
		fmt.Println("the proof holds for " + *verify)
		return
	}

	src, err := os.ReadFile("main.go")
	check(err)
	m := regexp.MustCompile(`(?m)^var version = "([0-9]+\.[0-9]+\.[0-9]+)"$`).FindSubmatch(src)
	if m == nil {
		check(fmt.Errorf("main.go does not say its version"))
	}
	version := string(m[1])
	if *tag != "" && *tag != "v"+version {
		check(fmt.Errorf("the tag is %s and the version in main.go %s", *tag, version))
	}
	check(os.MkdirAll(*out, 0o755))
	if *mac {
		check(app(*out, version))
		fmt.Println(version)
		return
	}
	log, err := os.ReadFile("CHANGELOG.md")
	check(err)
	notes, err := update.Notes(string(log), version)
	check(err)

	exe := filepath.Join(*out, update.File)
	c := exec.Command("go", "build", "-buildvcs=false", "-trimpath", "-ldflags", "-s -w -H windowsgui", "-o", exe, ".")
	c.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	check(c.Run())

	win, err := part(exe)
	check(err)
	r := update.Release{Version: version, Date: time.Now().UTC().Format(time.DateOnly), Notes: notes, File: win.File, Size: win.Size, SHA256: win.SHA256}
	if r.Mac, err = part(filepath.Join(*out, update.MacFile)); errors.Is(err, fs.ErrNotExist) && *tag == "" {
		fmt.Println("without the Mac: there is no " + update.MacFile)
		r.Mac, err = nil, nil
	}
	check(err)
	b, err := json.MarshalIndent(r, "", "  ")
	check(err)
	check(os.WriteFile(filepath.Join(*out, update.ReleaseFile), append(b, '\n'), 0o644))

	z, err := os.Create(filepath.Join(*out, brand.ID+"-windows.zip"))
	check(err)
	w := zip.NewWriter(z)
	for _, x := range [][2]string{{exe, brand.ID + ".exe"}, {"docs/start.txt", "使用说明 Read me.txt"}, {"LICENSE", "LICENSE.txt"}, {"NOTICE", "NOTICE.txt"}, {"web/third-party.txt", "THIRD-PARTY LICENSES.txt"}} {
		b, err := os.ReadFile(x[0])
		check(err)
		if strings.HasSuffix(x[1], ".txt") { // for Notepad
			b = []byte(strings.ReplaceAll(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n", "\r\n"))
		}
		e, err := w.CreateHeader(&zip.FileHeader{Name: brand.ID + "/" + x[1], Method: zip.Deflate, Modified: time.Now().UTC()})
		check(err)
		_, err = e.Write(b)
		check(err)
	}
	check(w.Close())
	check(z.Close())

	// For the page of the release on GitHub.
	check(os.WriteFile(filepath.Join(*out, "notes.md"), []byte(notes["zh"]+"\n\n"+notes["en"]+"\n\n"+first), 0o644))
	fmt.Println(version)
}
