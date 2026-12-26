package dial

import (
	"net/http"
	"testing"
)

func TestClean(t *testing.T) {
	for in, want := range map[string]string{"": "", " 127.0.0.1:7890 ": "http://127.0.0.1:7890", "socks5://127.0.0.1:1080/": "socks5://127.0.0.1:1080", "Direct": "direct",
		"127.0.0.1": "!", "ftp://a:1": "!", "http://me:pw@a:1": "!", "http://a:1/x": "!", "nonsense": "!"} {
		s, err := Clean(Settings{Proxy: in})
		if err != nil {
			s.Proxy = "!"
		}
		if s.Proxy != want {
			t.Errorf("proxy %q: %q, want %q", in, s.Proxy, want)
		}
	}
	if s, err := Clean(Settings{Prefix: "https://mirror.example"}); err != nil || s.Prefix != "https://mirror.example/" {
		t.Error(s, err)
	}
	if _, err := Clean(Settings{Prefix: "http://mirror.example/"}); err == nil {
		t.Error("a mirror without https was taken")
	}
}

func TestPick(t *testing.T) {
	for in, want := range map[string]string{"127.0.0.1:7890": "http://127.0.0.1:7890", "http=a:1;https=b:2": "http://b:2", "socks=c:3": "socks5://c:3", "http=a:1": "", "": ""} {
		if got := pick(in, "https"); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestScutil(t *testing.T) {
	const out = "<dictionary> {\n  ExceptionsList : <array> {\n    0 : *.local\n  }\n  HTTPEnable : 0\n  HTTPPort : 1\n  HTTPProxy : a\n  HTTPSEnable : 1\n  HTTPSPort : 7890\n  HTTPSProxy : 127.0.0.1\n  SOCKSEnable : 1\n  SOCKSPort : 7891\n  SOCKSProxy : ::1\n}\n"
	if got := scutil(out); got != "https=127.0.0.1:7890;socks=[::1]:7891" {
		t.Error(got)
	}
	if got := scutil("<dictionary> {\n}\n"); got != "" {
		t.Error(got)
	}
}

func TestProxyLeavesThisComputerAlone(t *testing.T) {
	Set(Settings{Proxy: "http://proxy.example:1"})
	defer Set(Settings{})
	for addr, want := range map[string]bool{"http://127.0.0.1:9192/": false, "http://localhost/": false, "https://github.com/": true} {
		r, _ := http.NewRequest("GET", addr, nil)
		if u, err := proxy(r); err != nil || (u != nil) != want {
			t.Error(addr, u, err)
		}
	}
	if e := Env(); e["HTTPS_PROXY"] == "" && e["npm_config_registry"] != "" {
		t.Error(e)
	}
}
