// Package detect finds programs installed on this PC (from Start menu and
// desktop shortcuts, plus well-known command-line tools) and opens the
// Windows file picker. It only reads; nothing is changed.
package detect

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/blockdev2/mullsocks/internal/winutil"
)

// Program is one detected executable.
type Program struct {
	Name string // shortcut name, e.g. "Brave"
	Path string // executable, may contain one * (e.g. Discord's app-* folder)
}

// Each shortcut prints "name<TAB>target<TAB>arguments".
// Store apps (Claude, WhatsApp…) have no .lnk; their manifest names the exe.
const listScript = `$ErrorActionPreference='SilentlyContinue'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
Get-AppxPackage | Where-Object { $_.SignatureKind -in 'Store','Developer' -and -not $_.IsFramework } | ForEach-Object {
  $loc = $_.InstallLocation
  $x = [xml](Get-Content "$loc\AppxManifest.xml")
  foreach ($a in $x.Package.Applications.Application) {
    if ($a.Executable -like '*.exe') {
      $n = $x.Package.Properties.DisplayName; if ($n -like 'ms-resource*') { $n = $_.Name }
      "$n` + "`t" + `$loc\$($a.Executable)` + "`t" + `"
      break # the first application is the app itself; the rest are helpers
    }
  }
}
$sh = New-Object -ComObject WScript.Shell
$dirs = @("$env:APPDATA\Microsoft\Windows\Start Menu\Programs", "$env:ProgramData\Microsoft\Windows\Start Menu\Programs",
  [Environment]::GetFolderPath('Desktop'), "$env:PUBLIC\Desktop")
Get-ChildItem $dirs -Recurse -Filter *.lnk | ForEach-Object {
  $l = $sh.CreateShortcut($_.FullName)
  if ($l.TargetPath -like '*.exe') { "$($_.BaseName)` + "`t" + `$($l.TargetPath)` + "`t" + `$($l.Arguments)" }
}`

// Not programs anyone routes through a proxy.
var skip = regexp.MustCompile(`(?i)uninstall|unins\d*\.exe|setup|installer|readme|help|documentation|release notes|\\windows\\(system32|syswow64)\\`)

// processStart is Squirrel's launcher (Discord, Slack, Teams classic):
// Update.exe --processStart Discord.exe runs app-<version>\Discord.exe.
var processStart = regexp.MustCompile(`--processStart\s+"?([^"\s]+\.exe)`)

// Programs lists detected programs, sorted by name, without duplicates.
func Programs() ([]Program, error) {
	out, err := winutil.Hidden(exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", listScript)).Output()
	if err != nil {
		return nil, err
	}
	ps := parse(string(out))
	home, _ := os.UserHomeDir()
	// command-line tools have no shortcut
	for _, c := range []Program{
		{"Claude Code", filepath.Join(home, ".local", "bin", "claude.exe")},
		{"Node.js", `C:\Program Files\nodejs\node.exe`},
		{"curl", `C:\Windows\System32\curl.exe`},
		{"Git", `C:\Program Files\Git\cmd\git.exe`},
	} {
		if _, err := os.Stat(c.Path); err == nil {
			ps = append(ps, c)
		}
	}
	return dedupe(ps), nil
}

func parse(out string) []Program {
	var ps []Program
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		f := strings.Split(l, "\t")
		if len(f) < 2 || skip.MatchString(f[0]) {
			continue
		}
		name, path := f[0], f[1]
		if len(f) > 2 && strings.EqualFold(filepath.Base(path), "Update.exe") {
			m := processStart.FindStringSubmatch(f[2])
			if m == nil {
				continue
			}
			path = filepath.Join(filepath.Dir(path), "app-*", m[1])
		}
		if skip.MatchString(path) {
			continue
		}
		ps = append(ps, Program{name, path})
	}
	return ps
}

func dedupe(ps []Program) []Program {
	seen := map[string]bool{}
	var out []Program
	for _, p := range ps {
		k := strings.ToLower(p.Path)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

const browseScript = `Add-Type -AssemblyName System.Windows.Forms
$owner = New-Object System.Windows.Forms.Form -Property @{TopMost = $true}
$d = New-Object System.Windows.Forms.OpenFileDialog -Property @{Filter = 'Programs (*.exe)|*.exe'; Title = 'Choose the program to route through Mullvad'}
if ($d.ShowDialog($owner) -eq 'OK') { $d.FileName }`

// Browse opens the Windows "Open" dialog for an .exe; "" when cancelled.
func Browse() (string, error) {
	out, err := winutil.Hidden(exec.Command("powershell", "-NoProfile", "-STA", "-NonInteractive", "-Command", browseScript)).Output()
	return strings.TrimSpace(string(out)), err
}
