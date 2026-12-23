package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hub.local/internal/hub"
	"hub.local/internal/plugin"
	"hub.local/internal/update"
)

func TestTakeOver(t *testing.T) {
	put := func(dir, name, text string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := func(dir, name string) string {
		b, _ := os.ReadFile(filepath.Join(dir, name))
		return string(b)
	}
	for _, c := range []struct {
		name string
		old  []string
		want string
	}{
		{"nothing earlier", nil, ""},
		{"only the first build", []string{"mcp-powerstrip"}, "mcp-powerstrip"},
		{"only the second build", []string{"omniport"}, "omniport"},
		{"both: the later build wins", []string{"mcp-powerstrip", "omniport"}, "omniport"},
	} {
		t.Run(c.name, func(t *testing.T) {
			base := t.TempDir()
			for _, id := range c.old {
				put(filepath.Join(base, id), "config.json", id)
				put(filepath.Join(base, id), "secrets.json", "s-"+id)
			}
			data := filepath.Join(base, "now")
			os.MkdirAll(data, 0o700)
			took, err := takeOver(data)
			if err != nil || took != (c.want != "") || got(data, "config.json") != c.want {
				t.Fatalf("took=%v err=%v config=%q", took, err, got(data, "config.json"))
			}
			if c.want == "" {
				return
			}
			if got(data, "secrets.json") != "s-"+c.want {
				t.Fatal("tokens not taken over")
			}
			put(data, "config.json", "mine")
			if took, _ := takeOver(data); took || got(data, "config.json") != "mine" {
				t.Fatal("a second start must not overwrite settings")
			}
		})
	}
}

// The levels that the plugins in this repository come with.
func TestBundledLevels(t *testing.T) {
	for _, c := range []struct {
		id, tool string
		args     []string
		want     plugin.Level
	}{
		{"blender", "execute_blender_code", []string{"code"}, plugin.Auto},
		{"blender", "get_scene_info", []string{"query", "root", "fields"}, plugin.Allow},
		{"blender", "get_addon_status", nil, plugin.Allow},
		{"blender", "get_addon_status", []string{"update"}, plugin.Ask}, // installs software
		{"blender", "look", []string{"mode", "user_prompt"}, plugin.Allow},
		{"blender", "look", []string{"image"}, plugin.Ask}, // reads any picture file
		{"blender", "import_asset", nil, plugin.Ask},
		{"blender", "generate_3d", nil, plugin.Ask},
		{"blender", "render_cloud", nil, plugin.Ask},
		{"blender", "something_new", nil, plugin.Ask},
		{"telegram", "get_history", []string{"chat_id"}, plugin.Allow},
		{"telegram", "open_photo", []string{"chat_id", "save_path"}, plugin.Ask}, // writes a file
		{"telegram", "send_message", nil, plugin.Ask},
		{"telegram", "get_invite_link", nil, plugin.Ask},
		{"openchatcut", "read_project", nil, plugin.Allow},
		{"openchatcut", "read_local_text_file", nil, plugin.Ask},
		{"openchatcut", "begin_edit_session", nil, plugin.Ask},
		{"app-sandbox", "vm_list", nil, plugin.Allow},
		{"app-sandbox", "file_transfer_start", nil, plugin.Ask},
		{"app-sandbox", "file_list", nil, plugin.Ask},
		{"app-sandbox", "ssh_write", nil, plugin.Ask},
	} {
		b, err := pluginsFS.ReadFile("plugins/" + c.id + "/plugin.json")
		if err != nil {
			t.Fatal(err)
		}
		m, err := plugin.Parse(b)
		if err != nil {
			t.Fatal(c.id, err)
		}
		if got := m.Rule(c.tool).For(c.args); got != c.want {
			t.Errorf("%s %s %v: %s, want %s", c.id, c.tool, c.args, got, c.want)
		}
	}
}

func TestRenewBundledPlugins(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "plugins")
	if err := unpack(dir); err != nil {
		t.Fatal(err)
	}
	file := func(id string) string { return filepath.Join(dir, id, "plugin.json") }
	fresh, _ := os.ReadFile(file("blender"))
	old, err := os.ReadFile("testdata/blender-0.1.json")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(file("blender"), old, 0o644)
	os.WriteFile(file("telegram"), []byte("mine"), 0o644)
	if err := unpack(dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file("blender")); string(b) != string(fresh) {
		t.Error("the plugin of an earlier build was not brought up to date")
	}
	if b, _ := os.ReadFile(file("telegram")); string(b) != "mine" {
		t.Error("a changed plugin was overwritten")
	}
}

func TestQuestion(t *testing.T) {
	a := &hub.Ask{Name: "Blender", Tool: "run", Text: "a\nb", Note: plugin.Text{"zh": "小心", "en": "careful"}}
	if q := question(a, true); !strings.Contains(q.Note, "小心") || !strings.Contains(q.Countdown, "共 2 行") || strings.Count(q.Countdown, "%") != 1 {
		t.Errorf("%+v", q)
	}
	if q := question(a, false); !strings.Contains(q.Note, "careful") || strings.Count(q.Countdown, "%") != 1 {
		t.Errorf("%+v", q)
	}
}

// The version is in three places: the program, its file properties and what
// people read about it.
func TestVersionIsTheSameEverywhere(t *testing.T) {
	b, err := os.ReadFile("winres/winres.json")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), `"`+version+`.0"`) + strings.Count(string(b), `"`+version+`"`); n != 5 {
		t.Errorf("winres/winres.json names %s %d times", version, n)
	}
	b, err = os.ReadFile("CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := update.Notes(string(b), version); err != nil {
		t.Error(err)
	}
}
