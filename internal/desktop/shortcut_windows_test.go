package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestShortcut(t *testing.T) {
	to := filepath.Join(t.TempDir(), "Blender 项目文件夹.lnk")
	for range 2 { // the second one takes its place
		if err := saveShortcut(to, `C:\Windows\System32\cmd.exe`, "--open-project=blender", `C:\Windows\explorer.exe`); err != nil {
			t.Fatal(err)
		}
	}
	// WScript.Shell only reads names that are in the code page of the machine.
	raw, err := os.ReadFile(to)
	if err != nil {
		t.Fatal(err)
	}
	to = filepath.Join(t.TempDir(), "copy.lnk")
	os.WriteFile(to, raw, 0o644)
	out, err := exec.Command("powershell", "-NoProfile", "-Command", "$s=(New-Object -ComObject WScript.Shell).CreateShortcut('"+to+"'); $s.TargetPath+'|'+$s.Arguments+'|'+$s.IconLocation").CombinedOutput()
	if got := strings.TrimSpace(string(out)); err != nil || !strings.EqualFold(got, `C:\Windows\System32\cmd.exe|--open-project=blender|C:\Windows\explorer.exe,0`) {
		t.Error(got, err)
	}
}
