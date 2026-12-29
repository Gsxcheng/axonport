package hub

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"hub.local/internal/proc"
)

const onWindows = runtime.GOOS == "windows"

type execCmd = exec.Cmd

var gpus = sync.OnceValue(func() []string {
	ask := func(name string, args ...string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		c := exec.CommandContext(ctx, name, args...)
		proc.Hide(c)
		b, _ := c.Output()
		return string(b)
	}
	var out []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && !strings.Contains(strings.Join(out, "\n"), s) {
			out = append(out, s)
		}
	}
	if p, err := exec.LookPath("nvidia-smi"); err == nil {
		for _, l := range strings.Split(ask(p, "--query-gpu=name,memory.total", "--format=csv,noheader"), "\n") {
			add(l)
		}
	}
	switch runtime.GOOS {
	case "windows":
		for _, l := range strings.Split(ask("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "(Get-CimInstance Win32_VideoController).Name"), "\n") {
			if len(out) == 0 || !strings.Contains(strings.ToLower(l), "nvidia") {
				add(l)
			}
		}
	case "darwin":
		for _, m := range regexp.MustCompile(`Chipset Model: (.+)`).FindAllStringSubmatch(ask("system_profiler", "SPDisplaysDataType"), -1) {
			add(m[1])
		}
	default:
		if len(out) == 0 {
			for _, l := range strings.Split(ask("lspci"), "\n") {
				if i := strings.Index(l, "VGA compatible controller: "); i >= 0 {
					add(l[i+27:])
				} else if i := strings.Index(l, "3D controller: "); i >= 0 {
					add(l[i+15:])
				}
			}
		}
	}
	return out
})

func graphics() []string { return gpus() }

func memoryGB() float64 {
	switch runtime.GOOS {
	case "linux":
		b, _ := os.ReadFile("/proc/meminfo")
		if m := regexp.MustCompile(`MemTotal:\s+(\d+) kB`).FindSubmatch(b); m != nil {
			n, _ := strconv.ParseFloat(string(m[1]), 64)
			return float64(int(n/1024/1024*10)) / 10
		}
	case "darwin":
		b, _ := exec.Command("sysctl", "-n", "hw.memsize").Output()
		n, _ := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
		return float64(int(n/(1<<30)*10)) / 10
	}
	return memoryOther()
}
