//go:build tryout

package update

import (
	"os"
	"slices"
	"time"
)

// Only for TestUpdate, which updates a real program from a server of its own.
// Nothing of this is in a released one: that takes updates from GitHub, with
// their proof, and nowhere else.

var (
	from   string // set by the linker
	breaks string // crash or hang: what this version does when it takes over
)

func init() {
	tryout = func(o *Options) {
		o.From, o.Prove = from, func([]byte, string, string) error { return nil }
	}
	first, readyFor = 3*time.Second, 20*time.Second
	if slices.Contains(os.Args, TakeOverFlag) {
		switch breaks {
		case "crash":
			panic("this version is broken")
		case "hang":
			time.Sleep(time.Hour)
		}
	}
}
