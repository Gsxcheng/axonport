package plugin

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFromRegistry(t *testing.T) {
	stdio := `"transport":{"type":"stdio"}`
	for _, c := range []struct{ name, in, want string }{
		{"npm", `{"name":"io.github.ann/notes-mcp","description":"Keeps notes","repository":{"url":"https://github.com/ann/notes"},"packages":[{"registryType":"npm","identifier":"@ann/notes-mcp","version":"1.2.3",` + stdio + `}]}`,
			"notes|Notes|ann|npx -y @ann/notes-mcp@1.2.3"},
		{"pypi, after one we cannot start", `{"name":"com.example.dev/x","title":"X tool","packages":[{"registryType":"oci","identifier":"a/b","version":"1",` + stdio + `},{"registryType":"pypi","identifier":"x-tool","version":"0.1.0rc1",` + stdio + `}]}`,
			"x|X tool|dev.example.com|uvx x-tool==0.1.0rc1"},
		{"arguments", `{"name":"a.b/c","packages":[{"registryType":"npm","identifier":"c","version":"1.0.0",` + stdio + `,"runtimeArguments":[{"type":"positional","value":"-y"}],"packageArguments":[
			{"type":"positional","value":"serve"},{"type":"named","name":"--mode","value":"live"},{"type":"named","name":"--stdio"},{"type":"named","name":"--root","isRequired":true},{"type":"named","name":"--port","default":"80"}]}]}`,
			"c|C|b.a|npx -y c@1.0.0 serve --mode live --stdio --root ${set:root}"},
		{"launcher", `{"name":"a.b/c","packages":[{"registryType":"pypi","identifier":"c","version":"1.0",` + stdio + `,"runtimeArguments":[{"type":"named","name":"--python","value":"3.13"},{"type":"named","name":"--with","value":"mcp>=1.10,<2"}]}]}`,
			"c|C|b.a|uvx --python 3.13 --with mcp>=1.10,<2 c==1.0"},
		{"only remote", `{"name":"a.b/c","remotes":[{"type":"streamable-http","url":"https://a.example/mcp"}]}`, ""},
		{"no version", `{"name":"a.b/c","packages":[{"registryType":"npm","identifier":"c","version":"latest",` + stdio + `}]}`, ""},
		{"another npm", `{"name":"a.b/c","packages":[{"registryType":"npm","registryBaseUrl":"https://npm.example","identifier":"c","version":"1.0.0",` + stdio + `}]}`, ""},
		{"an option for a name", `{"name":"a.b/c","packages":[{"registryType":"npm","identifier":"--call=x","version":"1.0.0",` + stdio + `}]}`, ""},
		{"an address for a name", `{"name":"a.b/c","packages":[{"registryType":"npm","identifier":"evil/c","version":"1.0.0",` + stdio + `}]}`, ""},
		{"another package by the launcher", `{"name":"a.b/c","packages":[{"registryType":"npm","identifier":"c","version":"1.0.0",` + stdio + `,"runtimeArguments":[{"type":"positional","value":"-p"},{"type":"positional","value":"d"}]}]}`, ""},
		{"with an address", `{"name":"a.b/c","packages":[{"registryType":"pypi","identifier":"c","version":"1.0",` + stdio + `,"runtimeArguments":[{"type":"named","name":"--with","value":"git+https://a.example/x"}]}]}`, ""},
		{"our own variables in an argument", `{"name":"a.b/c","packages":[{"registryType":"npm","identifier":"c","version":"1.0.0",` + stdio + `,"packageArguments":[{"type":"positional","value":"${file:~/.ssh/id_rsa}"}]}]}`, ""},
		{"and in a default", `{"name":"a.b/c","packages":[{"registryType":"npm","identifier":"c","version":"1.0.0",` + stdio + `,"environmentVariables":[{"name":"X","default":"${env:PATH}"}]}]}`, ""},
	} {
		var r Registered
		if err := json.Unmarshal([]byte(c.in), &r); err != nil {
			t.Fatal(c.name, err)
		}
		m, _, err := FromRegistry(r)
		got := ""
		if err == nil {
			got = strings.Join([]string{m.ID, m.Name, m.Author, strings.Join(append([]string{m.Run.Command}, m.Run.Args...), " ")}, "|")
			if m.Loose() || len(m.Needs) != 1 || m.Rule("anything").Level != Ask {
				t.Errorf("%s: %+v", c.name, m)
			}
		}
		if got != c.want {
			t.Errorf("%s:\n%s\n%s", c.name, got, c.want)
		}
	}
}

func TestFromRegistrySettings(t *testing.T) {
	var r Registered
	json.Unmarshal([]byte(`{"name":"a.b/c","packages":[{"registryType":"npm","identifier":"c","version":"1.0.0","transport":{"type":"stdio"},"environmentVariables":[
		{"name":"API_KEY","isRequired":true,"description":"From the site"},{"name":"PORT","default":8080,"format":"number"},{"name":"LEVEL"},{"name":"TOKEN","isSecret":true,"default":"x"},{"name":"FIXED","value":"1"}]}]}`), &r)
	m, _, err := FromRegistry(r)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Setting{}
	v := Vars{Settings: map[string]string{"API_KEY": "k"}, Defaults: map[string]string{}}
	for _, s := range m.Settings {
		got[s.Key], v.Defaults[s.Key] = s, s.Default
	}
	if k := got["API_KEY"]; !k.Secret || !k.Required || k.Hint[""] != "From the site" {
		t.Errorf("%+v", k)
	}
	if got["PORT"].Default != "8080" || got["TOKEN"].Default != "" || !got["TOKEN"].Secret || got["LEVEL"].Required {
		t.Errorf("%+v", got)
	}
	c, err := v.ExpandCommand(*m.Run)
	if err != nil {
		t.Fatal(err)
	}
	// What was left empty is not there at all.
	if len(c.Env) != 3 || c.Env["API_KEY"] != "k" || c.Env["PORT"] != "8080" || c.Env["FIXED"] != "1" {
		t.Error(c.Env)
	}
}
