package pipes

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == Flag {
		os.Exit(Helper(os.Args[2]))
	}
	os.Exit(m.Run())
}

// The same script passes with Node.js alone and with the helper.
func TestPipes(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no Node.js here")
	}
	me, _ := os.Executable()
	script, _ := filepath.Abs("pipes.js")
	for name, env := range map[string][]string{
		"alone":  nil,
		"helped": {"AXONPORT_PIPES=" + me, `NODE_OPTIONS=--require="` + filepath.ToSlash(script) + `"`},
	} {
		t.Run(name, func(t *testing.T) {
			tmp := t.TempDir()
			c := exec.Command(node, "try.js")
			c.Env = append(append(os.Environ(), "TMPDIR="+tmp, "TEMP="+tmp, "TMP="+tmp), env...)
			out, err := c.CombinedOutput()
			if err != nil || strings.Count(string(out), "ok ") != 10 {
				t.Errorf("%v\n%s", err, out)
			}
			if left, _ := os.ReadDir(tmp); len(left) != 0 {
				t.Error("left:", left)
			}
		})
	}
}
