package hub

import (
	"regexp"
	"strings"

	"hub.local/internal/plugin"
)

// causes maps what programs print to what it means for the person at the
// computer. The first that fits is taken.
var causes = []struct {
	re     *regexp.Regexp
	zh, en string
}{
	{regexp.MustCompile(`(?i)EADDRINUSE|address already in use|\b10048\b|only one usage of each socket`),
		"它要用的端口被别的程序占着。关掉那个程序再点「重启」。", "Another program holds the port it needs. Close that one and restart."},
	{regexp.MustCompile(`(?i)\bE404\b|not found in the package registry|No solution found|No matching distribution|\bETARGET\b|No matching version|executable .* is not provided`),
		"找不到这个包，或者没有这个版本。看看命令里的名字和版本号。", "There is no such package or version. Check the name and version in the command."},
	{regexp.MustCompile(`(?i)ENOTFOUND|ETIMEDOUT|ECONNRESET|EAI_AGAIN|getaddrinfo|dns error|error sending request|failed to fetch|network is unreachable|connection timed out|certificate|proxyconnect`),
		"连不上网，要用的东西下载不下来。检查网络或代理，再点「重启」。", "It could not reach the network. Check the connection or proxy and restart."},
	{regexp.MustCompile(`(?i)ModuleNotFoundError|No module named|Cannot find module|ERR_MODULE_NOT_FOUND`),
		"找不到要运行的文件，或者程序没装全。看看命令里的路径，再照它的说明装一遍。", "A file it needs is not there. Check the path in the command, or install the program again."},
	{regexp.MustCompile(`(?i)(missing|required|invalid|incorrect|no|set|provide).{0,40}(api[ _-]?key|token|credential)|(api[ _-]?key|token|credential).{0,40}(missing|required|invalid|incorrect|not set|not found)|\bunauthorized\b|HTTP 40[13]`),
		"密钥或 token 没填，或者不对。点「更多」，在设置里改。", "A key or token is missing or wrong. Change it under More, in the settings."},
	{regexp.MustCompile(`(?i)unrecognized arguments|unknown option|the following arguments are required|missing required argument|^usage:|too few arguments`),
		"命令的参数不对，或者没写全。", "The arguments of the command are wrong or incomplete."},
	{regexp.MustCompile(`(?i)EACCES|EPERM|PermissionError|access is denied|permission denied|拒绝访问`),
		"没有权限读写它要用的文件。", "It may not read or write a file that it needs."},
	{regexp.MustCompile(`HTTP 404`),
		"地址不对，那里没有 MCP。", "The address is wrong: there is no MCP server at it."},
	{regexp.MustCompile(`HTTP 5\d\d`),
		"对面的程序自己出错了，重启它试试。", "The program at the other end has an error of its own. Try restarting it."},
	{regexp.MustCompile(`speaks protocol`),
		"这个 MCP 的版本太旧或太新，本软件不支持。", "This MCP server speaks a version that is not supported."},
	{regexp.MustCompile(`deadline exceeded`),
		"等了很久它都没有回应。", "It did not answer for a long time."},
	{regexp.MustCompile(`nothing listens on`),
		"程序开了，但没有打开它该用的端口。", "The program runs but did not open its port."},
	{regexp.MustCompile(`the program ended|the MCP server has stopped|exit status`),
		"程序自己退出了。原因通常在日志的最后几行。", "The program ended by itself. The reason is usually in the last lines of the log."},
}

// explain says in plain words why a plugin does not run, from the error and
// from what the program printed since it was started. It is a guess where it
// comes from the log, so the page shows the original line as well.
func explain(problem string, log []string) plugin.Text {
	for i := len(log) - 1; i >= 0; i-- {
		if strings.Contains(log[i], "── start") {
			log = log[i+1:]
			break
		}
	}
	if len(log) > 30 {
		log = log[len(log)-30:]
	}
	all := problem + "\n" + strings.Join(log, "\n")
	for _, c := range causes {
		if c.re.MatchString(all) {
			return plugin.Text{"zh": c.zh, "en": c.en}
		}
	}
	return nil
}

// Health is the state of everything at a glance, for the tray icon.
type Health struct {
	Running int
	Waiting int
	Bad     []string // names of plugins that should run and do not
	Pulled  []string // names of plugins that were stopped because the market took them out
	PortBad bool     // nothing can connect
}

func (h *Hub) Health() (out Health) {
	h.mu.Lock()
	out.PortBad = h.mcpErr != ""
	var rs []*runner
	for _, r := range h.runners {
		rs = append(rs, r)
	}
	h.mu.Unlock()
	for _, r := range rs {
		if id := r.id(); h.pulled(id) {
			out.Pulled = append(out.Pulled, r.name())
			continue
		}
		r.mu.Lock()
		switch r.state {
		case Running:
			out.Running++
		case Waiting:
			out.Waiting++
		case Failed, Retrying:
			out.Bad = append(out.Bad, r.plug.Name)
		}
		r.mu.Unlock()
	}
	return out
}
