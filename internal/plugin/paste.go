package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// FromText makes a plugin from what the README of an MCP server tells people
// to paste: one command line, a "claude mcp add …" line, the JSON for another
// client's settings, or the address of a server that is already running.
//
// Keys and passwords in it become secret settings, whose values are returned
// apart, so that they never get into the plugin's folder.
func FromText(text string) (*Manifest, map[string]string, error) {
	d := &draft{Values: map[string]string{}}
	d.Schema, d.Version = 1, "0.1.0"
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	var err error
	switch {
	case text == "":
		err = problem("先填一条命令。", "Enter a command first.")
	case len(text) > 64<<10:
		err = problem("内容太长了。", "This is too long.")
	case text[0] == '{' || text[0] == '"':
		err = d.json(text)
	default:
		err = d.line(text)
	}
	if err == nil {
		err = d.finish()
	}
	if err != nil {
		return nil, nil, err
	}
	return &d.Manifest, d.Values, nil
}

type draft struct {
	Manifest
	Values map[string]string
}

var (
	secretRe  = regexp.MustCompile(`(?i)key|token|secret|passw|pwd|credential|authorization|cookie`)
	blankRe   = regexp.MustCompile(`(?i)^(<[^>]*>|\[[^\]]*\]|\*+|x{3,}|\.{3}|…|.*\byour?[-_ ].*|.*[-_ ]here)$`)
	loginRe   = regexp.MustCompile(`://[^/\s:@]*:[^/\s@]+@`)
	inputRe   = regexp.MustCompile(`\$\{(?:input:([^}]+)|([A-Z_][A-Z0-9_]*)(?::-([^}]*))?)\}`)
	assignRe  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	headerRe  = regexp.MustCompile(`(?i)^(authorization|[a-z0-9-]*(?:key|token)):\s*(.+)$`)
	badKeyRe  = regexp.MustCompile(`[^A-Za-z0-9_]+`)
	versionRe = regexp.MustCompile(`(==|@\d|@v\d|:[0-9][^/]*$|@sha256)`)
)

// setting declares one and returns how to refer to it.
func (d *draft) setting(name, value string, secret, required bool) string {
	key := strings.Trim(badKeyRe.ReplaceAllString(name, "_"), "_")
	if key == "" || key[0] >= '0' && key[0] <= '9' {
		key = "key_" + key
	}
	key = key[:min(len(key), 36)]
	for n, base := 2, key; slices.ContainsFunc(d.Settings, func(s Setting) bool { return s.Key == key }); n++ {
		if d.Values[key] == value && value != "" {
			return "${set:" + key + "}"
		}
		key = fmt.Sprintf("%s_%d", base, n)
	}
	d.Settings = append(d.Settings, Setting{Key: key, Label: Text{"": name}, Secret: secret, Required: required})
	if value != "" {
		d.Values[key] = value
	}
	return "${set:" + key + "}"
}

// value takes one value over: as it is, or as a setting when it is a secret or
// a gap to fill in.
func (d *draft) value(name, v string) string {
	if strings.Contains(v, "${set:") {
		return v // from a command that was shown for a change
	}
	secret := secretRe.MatchString(name)
	if inputRe.MatchString(v) {
		return inputRe.ReplaceAllStringFunc(v, func(m string) string {
			g := inputRe.FindStringSubmatch(m)
			n := g[1] + g[2]
			return d.setting(n, g[3], secret || secretRe.MatchString(n), g[3] == "")
		})
	}
	if bearer, ok := strings.CutPrefix(v, "Bearer "); ok && secret {
		return "Bearer " + d.value(name, bearer)
	}
	switch {
	case blankRe.MatchString(v):
		return d.setting(name, "", secret, true)
	case v != "" && (secret || loginRe.MatchString(v)):
		return d.setting(name, v, true, true)
	}
	return v
}

func (d *draft) args(in []string) []string {
	out := make([]string, 0, len(in))
	for i, a := range in {
		if i > 0 && strings.HasPrefix(in[i-1], "-") && !strings.HasPrefix(a, "-") && !strings.Contains(in[i-1], "=") && secretRe.MatchString(in[i-1]) {
			out = append(out, d.value(strings.TrimLeft(in[i-1], "-"), a))
			continue
		}
		if g := headerRe.FindStringSubmatch(a); g != nil {
			out = append(out, g[1]+": "+d.value(g[1], g[2]))
			continue
		}
		if k, v, ok := strings.Cut(a, "="); ok && (strings.HasPrefix(k, "-") || assignRe.MatchString(a)) {
			out = append(out, k+"="+d.value(strings.TrimLeft(k, "-"), v))
			continue
		}
		out = append(out, d.value("value", a))
	}
	return out
}

func (d *draft) run(command string, args []string, env map[string]string) error {
	if command = strings.TrimSpace(command); command == "" {
		return problem("里面没有要运行的命令。", "There is no command in it.")
	}
	d.Transport = "stdio"
	d.Run = &Command{Command: command, Args: d.args(args)}
	names := make([]string, 0, len(env))
	for k := range env {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if d.Run.Env == nil {
			d.Run.Env = map[string]string{}
		}
		d.Run.Env[k] = d.value(k, env[k])
	}
	return nil
}

func (d *draft) connect(address string, headers map[string]string) error {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return problem("这个地址读不懂，要像 http://127.0.0.1:8000/mcp 这样。", "The address must look like http://127.0.0.1:8000/mcp.")
	}
	if strings.HasSuffix(strings.TrimRight(u.Path, "/"), "/sse") {
		return problem("这是旧的 SSE 地址，本软件只支持新的 Streamable HTTP，地址通常以 /mcp 结尾。", "This is an address of the old SSE kind. Only Streamable HTTP is supported, whose address usually ends in /mcp.")
	}
	d.Transport = "http"
	d.HTTP = &HTTP{URL: d.value("address", u.String())}
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if d.HTTP.Headers == nil {
			d.HTTP.Headers = map[string]string{}
		}
		d.HTTP.Headers[k] = d.value(k, headers[k])
	}
	return nil
}

// json reads the settings of other clients: {"mcpServers": {"name": {…}}},
// {"servers": …}, {"mcp": {"servers": …}}, one entry of these, or a bare one.
func (d *draft) json(text string) error {
	type server struct {
		Command   json.RawMessage   `json:"command"`
		Args      []string          `json:"args"`
		Env       map[string]string `json:"env"`
		URL       string            `json:"url"`
		ServerURL string            `json:"serverUrl"`
		HTTPURL   string            `json:"httpUrl"`
		Type      string            `json:"type"`
		Headers   map[string]string `json:"headers"`
	}
	bad := func(err error) error {
		return problem("这段 JSON 读不懂，看看是不是没复制全："+err.Error(), "This JSON cannot be read, perhaps a part is missing: "+err.Error())
	}
	var doc map[string]json.RawMessage
	err := json.Unmarshal([]byte(text), &doc)
	if err != nil {
		// READMEs often show an entry without the braces around it.
		if json.Unmarshal([]byte("{"+strings.TrimRight(text, ", \r\n\t")+"}"), &doc) != nil {
			return bad(err)
		}
	}
	for _, k := range []string{"mcp", "mcpServers", "servers"} {
		var in map[string]json.RawMessage
		if raw, ok := doc[k]; ok && json.Unmarshal(raw, &in) == nil {
			doc = in
		}
	}
	entry, name := []byte(nil), ""
	if doc["command"] != nil || doc["url"] != nil || doc["serverUrl"] != nil || doc["httpUrl"] != nil {
		entry, _ = json.Marshal(doc)
	} else {
		var names []string
		for k, raw := range doc {
			var o map[string]json.RawMessage
			if json.Unmarshal(raw, &o) == nil && k != "inputs" {
				names = append(names, k)
			}
		}
		sort.Strings(names)
		switch len(names) {
		case 0:
			return problem("这段 JSON 里没有 MCP。", "There is no MCP server in this JSON.")
		case 1:
			name, entry = names[0], doc[names[0]]
		default:
			return problem("一次加一个。这里有好几个："+strings.Join(names, "、"), "Add one at a time. This holds several: "+strings.Join(names, ", "))
		}
	}
	var s server
	if err := json.Unmarshal(entry, &s); err != nil {
		return bad(err)
	}
	d.Name = name
	for _, u := range []string{s.URL, s.HTTPURL, s.ServerURL} {
		if u != "" {
			if strings.EqualFold(s.Type, "sse") {
				u = strings.TrimRight(u, "/") + "/sse"
			}
			return d.connect(u, s.Headers)
		}
	}
	var command string
	if json.Unmarshal(s.Command, &command) != nil {
		var list []string
		if json.Unmarshal(s.Command, &list) != nil || len(list) == 0 {
			return problem("里面没有要运行的命令。", "There is no command in it.")
		}
		command, s.Args = list[0], append(list[1:], s.Args...)
	}
	if len(s.Args) == 0 && strings.Contains(command, " ") && !strings.ContainsAny(command, `/\`) {
		words, err := Split(command)
		if err != nil {
			return err
		}
		command, s.Args = words[0], words[1:]
	}
	return d.run(command, s.Args, s.Env)
}

func (d *draft) line(text string) error {
	for _, c := range []string{"\\\r\n", "\\\n", "^\r\n", "^\n", "`\r\n", "`\n"} { // lines that go on
		text = strings.ReplaceAll(text, c, " ")
	}
	text = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(text, "$ "), "> "))
	if strings.ContainsAny(text, "\r\n") {
		return problem("只填一条命令。这里有好几行。", "Enter one command. This has several lines.")
	}
	if strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://") {
		if !strings.Contains(text, " ") {
			return d.connect(text, nil)
		}
	}
	words, err := Split(text)
	if err != nil {
		return err
	}
	env := map[string]string{}
	for len(words) > 0 && assignRe.MatchString(words[0]) {
		k, v, _ := strings.Cut(words[0], "=")
		env[k], words = v, words[1:]
	}
	if len(words) > 3 && (words[0] == "claude" || words[0] == "codex" || words[0] == "gemini") && words[1] == "mcp" && words[2] == "add" {
		return d.added(words[3:], env)
	}
	if len(words) == 0 {
		return problem("里面没有要运行的命令。", "There is no command in it.")
	}
	for _, w := range words {
		if slices.Contains([]string{"&&", "||", "|", ";", "&", ">", ">>", "<"}, w) {
			return problem("只支持一条命令，不支持用 "+w+" 连起来的。", "Only one command works, not several joined with "+w+".")
		}
	}
	return d.run(words[0], words[1:], env)
}

// added reads the rest of "claude mcp add".
func (d *draft) added(w []string, env map[string]string) error {
	var plain []string
	headers := map[string]string{}
	for i := 0; i < len(w); i++ {
		a := w[i]
		if a == "--" {
			plain = append(plain, w[i+1:]...)
			break
		}
		flag, v, inline := strings.Cut(a, "=")
		if !strings.HasPrefix(a, "-") || len(plain) > 1 {
			plain = append(plain, a)
			continue
		}
		if !inline {
			if i++; i >= len(w) {
				break
			}
			v = w[i]
		}
		switch flag {
		case "-e", "--env":
			k, x, _ := strings.Cut(v, "=")
			env[k] = x
		case "-H", "--header":
			k, x, _ := strings.Cut(v, ":")
			headers[strings.TrimSpace(k)] = strings.TrimSpace(x)
		case "-t", "--transport":
			if v == "sse" {
				return d.connect("http://sse.invalid/sse", nil)
			}
		case "-s", "--scope":
		default:
			return problem("不认识的选项 "+flag+"。只填要运行的那条命令试试。", "Unknown option "+flag+". Try only the command it runs.")
		}
	}
	if len(plain) < 2 {
		return problem("里面没有要运行的命令。", "There is no command in it.")
	}
	d.Name = plain[0]
	if strings.HasPrefix(plain[1], "http://") || strings.HasPrefix(plain[1], "https://") {
		return d.connect(plain[1], headers)
	}
	return d.run(plain[1], plain[2:], env)
}

// Split cuts a command line into words. A backslash is an ordinary letter, as
// in Windows paths, unless a quote or a space follows it outside of quotes.
func Split(s string) ([]string, error) {
	var out []string
	var b strings.Builder
	quote, open := rune(0), false
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case quote != 0 && c == quote:
			quote = 0
		case c == '\\' && quote != '\'' && i+1 < len(r) && r[i+1] == '"':
			i++
			b.WriteRune('"')
		case quote != 0:
			b.WriteRune(c)
		case c == '"' || c == '\'':
			quote, open = c, true
		case c == ' ' || c == '\t' || c == '\u00a0':
			if open || b.Len() > 0 {
				out = append(out, b.String())
			}
			b.Reset()
			open = false
		default:
			b.WriteRune(c)
		}
	}
	if quote != 0 {
		return nil, problem("引号没有成对。", "A quote is not closed.")
	}
	if open || b.Len() > 0 {
		out = append(out, b.String())
	}
	return out, nil
}

// Join is the opposite of Split, to show a command as one line.
func Join(words []string) string {
	out := make([]string, len(words))
	for i, w := range words {
		if w == "" || strings.ContainsAny(w, " \t\"'") {
			w = `"` + strings.ReplaceAll(w, `"`, `\"`) + `"`
		}
		out[i] = w
	}
	return strings.Join(out, " ")
}

/* ---- names and what has to be installed ---- */

// takesValue holds the options of the usual launchers that are followed by a
// value which is not the package.
var takesValue = map[string][]string{
	"uvx":    {"--python", "-p", "--with", "--from", "--index-url", "--index"},
	"npx":    {"-p", "--package"},
	"docker": {"-e", "--env", "-v", "--volume", "--mount", "-p", "--publish", "--name", "--network", "--env-file", "-w", "--user"},
}

// launchers start something else; any other command is the program itself.
var launchers = []string{"uvx", "uv", "npx", "npm", "pnpm", "pnpx", "yarn", "bun", "bunx", "node", "deno", "tsx", "python", "python3", "py", "pipx", "docker", "podman"}

func base(command string) string {
	b := strings.ToLower(path.Base(strings.ReplaceAll(command, `\`, "/")))
	for _, x := range []string{".exe", ".cmd", ".bat", ".ps1"} {
		b = strings.TrimSuffix(b, x)
	}
	return b
}

// program finds the package or file that a command line is about.
func program(command string, args []string) (launcher, target string) {
	launcher = base(command)
	if launcher == "cmd" && len(args) > 1 && strings.EqualFold(args[0], "/c") {
		return program(args[1], args[2:])
	}
	if !slices.Contains(launchers, launcher) {
		return launcher, ""
	}
	like := map[string]string{"bunx": "npx", "pnpx": "npx", "podman": "docker"}[launcher]
	if like == "" {
		like = launcher
	}
	skip := takesValue[like]
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case slices.Contains(skip, a):
			i++
		case strings.HasPrefix(a, "-"):
		case i == 0 && slices.Contains([]string{"run", "tool", "dlx", "exec", "x"}, a):
		default:
			return launcher, a
		}
	}
	return launcher, ""
}

var generic = []string{"index", "server", "main", "app", "cli", "dist", "build", "src", "bin", "start", "run", "mcp", "__main__"}

func niceName(command string, args []string) string {
	l, t := program(command, args)
	if t == "" {
		t = l
	}
	parts := strings.FieldsFunc(t, func(r rune) bool { return r == '/' || r == '\\' })
	for i := len(parts) - 1; i >= 0; i-- {
		p := parts[i]
		if i > 0 || !strings.HasPrefix(p, "@") {
			p, _, _ = strings.Cut(p, "@")
		}
		p, _, _ = strings.Cut(p, "==")
		p, _, _ = strings.Cut(p, "[")
		p, _, _ = strings.Cut(p, ":")
		for _, x := range []string{".js", ".mjs", ".cjs", ".ts", ".py", ".exe", ".cmd", ".git"} {
			p = strings.TrimSuffix(p, x)
		}
		if !slices.Contains(generic, strings.ToLower(p)) && p != "" {
			return tidy(p)
		}
	}
	return tidy(l)
}

// tidy makes "mcp-server-fetch" into "Fetch".
func tidy(p string) string {
	words := strings.FieldsFunc(p, func(r rune) bool { return r == '-' || r == '_' || r == ' ' || r == '.' })
	keep := slices.DeleteFunc(slices.Clone(words), func(w string) bool {
		return slices.Contains([]string{"mcp", "server"}, strings.ToLower(w))
	})
	if len(keep) == 0 {
		keep = words
	}
	for i, w := range keep {
		keep[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(keep, " ")
}

// ID makes an id from a name, or "" when nothing in the name can be used.
func ID(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if s := b.String(); s != "" && s[len(s)-1] != '-' {
			b.WriteByte('-')
		}
	}
	s := b.String()
	return strings.Trim(s[:min(len(s), 36)], "-")
}

var installs = map[string]map[string]string{
	"uv":     {"windows": "winget install --id astral-sh.uv -e", "macos": "brew install uv", "linux": "curl -LsSf https://astral.sh/uv/install.sh | sh"},
	"node":   {"windows": "winget install --id OpenJS.NodeJS.LTS -e", "macos": "brew install node"},
	"docker": {"windows": "winget install --id Docker.DockerDesktop -e", "macos": "brew install --cask docker"},
	"python": {"windows": "winget install --id Python.Python.3.13 -e", "macos": "brew install python"},
	"bun":    {"windows": "winget install --id Oven-sh.Bun -e", "macos": "brew install oven-sh/bun/bun"},
	"deno":   {"windows": "winget install --id DenoLand.Deno -e", "macos": "brew install deno"},
	"git":    {"windows": "winget install --id Git.Git -e", "macos": "brew install git"},
}

// InstallHint is a command that installs a program on this system, if known.
func InstallHint(command string) map[string]string {
	c := base(command)
	switch c {
	case "uvx":
		c = "uv"
	case "npx", "npm", "pnpm", "pnpx":
		c = "node"
	case "python3", "py", "pip":
		c = "python"
	case "bunx":
		c = "bun"
	}
	return installs[c]
}

func (d *draft) finish() error {
	if d.Run != nil {
		if d.Name == "" {
			d.Name = niceName(d.Run.Command, d.Run.Args)
		}
		l, _ := program(d.Run.Command, d.Run.Args)
		if hint := InstallHint(l); hint != nil {
			d.Needs = []Need{{Command: l, Install: hint}}
		}
	} else if d.Name == "" {
		u, _ := url.Parse(d.HTTP.URL)
		if d.Name = "MCP"; u != nil {
			d.Name = u.Host
		}
	}
	if d.ID = ID(d.Name); d.ID == "" {
		if d.Run != nil {
			d.ID = ID(niceName(d.Run.Command, d.Run.Args))
		}
		if d.ID == "" {
			d.ID = "plugin"
		}
	}
	if err := d.Validate(); err != nil {
		return errors.Join(err)
	}
	return nil
}

// Loose says whether the command fetches whatever version is newest each time.
func (m *Manifest) Loose() bool {
	if m.Run == nil {
		return false
	}
	l, t := program(m.Run.Command, m.Run.Args)
	if !slices.Contains([]string{"uvx", "npx", "bunx", "pnpx"}, l) || t == "" {
		return false
	}
	for i, a := range m.Run.Args {
		if (a == "--from" || a == "-p" || a == "--package") && l != "" && i+1 < len(m.Run.Args) && versionRe.MatchString(m.Run.Args[i+1]) {
			return false
		}
	}
	return !versionRe.MatchString(strings.TrimPrefix(t, "@"))
}
