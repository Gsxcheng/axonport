// Package blender finds Blender on this computer and its settings.
package blender

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var numbered = regexp.MustCompile(`^(\d+)\.(\d+)$`)

// Version is the folder next to the program that carries its version, such as 5.2.
func Version(exe string) string {
	l, err := os.ReadDir(filepath.Dir(exe))
	if err != nil {
		return ""
	}
	best := ""
	for _, e := range l {
		if e.IsDir() && numbered.MatchString(e.Name()) && (best == "" || newer(e.Name(), best)) {
			best = e.Name()
		}
	}
	return best
}

func newer(a, b string) bool {
	x, y := numbered.FindStringSubmatch(a), numbered.FindStringSubmatch(b)
	x1, _ := strconv.Atoi(x[1])
	y1, _ := strconv.Atoi(y[1])
	x2, _ := strconv.Atoi(x[2])
	y2, _ := strconv.Atoi(y[2])
	return x1 > y1 || x1 == y1 && x2 > y2
}

// Is says whether exe is a Blender program.
func Is(exe string) bool {
	i, err := os.Stat(exe)
	return err == nil && i.Mode().IsRegular() && strings.EqualFold(filepath.Base(exe), "blender.exe") && Version(exe) != ""
}

// newest finds the latest Blender that ok lets through in folders whose names
// begin with blender, in any of the places or one step further in.
func newest(places []string, ok func(string) bool) (best string) {
	var look func(dir string, deeper bool)
	look = func(dir string, deeper bool) {
		l, _ := os.ReadDir(dir)
		for _, e := range l {
			if len(e.Name()) < 7 || !strings.EqualFold(e.Name()[:7], "blender") || strings.EqualFold(e.Name(), "blender.exe") {
				continue
			}
			d := filepath.Join(dir, e.Name())
			if p := filepath.Join(d, "blender.exe"); Is(p) && ok(p) && (best == "" || newer(Version(p), Version(best))) {
				best = p
			}
			if deeper {
				look(d, false)
			}
		}
	}
	for _, p := range places {
		look(p, true)
	}
	return best
}

// Settings is the folder with the user's settings and add-ons, or nothing when
// Blender was never used.
func Settings(exe, appData string) string {
	for _, d := range []string{filepath.Join(filepath.Dir(exe), "portable"), filepath.Join(appData, "Blender Foundation", "Blender", Version(exe))} {
		if i, err := os.Stat(d); err == nil && i.IsDir() && Version(exe) != "" {
			return d
		}
	}
	return ""
}

// ours are the parts of the settings that Blender needs to be as the user
// knows it. Caches and what add-ons left lying around stay out.
var ours = []string{"config", "scripts", "extensions", "datafiles"}

// Copy brings the settings to a new folder.
func Copy(from, to string) error {
	for _, d := range ours {
		if _, err := os.Stat(filepath.Join(from, d)); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := tree(filepath.Join(from, d), filepath.Join(to, d), nil); err != nil {
			return err
		}
	}
	return nil
}

func tree(from, to string, above []fs.FileInfo) error {
	me, err := os.Stat(from)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(above, func(i fs.FileInfo) bool { return os.SameFile(i, me) }) {
		return nil // a link that leads back into itself
	}
	above = append(slices.Clone(above), me)
	l, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	for _, e := range l {
		src, dst := filepath.Join(from, e.Name()), filepath.Join(to, e.Name())
		// Add-ons that someone works on are often links; their contents count.
		switch i, err := os.Stat(src); {
		case err != nil: // a link that leads nowhere
		case i.IsDir() && e.Name() != "__pycache__" && e.Name() != ".git":
			err = tree(src, dst, above)
			if err != nil {
				return err
			}
		case i.Mode().IsRegular():
			if err := file(src, dst); err != nil {
				return err
			}
		}
	}
	return nil
}

func file(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Scenes lists the .blend files in a folder and the folders in it, the latest
// first. Names use /.
func Scenes(dir string, most int) []string {
	type scene struct {
		name string
		at   int64
	}
	var l []scene
	seen := 0
	filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(dir, p)
		if err != nil {
			return nil
		}
		if seen++; seen > 20000 {
			return fs.SkipAll
		}
		if e.IsDir() && (strings.Count(rel, string(filepath.Separator)) >= 3 || rel != "." && strings.HasPrefix(e.Name(), ".")) {
			return fs.SkipDir
		}
		if i, err := e.Info(); err == nil && i.Mode().IsRegular() && strings.EqualFold(filepath.Ext(p), ".blend") {
			l = append(l, scene{filepath.ToSlash(rel), i.ModTime().UnixNano()})
		}
		return nil
	})
	slices.SortFunc(l, func(a, b scene) int { return int(min(1, max(-1, b.at-a.at))) })
	out := []string{}
	for _, s := range l[:min(len(l), most)] {
		out = append(out, s.name)
	}
	return out
}
