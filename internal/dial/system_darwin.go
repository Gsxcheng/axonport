package dial

import (
	"os/exec"
	"sync"
	"time"
)

var seen struct {
	sync.Mutex
	at   time.Time
	list string
}

// system is the proxy in the settings of the Mac, which programs like Clash set.
func system(scheme string) string {
	seen.Lock()
	defer seen.Unlock()
	if time.Since(seen.at) > 5*time.Second {
		out, _ := exec.Command("/usr/sbin/scutil", "--proxy").Output()
		seen.at, seen.list = time.Now(), scutil(string(out))
	}
	return pick(seen.list, scheme)
}
