// This makes the list of the plugin market (see internal/market), or tries the
// plugins in market/ on this computer.
//
//	go run ./tools/market -out dist          the list, from here and from GitHub
//	go run ./tools/market -seal dist         the list and its proof in one file
//	go run ./tools/market -verify dist       check that file the way programs do
//	go run ./tools/market -try               start every plugin of market/ once
//	go run ./tools/market -numbers           ask for the stars and downloads of ours
//
// The same for the catalogue, which holds what others put into the MCP Registry:
//
//	go run ./tools/market -catalogue dist
//	go run ./tools/market -seal-catalogue dist
//	go run ./tools/market -verify-catalogue dist
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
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
	numbers := flag.Bool("numbers", false, "ask for stars and downloads")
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
	case *numbers:
		err = showNumbers()
	default:
		err = errors.New("say -out, -seal, -verify, -try, -numbers, -catalogue, -seal-catalogue or -verify-catalogue")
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

func onBranch(ctx context.Context, branch, file string) ([]byte, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://raw.githubusercontent.com/"+market.Ours+"/"+branch+"/"+file, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// published is when the catalogue that programs get was made, 0 without one.
func published(ctx context.Context) int64 {
	b, err := onBranch(ctx, market.CatalogueBranch, market.CatalogueFile)
	if err != nil {
		return 0
	}
	c, err := market.OpenCatalogue(b)
	if err != nil {
		return 0
	}
	return c.Made
}

// now is the list that programs get at present.
func now(ctx context.Context) *market.List {
	b, err := onBranch(ctx, market.Branch, market.File)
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
	if stars, weekly := c.Known(); os.Getenv("GITHUB_TOKEN") != "" && (stars < 3000 || weekly < 3000) {
		// Better the numbers of yesterday than none, but not for ever.
		if made := published(ctx); time.Since(time.Unix(made, 0)) < 72*time.Hour {
			return fmt.Errorf("only %d stars and %d downloads are known, so the catalogue from before stays", stars, weekly)
		}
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

// showNumbers asks for the stars and downloads of our own plugins, to see that
// GitHub, npm and PyPI still answer the way this program asks.
func showNumbers() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	own, err := market.Own(os.DirFS("."))
	if err != nil {
		return err
	}
	stars, err := market.OwnStars(ctx, os.Getenv("GITHUB_TOKEN"), own)
	if err != nil {
		return err
	}
	var all []market.Package
	for i := range own.Plugins {
		if p, ok := market.PackageOf(&own.Plugins[i].Plugin); ok {
			all = append(all, p)
		}
	}
	got := market.Weekly(ctx, all, func(s string) { fmt.Println(s) })
	for i := range own.Plugins {
		l := &own.Plugins[i]
		p, _ := market.PackageOf(&l.Plugin)
		fmt.Printf("%-24s %8d stars  %-44s %d\n", l.Key(), stars[l.Key()], p.Kind+" "+p.Name, got[p])
	}
	if len(got) == 0 {
		return errors.New("no downloads are known")
	}
	return nil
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

// wantsKey says whether a service on the network answered, but not to us.
func wantsKey(p *plugin.Plugin, v hub.View) bool {
	return p.Run == nil && v.State != hub.Running &&
		(strings.Contains(v.Arg, "HTTP 401") || strings.Contains(v.Arg, "HTTP 400") && strings.Contains(v.Arg, "Authorization"))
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
	// The one for Slack reads who is in the workspace before it answers, and the
	// key "demo" has none. For us it need not.
	slack := filepath.Join(folders, "slack", "plugin.json")
	b, err := os.ReadFile(slack)
	if err != nil {
		return err
	}
	if err := os.WriteFile(slack, bytes.Replace(b, []byte(`"--transport"`), []byte(`"--no-cache", "--transport"`), 1), 0o644); err != nil {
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
		if !p.Supported(false) {
			fmt.Printf("%-16s is not for this system\n", p.ID)
			continue
		}
		// Nobody signs in here. With "demo" for a key, a plugin has to start and
		// list its tools all the same.
		values := map[string]string{}
		for _, s := range p.Settings {
			if s.Key == "folder" {
				values[s.Key] = work
			} else if s.Required {
				values[s.Key] = "demo"
			}
		}
		if err := h.SetSettings(p.ID, values); err != nil {
			return err
		}
		if err := h.Start(p.ID, p.Digest); err != nil {
			bad = append(bad, fmt.Errorf("%s: %w", p.ID, err))
			continue
		}
		var v hub.View
		for until := time.Now().Add(5 * time.Minute); time.Now().Before(until); time.Sleep(300 * time.Millisecond) {
			all := h.View().Plugins
			v = all[slices.IndexFunc(all, func(x hub.View) bool { return x.ID == p.ID })]
			if v.State == hub.Running || v.State == hub.Failed || wantsKey(p, v) {
				break
			}
		}
		if wantsKey(p, v) {
			fmt.Printf("%-16s answers, and shows its tools only to a real key\n", p.ID)
			h.Stop(p.ID)
			continue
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
		fmt.Printf("%-16s runs, %d tools\n", p.ID, len(v.Tools))
		h.Stop(p.ID)
	}
	return errors.Join(bad...)
}
