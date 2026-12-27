// Package dial is how this program reaches the internet: through the proxy the
// user set, or the one the system uses, and with mirrors for what plugins load.
package dial

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"hub.local/internal/plugin"
)

// Settings is what the user chose. The zero value follows the system.
type Settings struct {
	Proxy string `json:"proxy,omitempty"` // empty: as the system does; "direct": none
	// Prefix goes before the address of a new version of this program on
	// GitHub, as in https://mirror.example/https://github.com/…. What comes
	// from there is checked all the same, and nothing else is loaded from it.
	Prefix string `json:"prefix,omitempty"`
	China  bool   `json:"china,omitempty"` // mirrors in China for npm and Python packages
}

var (
	mu  sync.Mutex
	now Settings
)

func Set(s Settings) { mu.Lock(); now = s; mu.Unlock() }
func Get() Settings  { mu.Lock(); defer mu.Unlock(); return now }

// Clean checks what the user typed and brings it into one form.
func Clean(s Settings) (Settings, error) {
	s.Proxy, s.Prefix = strings.TrimSpace(s.Proxy), strings.TrimSpace(s.Prefix)
	if strings.EqualFold(s.Proxy, "direct") {
		s.Proxy = "direct"
	} else if s.Proxy != "" {
		if !strings.Contains(s.Proxy, "://") {
			s.Proxy = "http://" + s.Proxy
		}
		u, err := url.Parse(s.Proxy)
		if err != nil || u.Port() == "" || u.Hostname() == "" || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" ||
			(u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5") {
			return s, plugin.NewProblem("代理要像 127.0.0.1:7890 或 socks5://127.0.0.1:1080 这样。", "The proxy must look like 127.0.0.1:7890 or socks5://127.0.0.1:1080.")
		}
		if u.User != nil {
			return s, plugin.NewProblem("代理里别带账号密码，这里不会加密保存。", "Leave the account out of the proxy: it would be stored as plain text.")
		}
		s.Proxy = u.Scheme + "://" + u.Host
	}
	if s.Prefix != "" {
		u, err := url.Parse(s.Prefix)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.RawQuery != "" || u.User != nil {
			return s, plugin.NewProblem("镜像地址要以 https:// 开头。", "The mirror must begin with https://.")
		}
		s.Prefix = strings.TrimRight(s.Prefix, "/") + "/"
	}
	return s, nil
}

func proxy(r *http.Request) (*url.URL, error) {
	host := r.URL.Hostname()
	if ip := net.ParseIP(host); host == "localhost" || (ip != nil && ip.IsLoopback()) {
		return nil, nil
	}
	switch p := Get().Proxy; p {
	case "direct":
		return nil, nil
	case "":
		if u, err := http.ProxyFromEnvironment(r); u != nil || err != nil {
			return u, err
		}
		if s := system(r.URL.Scheme); s != "" {
			return url.Parse(s)
		}
		return nil, nil
	default:
		return url.Parse(p)
	}
}

var transport = &http.Transport{
	Proxy:                 proxy,
	DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	TLSHandshakeTimeout:   15 * time.Second,
	ResponseHeaderTimeout: 60 * time.Second,
	IdleConnTimeout:       30 * time.Second,
	ForceAttemptHTTP2:     true,
}

// Client is for everything outside this computer.
func Client() *http.Client { return &http.Client{Transport: transport} }

// Env is what programs that this one starts need to go the same way. What the
// environment says already stays.
func Env() map[string]string {
	s, out := Get(), map[string]string{}
	add := func(k, v string) {
		if os.Getenv(k) == "" {
			out[k] = v
		}
	}
	if s.Proxy != "" && s.Proxy != "direct" {
		for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY"} {
			add(k, s.Proxy)
		}
		add("NO_PROXY", "localhost,127.0.0.1,::1")
	}
	if s.China {
		add("npm_config_registry", "https://registry.npmmirror.com")
		add("UV_DEFAULT_INDEX", "https://pypi.tuna.tsinghua.edu.cn/simple")
		add("PIP_INDEX_URL", "https://pypi.tuna.tsinghua.edu.cn/simple")
	}
	return out
}

// pick reads what Windows keeps: one address for everything, or a list like
// "http=a:1;https=b:2;socks=c:3".
func pick(server, scheme string) string {
	socks := ""
	for _, p := range strings.Split(server, ";") {
		kind, addr, listed := strings.Cut(strings.TrimSpace(p), "=")
		if !listed {
			addr, kind = kind, scheme
		}
		if addr == "" {
			continue
		}
		if kind == "socks" {
			socks = "socks5://" + addr
		} else if kind == scheme {
			if strings.Contains(addr, "://") {
				return addr
			}
			return "http://" + addr
		}
	}
	return socks
}

// scutil brings what a Mac says about its proxies into the form that pick reads.
func scutil(out string) string {
	v := map[string]string{}
	for l := range strings.Lines(out) {
		if k, x, ok := strings.Cut(l, " : "); ok {
			v[strings.TrimSpace(k)] = strings.TrimSpace(x)
		}
	}
	var list []string
	for _, k := range [][2]string{{"HTTP", "http"}, {"HTTPS", "https"}, {"SOCKS", "socks"}} {
		if v[k[0]+"Enable"] == "1" && v[k[0]+"Proxy"] != "" && v[k[0]+"Port"] != "" {
			list = append(list, k[1]+"="+net.JoinHostPort(v[k[0]+"Proxy"], v[k[0]+"Port"]))
		}
	}
	return strings.Join(list, ";")
}
