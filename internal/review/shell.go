package review

import (
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Shell reads a command for cmd, PowerShell or sh. Like the rules for Python
// it only looks at the text, and a command can be written to get round them.
// What they are for is the plain case: a command that downloads, installs or
// changes the system is shown to the user first, while the rest runs, held in
// its folder by the system.
func Shell(cmd string) Result {
	var r Result
	seen := map[string]bool{}
	add := func(f Finding) {
		k := f.Kind + "\x00" + f.Zh + "\x00" + f.What
		if !seen[k] {
			seen[k] = true
			r.Findings = append(r.Findings, f)
		}
	}
	lower := strings.ToLower(cmd)
	hosts := sites(cmd)
	for _, h := range hosts {
		add(Finding{Kind: "net:" + h, Zh: "访问网站 " + h, En: "go to " + h, Act: Visits, What: h})
	}
	if strings.Contains(cmd, `\\`) && regexp.MustCompile(`\\\\[A-Za-z0-9._-]+\\`).MatchString(cmd) || strings.Contains(lower, "net use") {
		add(Finding{Zh: "用到别的电脑上共享的文件", En: "use files shared by another computer", Act: Share})
	}
	words := split(lower)
	for i, w := range words {
		if !(i == 0 || slices.Contains(leads, words[i-1])) {
			continue // an argument, not a command
		}
		name := program(w)
		rest := words[i+1:]
		has := func(l ...string) bool {
			return slices.ContainsFunc(rest[:min(len(rest), 4)], func(s string) bool { return slices.Contains(l, s) })
		}
		switch {
		case slices.Contains(installers, name),
			slices.Contains(addsWith, name) && has("i", "install", "ci", "add", "exec", "dlx", "x", "create", "update", "upgrade"),
			slices.Contains([]string{"cargo", "go", "dotnet", "gem", "composer", "rustup"}, name) && has("install", "get", "add", "update", "require", "tool"),
			name == "uv" && has("add", "pip", "tool", "sync", "run", "python", "init", "lock"),
			slices.Contains(psInstall, name):
			who := name
			add(Finding{Kind: "install:" + who, Zh: "用 " + who + " 下载、安装东西", En: "download and install things with " + who, Act: Installs, What: who})
		case slices.Contains(netTools, name), name == "git" && has("clone", "pull", "fetch", "push", "submodule", "ls-remote", "remote"),
			name == "certutil" && has("-urlcache", "-verifyctl"):
			if len(hosts) == 0 {
				add(Finding{Zh: "联网（用 " + name + "）", En: "go online (with " + name + ")", Act: Online, What: name})
			}
		case slices.Contains(system, name), name == "sc" && has("create", "config", "delete", "start", "stop"),
			name == "reg" && has("add", "delete", "import", "copy", "restore", "load"),
			name == "defaults" && has("write", "delete"), name == "start-process" && has("-verb"):
			add(Finding{Zh: "改系统设置或以管理员身份运行（用 " + name + "）", En: "change the system or run as an administrator (with " + name + ")", Act: System, What: name})
		case slices.Contains(shSecrets, name), name == "security" && has("find-generic-password", "find-internet-password", "dump-keychain"):
			add(Finding{Zh: "读取密码、密钥一类的东西（用 " + name + "）", En: "read passwords, keys or the like (with " + name + ")", Act: Secrets, What: name})
		case slices.Contains(shHiding, name), (name == "base64" && has("-d", "--decode", "-D")),
			slices.Contains([]string{"sh", "bash", "zsh", "dash"}, name) && i > 0 && words[i-1] == "|":
			add(Finding{Zh: "运行它自己拼出来或藏起来的命令", En: "run a command that it puts together or hides", Act: Builds, What: name})
		}
	}
	for _, s := range secretPlaces {
		if strings.Contains(lower, s) {
			add(Finding{Zh: "用到放密码、密钥的位置 " + s, En: "use " + s + ", where passwords or keys are kept", Act: Secrets, What: s})
		}
	}
	for _, s := range []string{"-encodedcommand", " -enc ", " -ec ", "frombase64string", "[convert]::", "$(curl", "$(wget", "`curl", "`wget"} {
		if strings.Contains(lower+" ", s) {
			add(Finding{Zh: "运行它自己拼出来或藏起来的命令", En: "run a command that it puts together or hides", Act: Builds, What: strings.TrimSpace(s)})
		}
	}
	for _, s := range []string{"hklm:", "hkcu:", "hkey_", `\currentversion\run`, "/etc/", "/library/launch", "~/library/launchagents", "\\startup\\", "shell:startup", "/usr/local/", "c:\\windows", "%windir%", "$env:windir", "system32"} {
		if strings.Contains(lower, s) {
			add(Finding{Zh: "用到系统的设置或文件夹 " + s, En: "use the system's settings or folders: " + s, Act: System, What: s})
		}
	}
	return r
}

var (
	installers = []string{"pip", "pip3", "pipx", "conda", "mamba", "micromamba", "winget", "choco", "scoop", "apt", "apt-get", "aptitude", "dnf", "yum", "zypper", "pacman", "apk",
		"brew", "port", "snap", "flatpak", "msiexec", "uvx", "npx", "pnpx", "bunx", "easy_install", "nix-env", "installer", "softwareupdate", "mas", "ensurepip", "get-pip.py"}
	addsWith  = []string{"npm", "pnpm", "yarn", "bun", "deno"}
	psInstall = []string{"install-module", "install-package", "install-script", "add-appxpackage", "install-psresource", "save-module", "update-module"}
	netTools  = []string{"curl", "wget", "invoke-webrequest", "iwr", "invoke-restmethod", "irm", "start-bitstransfer", "bitsadmin", "ssh", "scp", "sftp", "ftp", "tftp", "rsync",
		"nc", "ncat", "netcat", "telnet", "aria2c", "yt-dlp", "youtube-dl", "ping", "nslookup", "dig", "test-netconnection", "tnc", "socat", "net.webclient", "system.net.webclient", "httpie", "http", "gh"}
	system = []string{"sudo", "su", "doas", "runas", "pkexec", "schtasks", "at", "crontab", "launchctl", "systemctl", "service", "regedit", "bcdedit", "diskpart", "format", "mount", "umount",
		"setx", "netsh", "new-service", "set-service", "set-itemproperty", "new-itemproperty", "remove-itemproperty", "register-scheduledtask", "shutdown", "reboot", "restart-computer",
		"stop-computer", "osascript", "chsh", "visudo", "useradd", "usermod", "net", "icacls", "takeown", "set-executionpolicy", "set-mppreference", "add-mppreference", "csrutil", "spctl", "tccutil"}
	// Only programs that a system comes with, or its packages. Names of attack
	// tools stay out, see TestNoNamesOfTools: virus scanners look for them in
	// programs, and one deleted 0.10.0, most likely for such a name in this list.
	// The rule loses little by it: a tool like that has to be downloaded first,
	// which is asked about, and what runs is held in its folder without the
	// rights of an administrator.
	shSecrets    = []string{"cmdkey", "vaultcmd", "get-credential", "get-storedcredential", "secret-tool", "keyctl"}
	secretPlaces = []string{".ssh", "id_rsa", "id_ed25519", ".aws", ".gnupg", ".netrc", "keychain", "credentials", ".git-credentials", ".docker/config.json", "login data", "cookies.sqlite"}
	shHiding     = []string{"invoke-expression", "iex", "eval", "exec", "invoke-command", "icm", "source", "."}
)

// leads are the words after which a command comes.
var leads = []string{";", "&", "|", "-c", "/c", "/k", "-command", "-commandwithargs", "-file", "sudo", "doas", "xargs", "call", "start", "exec", "env", "nohup", "time",
	"then", "do", "else", "-m", "%", "foreach-object", "invoke", "&&", "nice", "timeout", "watch", "run", "cmd", "powershell", "pwsh", "bash", "sh", "zsh"}

var siteRE = regexp.MustCompile(`(?i)\b(?:https?|ftp|ssh|git|wss?)://[^\s'"<>|)]+|\b(?:git@)[a-z0-9.-]+:`)

// sites names the hosts in addresses that the command holds.
func sites(cmd string) (out []string) {
	for _, m := range siteRE.FindAllString(cmd, 20) {
		host := ""
		if strings.HasPrefix(strings.ToLower(m), "git@") {
			host = strings.TrimSuffix(m[4:], ":")
		} else if u, err := url.Parse(m); err == nil {
			host = strings.ToLower(u.Hostname())
		}
		if host != "" && !slices.Contains(out, host) {
			out = append(out, host)
		}
	}
	return out
}

// split cuts a command into words, without quotes, and keeps the signs that
// join commands as words of their own.
func split(s string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	for _, r := range s {
		switch r {
		case ' ', '\t', '"', '\'', '`', '(', ')', '{', '}', ',':
			flush()
		case '\n', '\r':
			flush()
			out = append(out, ";")
		case ';', '&', '|', '<', '>':
			flush()
			out = append(out, string(r))
		default:
			b.WriteRune(r)
		}
	}
	flush()
	return out
}

// program is the name of a command without its folder and ending.
func program(w string) string {
	w = strings.ReplaceAll(w, "\\", "/")
	w = path.Base(w)
	for _, e := range []string{".exe", ".cmd", ".bat", ".com", ".ps1"} {
		w = strings.TrimSuffix(w, e)
	}
	return w
}
