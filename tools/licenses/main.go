// This writes web/third-party.txt: the license of every library that is built
// into the program. Run it after a change of go.mod: go run ./tools/licenses
// With -check it only says whether the file is up to date.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var licenseFile = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice)([-._].*)?$`)

type module struct {
	Path, Version, Dir string
	Main               bool
}

// licensed says whether a folder holds a license of its own.
func licensed(dir string) bool {
	files, _ := os.ReadDir(dir)
	return slices.ContainsFunc(files, func(f os.DirEntry) bool { return isLicense(f) })
}

func isLicense(f os.DirEntry) bool {
	return !f.IsDir() && licenseFile.MatchString(f.Name()) && !strings.HasSuffix(f.Name(), ".go")
}

func run() error {
	check := flag.Bool("check", false, "only compare")
	flag.Parse()
	mods := map[string]module{}
	for _, sys := range []string{"windows", "linux", "darwin"} {
		c := exec.Command("go", "list", "-deps", "-json=ImportPath,Dir,Module", ".")
		c.Env = append(os.Environ(), "GOOS="+sys, "GOARCH=amd64", "CGO_ENABLED=0")
		c.Stderr = os.Stderr
		out, err := c.Output()
		if err != nil {
			return err
		}
		for d := json.NewDecoder(bytes.NewReader(out)); ; {
			var p struct {
				ImportPath, Dir string
				Module          *module
			}
			if err := d.Decode(&p); err == io.EOF {
				break
			} else if err != nil {
				return err
			}
			if p.Module != nil && !p.Module.Main {
				mods[p.Module.Path] = *p.Module
				// Some libraries hold a part by someone else, with a license of its own.
				for dir, path := p.Dir, p.ImportPath; len(dir) > len(p.Module.Dir); dir, path = filepath.Dir(dir), pathpkg.Dir(path) {
					if licensed(dir) {
						mods[path] = module{Path: path, Dir: dir}
					}
				}
			}
		}
	}
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return err
	}
	list := []module{{Path: "The Go standard library", Dir: strings.TrimSpace(string(root))}}
	var names []string
	for p := range mods {
		names = append(names, p)
	}
	slices.Sort(names)
	for _, p := range names {
		list = append(list, mods[p])
	}
	// Many share the same text; say it once.
	texts, users := []string{}, map[string][]string{}
	for _, m := range list {
		files, err := os.ReadDir(m.Dir)
		if err != nil {
			return err
		}
		found := false
		for _, f := range files {
			if !isLicense(f) {
				continue
			}
			b, err := os.ReadFile(filepath.Join(m.Dir, f.Name()))
			if err != nil {
				return err
			}
			t := strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(string(b), "?"), "\r\n", "\n"))
			if users[t] == nil {
				texts = append(texts, t)
			}
			users[t] = append(users[t], m.Path)
			found = found || !strings.HasPrefix(strings.ToLower(f.Name()), "notice")
		}
		if !found {
			return fmt.Errorf("%s has no license file", m.Path)
		}
	}
	var o strings.Builder
	o.WriteString("The program contains these libraries. Each license is below the names it is for.\n")
	for _, t := range texts {
		o.WriteString("\n" + strings.Repeat("=", 78) + "\n" + strings.Join(users[t], "\n") + "\n" + strings.Repeat("-", 78) + "\n\n" + t + "\n")
	}
	to := filepath.Join("web", "third-party.txt")
	if *check {
		if old, err := os.ReadFile(to); err != nil || string(old) != o.String() {
			return errors.New(to + " is out of date: go run ./tools/licenses")
		}
		return nil
	}
	return os.WriteFile(to, []byte(o.String()), 0o644)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
