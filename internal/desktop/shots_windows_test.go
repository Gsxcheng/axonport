package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// shoot takes a picture of the whole screen into SHOTS.
func shoot(t *testing.T, name string) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		return
	}
	to := filepath.Join(dir, name+".png")
	ps := `Add-Type -AssemblyName System.Windows.Forms,System.Drawing
$b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
$i = New-Object System.Drawing.Bitmap $b.Width, $b.Height
$g = [System.Drawing.Graphics]::FromImage($i)
$g.CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size)
$i.Save($env:SHOT, [System.Drawing.Imaging.ImageFormat]::Png)`
	c := exec.Command("powershell", "-NoProfile", "-Command", ps)
	c.Env = append(os.Environ(), "SHOT="+to)
	if out, err := c.CombinedOutput(); err != nil {
		t.Log("screenshot:", err, string(out))
	}
}
