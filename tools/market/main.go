// This makes the list of the plugin market (see internal/market), or tries the
// plugins in market/ on this computer.
//
//	go run ./tools/market -out dist          the list, from here and from GitHub
//	go run ./tools/market -seal dist         the list and its proof in one file
//	go run ./tools/market -verify dist       check that file the way programs do
//	go run ./tools/market -try               start every plugin of market/ once
//	go run ./tools/market -stars             ask GitHub for the stars of ours
//
// The same for the catalogue, which holds what others put into the MCP Registry:
//
//	go run ./tools/market -catalogue dist
//	go run ./tools/market -seal-catalogue dist
//	go run ./tools/market -verify-catalogue dist
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"hub.local/internal/hub"
	"hub.local/internal/market"
	"hub.local/internal/plugin"
	"hub.local/internal/proc"
)

func main() {
	out := flag.String("out", "", "folder for the new list")
	seal := flag.String("seal", "", "folder with a list and a proof")
	verify := flag.String("verify", "", "folder with the sealed list")
	try := flag.Bool("try", false, "start the plugins")
	stars := flag.Bool("stars", false, "ask for the stars")
	catalogue := flag.String("catalogue", "", "folder for the new catalogue")
	sealCatalogue := flag.String("seal-catalogue", "", "folder with a catalogue and a proof")
	verifyCatalogue := flag.String("verify-catalogue", "", "folder with the sealed catalogue")
	flag.Parse()
	var err error
	switch {
	case *out != "":
		err = build(*out)
	case *seal != "":
		err = join(*seal, "list.json", market.File, market.Seal)
	case *catalogue != "":
		err = collect(*catalogue)
	case *sealCatalogue != "":
		err = join(*sealCatalogue, packedFile, market.CatalogueFile, market.SealCatalogue)
	case *verifyCatalogue != "":
		var b []byte
		if b, err = os.ReadFile(filepath.Join(*verifyCatalogue, market.CatalogueFile)); err == nil {
			var c *market.Catalogue
			if c, err = market.OpenCatalogue(b); err == nil {
				fmt.Println("the catalogue is fine:", len(c.Servers), "servers")
			}
		}
	case *verify != "":
		var b []byte
		if b, err = os.ReadFile(filepath.Join(*verify, market.File)); err == nil {
			var l *market.List
			if l, err = market.Open(b); err == nil {
				fmt.Println("the list is fine:", len(l.Plugins), "plugins")
			}
		}
	case *try:
		err = tryAll()
	case *stars:
		err = showStars()
	default:
		err = errors.New("say -out, -seal, -verify, -try, -stars, -catalogue, -seal-catalogue or -verify-catalogue")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// build writes list.json, or nothing when what is out there is still good.
func build(dir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Minute)
	defer cancel()
	commit, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		return err
	}
	before := now(ctx)
	l, err := market.Build(ctx, ".", strings.TrimSpace(string(commit)), os.Getenv("GITHUB_TOKEN"), before, func(s string) { fmt.Println(s) })
	if err != nil {
		return err
	}
	l.Made = time.Now().Unix()
	if before != nil && market.Same(before, l) && time.Since(time.Unix(before.Made, 0)) < 20*time.Hour {
		fmt.Println("nothing changed")
		return nil
	}
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	fmt.Println(len(l.Plugins), "plugins,", len(l.Withdrawn), "withdrawn")
	return os.WriteFile(filepath.Join(dir, "list.json"), b, 0o644)
}

// now is the list that programs get at present.
func now(ctx context.Context) *market.List {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://raw.githubusercontent.com/"+market.Ours+"/"+market.Branch+"/"+market.File, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}
	l, err := market.Open(b)
	if err != nil {
		fmt.Println("no list to go on from:", err)
		return nil
	}
	return l
}

const packedFile = "catalogue.json.gz"

func collect(dir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Minute)
	defer cancel()
	own, err := market.Own(os.DirFS("."))
	if err != nil {
		return err
	}
	c, err := market.Collect(ctx, os.Getenv("GITHUB_TOKEN"), own.Withdrawn, func(s string) { fmt.Println(s) })
	if err != nil {
		return err
	}
	c.Made = time.Now().Unix()
	b, err := c.Pack()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	fmt.Println(len(b)>>10, "KB")
	return os.WriteFile(filepath.Join(dir, packedFile), b, 0o644)
}

func showStars() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	own, err := market.Own(os.DirFS("."))
	if err != nil {
		return err
	}
	got, err := market.OwnStars(ctx, os.Getenv("GITHUB_TOKEN"), own)
	for _, k := range slices.Sorted(maps.Keys(got)) {
		fmt.Printf("%-24s %d\n", k, got[k])
	}
	return err
}

func join(dir, from, to string, seal func(list, proof []byte) ([]byte, error)) error {
	list, err := os.ReadFile(filepath.Join(dir, from))
	if err != nil {
		return err
	}
	proof, err := os.ReadFile(filepath.Join(dir, "provenance.json"))
	if err != nil {
		return err
	}
	b, err := seal(list, proof)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, to), b, 0o644)
}

// tryAll starts each plugin the way the program does, asks for its tools, and
// compares them with those that plugin.json speaks of.
func tryAll() error {
	proc.Setup()
	tmp, err := os.MkdirTemp("", "try-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	folders := filepath.Join(tmp, "plugins")
	if err := os.CopyFS(folders, os.DirFS("market")); err != nil {
		return err
	}
	work := filepath.Join(tmp, "my work") // for the setting "folder"; a space is easily got wrong
	if err := exec.Command("git", "init", "-q", work).Run(); err != nil {
		return err
	}
	h, err := hub.New(hub.Options{DataDir: filepath.Join(tmp, "data"), PluginsDir: folders})
	if err != nil {
		return err
	}
	defer h.Close()
	h.Rescan()
	var bad []error
	for _, f := range plugin.Scan(folders) {
		if f.Err != nil {
			bad = append(bad, fmt.Errorf("%s: %w", f.Folder, f.Err))
			continue
		}
		p := f.Plugin
		if p.Loose() {
			bad = append(bad, fmt.Errorf("%s: the command names no version", p.ID))
		}
		if slices.ContainsFunc(p.Settings, func(s plugin.Setting) bool { return s.Key == "folder" }) {
			if err := h.SetSettings(p.ID, map[string]string{"folder": work}); err != nil {
				return err
			}
		}
		if err := h.Start(p.ID, p.Digest); err != nil {
			bad = append(bad, fmt.Errorf("%s: %w", p.ID, err))
			continue
		}
		var v hub.View
		for until := time.Now().Add(5 * time.Minute); time.Now().Before(until); time.Sleep(300 * time.Millisecond) {
			all := h.View().Plugins
			v = all[slices.IndexFunc(all, func(x hub.View) bool { return x.ID == p.ID })]
			if v.State == hub.Running || v.State == hub.Failed {
				break
			}
		}
		if v.State != hub.Running {
			log, _ := h.Logs(p.ID)
			bad = append(bad, fmt.Errorf("%s does not run: %s\n%s", p.ID, v.Arg, strings.Join(log, "\n")))
			continue
		}
		have := map[string]bool{}
		for _, t := range v.Tools {
			have[t.Name] = t.Description != ""
		}
		for _, r := range p.Access {
			for _, t := range r.Tools {
				if !strings.ContainsAny(t, "*?[") && !have[t] {
					bad = append(bad, fmt.Errorf("%s has no tool %q", p.ID, t))
				}
			}
		}
		fmt.Printf("%-12s runs, %d tools\n", p.ID, len(v.Tools))
		h.Stop(p.ID)
	}
	return errors.Join(bad...)
}
