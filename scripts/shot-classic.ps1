param([string]$Name = "8-classic-console")
Add-Type -AssemblyName System.Drawing
Add-Type @"
using System; using System.Runtime.InteropServices;
public class Win {
  public delegate bool EnumProc(IntPtr h, IntPtr p);
  [DllImport("user32.dll")] public static extern bool EnumWindows(EnumProc f, IntPtr p);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern int GetWindowText(IntPtr h, System.Text.StringBuilder s, int n);
  public static IntPtr Find(string part) {
    IntPtr found = IntPtr.Zero;
    EnumWindows((h, p) => {
      if (!IsWindowVisible(h)) return true;
      var s = new System.Text.StringBuilder(256); GetWindowText(h, s, 256);
      if (s.ToString().Contains(part)) { found = h; return false; }
      return true;
    }, IntPtr.Zero);
    return found;
  }
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("dwmapi.dll")] public static extern int DwmGetWindowAttribute(IntPtr h, int a, out RECT r, int size);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr dc, uint flags);
  public struct RECT { public int L, T, R, B; }
}
"@

function Capture($title, $file) {
  $h = [IntPtr]::Zero
  for ($i = 0; $i -lt 40 -and $h -eq [IntPtr]::Zero; $i++) { Start-Sleep -Milliseconds 250; $h = [Win]::Find($title) }
  if ($h -eq [IntPtr]::Zero) { throw "window $title not found" }
  $outer = New-Object Win+RECT; [Win]::GetWindowRect($h, [ref]$outer) | Out-Null
  $inner = New-Object Win+RECT; [Win]::DwmGetWindowAttribute($h, 9, [ref]$inner, 16) | Out-Null
  $bmp = New-Object Drawing.Bitmap ($outer.R - $outer.L), ($outer.B - $outer.T)
  $g = [Drawing.Graphics]::FromImage($bmp); $dc = $g.GetHdc()
  [Win]::PrintWindow($h, $dc, 2) | Out-Null   # PW_RENDERFULLCONTENT
  $g.ReleaseHdc($dc); $g.Dispose()
  # crop the invisible resize border so only the visible window remains
  $crop = New-Object Drawing.Rectangle ($inner.L - $outer.L), ($inner.T - $outer.T), ($inner.R - $inner.L), ($inner.B - $inner.T)
  $bmp.Clone($crop, $bmp.PixelFormat).Save("$Out\$file.png"); Write-Host "saved $file.png"
}
$Out = "$PSScriptRoot\..\screenshots"
$env:MULLSOCKS_DEMO_KEYS = "down,down,down,down"
$env:MULLSOCKS_DEMO_SECONDS = "12"
Start-Process "$env:SystemRoot\System32\conhost.exe" -ArgumentList "`"$((Resolve-Path "$PSScriptRoot\..\mullsocks.exe").Path)`""
Start-Sleep 7
Capture "System32\conhost.exe" $Name
Start-Sleep 6
Remove-Item Env:MULLSOCKS_DEMO_KEYS, Env:MULLSOCKS_DEMO_SECONDS
