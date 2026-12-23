package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShippedPlugins(t *testing.T) {
	for _, root := range []string{"../../plugins", "../../examples"} {
		found := Scan(root)
		if len(found) == 0 {
			t.Errorf("nothing in %s", root)
		}
		for _, f := range found {
			if f.Err != nil {
				t.Errorf("%s: %v", f.Folder, f.Err)
			} else if f.Folder != f.Plugin.ID {
				t.Errorf("%s: the folder should be named after the id %s", f.Folder, f.Plugin.ID)
			}
		}
	}
}

func TestManifestErrors(t *testing.T) {
	for want, text := range map[string]string{
		"unknown field": `{"schema":1,"id":"a","name":"A","transport":"stdio","run":{"command":"x"},"comand":1}`,
		"schema is 2":   `{"schema":2,"id":"a","name":"A","transport":"stdio","run":{"command":"x"}}`,
		"id must be":    `{"schema":1,"id":"../a","name":"A","transport":"stdio","run":{"command":"x"}}`,
		"run.command":   `{"schema":1,"id":"a","name":"A","transport":"stdio"}`,
		"http.url":      `{"schema":1,"id":"a","name":"A","transport":"http"}`,
		"default":       `{"schema":1,"id":"a","name":"A","transport":"stdio","run":{"command":"x"},"settings":[{"key":"k","label":"K","secret":true,"default":"x"}]}`,
	} {
		if _, err := Parse([]byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}

func TestVars(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "port"), []byte("5199\r\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "h.json"), []byte("\ufeff"+`{"a":{"port":51152},"token":"t"}`), 0o600)
	t.Setenv("PS_TEST_DIR", dir)
	v := Vars{Dir: dir, Settings: map[string]string{"mine": "${env:PATH}"}, Defaults: map[string]string{"mine": "", "port": "${file:%PS_TEST_DIR%/port}"}}
	for in, want := range map[string]string{
		"p=${set:port}": "p=5199",
		"${json:%PS_TEST_DIR%/h.json#a.port}/${json:%PS_TEST_DIR%/h.json#token}": "51152/t",
		"${set:mine}": "${env:PATH}", // what a user typed is never expanded
		"plain $x":    "plain $x",
	} {
		if got, err := v.Expand(in); got != want || err != nil {
			t.Errorf("%s = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := v.Expand("${file:%PS_TEST_DIR%/none}"); err == nil {
		t.Error("a missing file should be an error")
	}
	if _, err := v.Expand("${set:other}"); err == nil {
		t.Error("an undeclared setting should be an error")
	}
}
