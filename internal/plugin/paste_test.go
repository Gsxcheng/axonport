package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestFromText(t *testing.T) {
	for _, c := range []struct{ in, id, name, run, extra string }{
		{`uvx mcp-server-fetch`, "fetch", "Fetch", `uvx mcp-server-fetch`, "loose"},
		{`uvx --python 3.13 mcp-for-blender==2.7.0`, "for-blender", "For Blender", `uvx --python 3.13 mcp-for-blender==2.7.0`, ""},
		{`$ npx -y @modelcontextprotocol/server-filesystem "C:\my files" D:\work`, "filesystem", "Filesystem", `npx -y @modelcontextprotocol/server-filesystem "C:\my files" D:\work`, "loose"},
		{`npx -y @scope/tool-mcp@1.2.3`, "tool", "Tool", `npx -y @scope/tool-mcp@1.2.3`, ""},
		{"cmd /c npx -y kit-mcp@latest", "kit", "Kit", "cmd /c npx -y kit-mcp@latest", "loose"},
		{`node C:\apps\notes\dist\index.js`, "notes", "Notes", `node C:\apps\notes\dist\index.js`, ""},
		{`docker run -i --rm -e API_KEY=abc123 ghcr.io/github/github-mcp-server`, "github", "Github", `docker run -i --rm -e API_KEY=${set:API_KEY} ghcr.io/github/github-mcp-server`, "API_KEY=abc123"},
		{`FOO=1 BRAVE_API_KEY=zzz npx -y brave`, "brave", "Brave", `npx -y brave`, "env BRAVE_API_KEY=${set:BRAVE_API_KEY} FOO=1 BRAVE_API_KEY=zzz loose"},
		{`uvx tool==1 --api-key sk-1 --port 3 --token=t2`, "tool", "Tool", `uvx tool==1 --api-key ${set:api_key} --port 3 --token=${set:token}`, "api_key=sk-1 token=t2"},
		{`npx -y mcp-remote@0.1 https://a.example/mcp --header "Authorization: Bearer abc"`, "remote", "Remote", `npx -y mcp-remote@0.1 https://a.example/mcp --header "Authorization: Bearer ${set:Authorization}"`, "Authorization=abc"},
		{`uvx pg==1 postgresql://u:pw@db/x`, "pg", "Pg", `uvx pg==1 ${set:value}`, "value=postgresql://u:pw@db/x"},
		{"uvx \\\n  a-mcp==1 \\\n  --x", "a", "A", "uvx a-mcp==1 --x", ""},
		{`{"mcpServers":{"天气":{"command":"npx","args":["-y","weather-mcp@1.0"],"env":{"KEY":"<your key>","LANG":"zh"}}}}`, "weather", "天气", "npx -y weather-mcp@1.0", "env KEY=${set:KEY} LANG=zh KEY? "},
		{`"memory": {"command": "npx", "args": ["-y", "@m/server-memory@1.0"]},`, "memory", "memory", "npx -y @m/server-memory@1.0", ""},
		{`{"servers":{"gh":{"type":"http","url":"https://api.example/mcp/","headers":{"Authorization":"Bearer ${input:gh_pat}"}}},"inputs":[{"id":"gh_pat"}]}`, "gh", "gh", "", "url https://api.example/mcp/ Authorization=Bearer ${set:gh_pat} gh_pat?"},
		{`{"command":"uvx","args":["x==1","${HOME_DIR:-/tmp}"]}`, "x", "X", "uvx x==1 ${set:HOME_DIR}", "HOME_DIR=/tmp"},
		{`claude mcp add -s user -e TOKEN=abc my-thing -- npx -y thing@1`, "my-thing", "my-thing", "npx -y thing@1", "env TOKEN=${set:TOKEN} TOKEN=abc"},
		{`claude mcp add --transport http sentry https://mcp.sentry.example/mcp`, "sentry", "sentry", "", "url https://mcp.sentry.example/mcp"},
		{`http://127.0.0.1:8000/mcp`, "127-0-0-1-8000", "127.0.0.1:8000", "", "url http://127.0.0.1:8000/mcp"},
	} {
		m, values, err := FromText(c.in)
		if err != nil {
			t.Errorf("%s: %v", c.in, err)
			continue
		}
		run, extra := "", ""
		if m.Run != nil {
			run = Join(append([]string{m.Run.Command}, m.Run.Args...))
			if m.Run.Env != nil {
				extra += "env "
				for _, k := range []string{"BRAVE_API_KEY", "FOO", "KEY", "LANG", "TOKEN"} {
					if v, ok := m.Run.Env[k]; ok {
						extra += k + "=" + v + " "
					}
				}
			}
		} else {
			extra = "url " + m.HTTP.URL + " "
			for k, v := range m.HTTP.Headers {
				extra += k + "=" + v + " "
			}
		}
		for _, s := range m.Settings {
			if v := values[s.Key]; v != "" {
				extra += s.Key + "=" + v + " "
			} else {
				extra += s.Key + "? "
			}
		}
		if m.Loose() {
			extra += "loose"
		}
		if got, want := fmt.Sprint(m.ID, "|", m.Name, "|", run, "|", strings.TrimSpace(extra)), fmt.Sprint(c.id, "|", c.name, "|", c.run, "|", strings.TrimSpace(c.extra)); got != want {
			t.Errorf("%s\n got %s\nwant %s", c.in, got, want)
		}
		b, _ := json.Marshal(m) // what goes into the folder
		if _, err := Parse(b); err != nil {
			t.Errorf("%s: cannot be read again: %v", c.in, err)
		}
		for k, v := range values {
			if strings.Contains(string(b), v) && k != "HOME_DIR" {
				t.Errorf("%s: the value of %s is in the plugin file", c.in, k)
			}
		}
	}
	for _, bad := range []string{"", "  ", "npm i && npm start", "a\nb", `{"mcpServers":{}}`, `{"mcpServers":{"a":{"command":"x"},"b":{"command":"y"}}}`, `{"a":`, `uvx "x`, "https://a.example/sse", `{"x":{"type":"sse","url":"https://a.example/y"}}`, "A=1", "claude mcp add x"} {
		_, _, err := FromText(bad)
		var p *Problem
		if !errors.As(err, &p) || p.Say["zh"] == "" {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
