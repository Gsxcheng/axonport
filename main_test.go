package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"hub.local/internal/hub"
	"hub.local/internal/plugin"
	"hub.local/internal/review"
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
	two := func(zh, en string) plugin.Text { return plugin.Text{"zh": zh, "en": en} }
	a := &hub.Ask{Name: "Blender", Tool: "run", Text: "a\nb", Note: two("能做任何事。", "Anything goes."), Level: review.Danger,
		Do: []plugin.Text{two("删掉文件「a」", "Delete a")}, Files: two("找不回来", "gone"), Net: two("没联网", "offline"),
		Care: []plugin.Text{two("会卡", "it hangs")}, Why: []plugin.Text{two("第 1 行", "line 1")}}
	for _, chinese := range []bool{true, false} {
		q := question(a, chinese)
		i := map[bool]int{true: 0, false: 1}[chinese]
		for got, want := range map[string][2]string{
			q.LevelText: {"危险", "Dangerous"}, q.Do[0]: {"删掉文件「a」", "Delete a"}, q.Facts[0][1]: {"找不回来", "gone"},
			q.Facts[2][1]: {"会卡", "it hangs"}, q.Unproved: {"AI 没说为什么要做这件事", "The AI did not say what this is for"},
			q.Note: {"【危险】删掉文件「a」", "【Dangerous】Delete a"}} {
			if got != want[i] {
				t.Errorf("%q, want %q", got, want[i])
			}
		}
		if q.Always != "" || q.Reason != "" || strings.Count(q.Countdown, "%") != 1 || strings.Count(q.Queue, "%") != 1 {
			t.Errorf("%+v", q)
		}
		if w := strings.Join(q.Why, "\n"); !strings.Contains(w, [...]string{"第 1 行", "line 1"}[i]) || !strings.Contains(w, [...]string{"能做任何事", "Anything goes"}[i]) {
			t.Error(w)
		}
	}
	// The words of an AI stand apart, and change nothing about the rest.
	a.Reason, a.From, a.Tooled = "普通操作", "Claude Code", true
	a.Often, a.Always = []plugin.Text{two("放新文件", "new files")}, []plugin.Text{two("写到 x", "write to x")}
	q := question(a, true)
	if q.LevelText != "危险" || q.Reason != "AI 说：普通操作" || !strings.Contains(q.Unproved, "没有核对") || q.Wants != "「Claude Code」想用它做这件事：" ||
		q.Always != "始终允许" || !strings.Contains(q.Hint, "放新文件") || !strings.Contains(q.Facts[2][1], "能做任何事") {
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

// TestNoNamesOfTools keeps the names of attack tools out of what is built into
// the program, also out of its lists of things to ask about. Virus scanners
// take a program that holds one for the tool itself. Leave the name out then,
// and do not write it in some other way to get past them.
func TestNoNamesOfTools(t *testing.T) {
	names := regexp.MustCompile(`(?i)mimikatz|mimilib|sekurlsa|logonpasswords|gentilkiwi|lazagne|meterpreter|metasploit|cobalt ?strike|rubeus|sharphound|bloodhound|pwdump|gsecdump|procdump|psexec`)
	n := 0
	for _, dir := range []string{"main.go", "helper.go", "internal", "web", "plugins", "market"} {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasSuffix(p, "_test.go") || strings.Contains(p, "testdata") {
				return err
			}
			b, err := os.ReadFile(p)
			if m := names.Find(b); m != nil {
				t.Errorf("%s holds %q", p, m)
			}
			n++
			return err
		})
		if err != nil {
			t.Error(err)
		}
	}
	if n < 50 {
		t.Errorf("only %d files were read", n)
	}
}
