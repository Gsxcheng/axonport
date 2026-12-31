
param($do, $arg)
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
Add-Type @'
using System; using System.Text; using System.Runtime.InteropServices;
public class W {
 public delegate bool P(IntPtr h, IntPtr l);
 [DllImport("user32.dll")] public static extern bool EnumWindows(P p, IntPtr l);
 [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern int GetWindowText(IntPtr h, StringBuilder s, int n);
 [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
 [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
 [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int n);
 [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out R r);
 [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
 [DllImport("user32.dll")] public static extern bool MoveWindow(IntPtr h, int x, int y, int w, int q, bool p);
 public struct R { public int l, t, r, b; }
 public static string All() { var o = new StringBuilder(); EnumWindows((h, l) => { if (IsWindowVisible(h)) { var s = new StringBuilder(300); GetWindowText(h, s, 300); R r; GetWindowRect(h, out r); if (s.Length > 0) o.AppendLine(h + "|" + s + "|" + r.l + "," + r.t + "," + r.r + "," + r.b); } return true; }, IntPtr.Zero); return o.ToString(); }
}
'@
function Page { [W]::All() -split "\r?\n" | Where-Object { $_ -match 'Edge|Chrome' } | Select-Object -First 1 }
switch ($do) {
 'list' { [W]::All() }
 'front' {
  $b = [W]::All() -split "\r?\n" | Where-Object { $_ -match 'Blender 5' } | Select-Object -First 1
  if ($b) { [W]::ShowWindow([IntPtr][int64]($b -split '\|')[0], 6) }
  $h = [IntPtr][int64]((Page) -split '\|')[0]; [W]::ShowWindow($h, 1); [W]::MoveWindow($h, 200, 0, 1416, 1030, $true); [System.Windows.Forms.SendKeys]::SendWait('%'); [W]::SetForegroundWindow($h) }
 'blender' {
  $b = [W]::All() -split "\r?\n" | Where-Object { $_ -match 'Blender 5' } | Select-Object -First 1
  $h = [IntPtr][int64]($b -split '\|')[0]; [W]::ShowWindow($h, 1); [W]::MoveWindow($h, 720, 250, 1196, 780, $true); [System.Windows.Forms.SendKeys]::SendWait('%'); [W]::SetForegroundWindow($h) }
 'keys' { [System.Windows.Forms.SendKeys]::SendWait($arg) }
 'snap' {
  [W]::SetCursorPos(1, 400) | Out-Null; Start-Sleep -Milliseconds 700
  $b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
  $i = New-Object System.Drawing.Bitmap $b.Width, $b.Height
  [System.Drawing.Graphics]::FromImage($i).CopyFromScreen(0, 0, 0, 0, $b.Size)
  $i.Save($arg); "$b" }
}