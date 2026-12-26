package update

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"hub.local/internal/brand"
)

const (
	mine     = MacFile
	ordinary = "~/Applications" // for those who may not write to /Applications
)

func (r *Release) part() bool {
	if r.Mac == nil {
		return false
	}
	r.File, r.Size, r.SHA256 = r.Mac.File, r.Mac.Size, r.Mac.SHA256
	return true
}

// Whole is what gets replaced: the app that the program is in. A program that
// lies there by itself, as after building it, stays as it is.
func Whole(exe string) (path string, can bool) {
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	return app, strings.HasSuffix(app, ".app") && program(app) == exe
}

func program(whole string) string { return filepath.Join(whole, "Contents", "MacOS", brand.ID) }

// Both have a dot in front, so that nobody sees a second app in the folder.
func beside(whole string) string { return hidden(whole, ".new.app") }

func parted(whole string) (stem, end string) { return hidden(whole, ".old"), ".app" }

func hidden(whole, end string) string {
	return filepath.Join(filepath.Dir(whole), "."+strings.TrimSuffix(filepath.Base(whole), ".app")+end)
}

// put unpacks the checked archive. It holds one app.
func put(b []byte, to string) error {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return err
	}
	if err := os.RemoveAll(to); err != nil {
		return err
	}
	if err := os.Mkdir(to, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(to)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, f := range z.File {
		_, name, _ := strings.Cut(strings.TrimSuffix(f.Name, "/"), "/") // without the name of the app
		if f.FileInfo().IsDir() {
			if name != "" {
				err = root.MkdirAll(name, 0o755)
			}
		} else if !f.Mode().IsRegular() || name == "" {
			err = errors.New("an odd file: " + f.Name)
		} else {
			err = one(root, name, f)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func one(root *os.Root, name string, f *zip.File) error {
	if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, f.Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(out, io.LimitReader(in, 400<<20))
	return errors.Join(err, out.Close())
}

// apart keeps the new version when what started this one cleans up behind it.
func apart(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
