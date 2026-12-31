package hub

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"hub.local/internal/icon"
	"hub.local/internal/market"
	"hub.local/internal/plugin"
)

func TestIconSources(t *testing.T) {
	ours := func(id, home string, n int64) string {
		return listingLook(&market.Listing{Repo: market.Ours, Path: "market/" + id, Account: n, Plugin: plugin.Manifest{ID: id, Homepage: home}})
	}
	sha := strings.Repeat("a", 40)
	for got, want := range map[string]string{
		ours("figma", "https://github.com/GLips/Figma-Context-MCP", 7):                          "app:figma",
		ours("notion", "https://github.com/makenotion/notion-mcp-server", 7):                    "app:notion|by:7",
		ours("time", "https://github.com/modelcontextprotocol/servers/tree/main/src/time", 0):   "by:@modelcontextprotocol",
		ours("google-maps", "https://developers.google.com/maps/ai/grounding-lite", 0):          "by:@googlemaps",
		listingLook(&market.Listing{Repo: "ann/slack", Commit: sha, Path: "slack", Account: 5}): "in:ann/slack@" + sha + "/slack|by:5",
		listingLook(&market.Listing{Repo: "ann/slack"}):                                         "by:@ann",
		entryLook("io.github.ann/x", "ann/x", true, 9):                                          "by:9",
		entryLook("io.github.eve/x", "microsoft/x", false, 9):                                   "by:@eve", // not Microsoft's
		entryLook("com.example/x", "microsoft/x", false, 0):                                     "",
	} {
		if got != want {
			t.Errorf("%q, not %q", got, want)
		}
	}
	for what, want := range map[string]string{
		"by:12":                            "https://avatars.githubusercontent.com/u/12?s=96&v=4",
		"by:@ann":                          "https://github.com/ann.png?size=96",
		"in:ann/slack@" + sha + "/":        market.Raw + "/ann/slack/" + sha + "/icon.png",
		"in:ann/slack@" + sha + "/a/b":     market.Raw + "/ann/slack/" + sha + "/a/b/icon.png",
		"in:ann/slack@" + sha + "/../../x": "",
		"in:ann/slack@main/a":              "",
		"by:@ann/../x":                     "",
		"by:-1":                            "",
		"https://example.com/x.png":        "",
		"app:blender":                      "",
	} {
		if got, ok := webAddress(what); ok != (want != "") || ok && got != want {
			t.Errorf("%s: %q", what, got)
		}
	}
}

func TestIcons(t *testing.T) {
	dir := t.TempDir()
	h, err := New(Options{Version: "test", DataDir: filepath.Join(dir, "data"), PluginsDir: filepath.Join(dir, "plugins")})
	if err != nil {
		t.Fatal(err)
	}
	pic := []byte("picture")
	var mu sync.Mutex
	asked := map[string]int{}
	down := true
	h.icons.look = func(l []icon.Program) [][]byte {
		out := make([][]byte, len(l))
		for i, p := range l {
			if len(p.Names) > 0 && p.Names[0] == "Codex" {
				out[i] = pic
			}
		}
		return out
	}
	h.icons.get = func(_ context.Context, a string) ([]byte, error) {
		mu.Lock()
		defer mu.Unlock()
		asked[a]++
		if strings.Contains(a, "/none.png") {
			return nil, icon.ErrNone
		}
		if down {
			return nil, errors.New("no network")
		}
		return pic, nil
	}
	ask := []string{"ai:codex", "ai:opencode", "ai:gemini", "app:figma|by:@ann", "by:@none", "own:../../x", "nonsense", ""}
	settle := func() map[string]string {
		t.Helper()
		for range 200 {
			if got, more := h.Icons(ask); !more {
				return got
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("never done")
		return nil
	}
	if got, more := h.Icons(ask); !more || got["ai:codex"] != "" {
		t.Error("the first answer waited:", got)
	}
	got := settle()
	if got["ai:codex"] != asText(pic) || got["ai:opencode"] != "makers/opencode.svg" || got["ai:gemini"] != "" || got["app:figma|by:@ann"] != "" {
		t.Error(got)
	}
	settle()
	if n := asked["https://github.com/ann.png?size=96"]; n != 1 {
		t.Error("asked again at once:", n)
	}
	// Later GitHub answers, and the picture stays for the time without network.
	down = false
	h.icons.mu.Lock()
	clear(h.icons.have)
	h.icons.mu.Unlock()
	if got = settle(); got["app:figma|by:@ann"] != asText(pic) {
		t.Error(got)
	}
	down = true
	h.icons.mu.Lock()
	clear(h.icons.have)
	h.icons.mu.Unlock()
	if got = settle(); got["app:figma|by:@ann"] != asText(pic) || asked["https://github.com/ann.png?size=96"] != 2 {
		t.Error("not kept:", got, asked)
	}
	old := time.Now().Add(-4 * webFor)
	os.Chtimes(h.iconFile("by:@ann"), old, old)
	h.tidyIcons()
	if f, _ := filepath.Glob(filepath.Join(h.iconsDir(), "*")); len(f) != 0 {
		t.Error("left:", f)
	}
}
