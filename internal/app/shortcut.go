package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/blockdev2/mullsocks/internal/ui"
	"github.com/blockdev2/mullsocks/internal/winutil"
)

// Shortcut creates "mullsocks" shortcuts on the desktop and in the Start
// menu. They open the interface in the classic console (conhost), the only
// one that shows the program's own icon on the taskbar; Windows Terminal
// always shows its own.
func Shortcut() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	conhost := filepath.Join(os.Getenv("SystemRoot"), "System32", "conhost.exe")
	desk, _ := os.UserHomeDir()
	targets := []string{
		filepath.Join(desk, "Desktop", "mullsocks.lnk"),
		filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`, "mullsocks.lnk"),
	}
	if !ui.Confirm(fmt.Sprintf("Create shortcuts on the desktop and in the Start menu that open %s?", exe)) {
		return fmt.Errorf("cancelled")
	}
	for _, lnk := range targets {
		// values go through environment variables, never into the script text
		cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
			`$s=(New-Object -ComObject WScript.Shell).CreateShortcut($env:MS_LNK); $s.TargetPath=$env:MS_HOST; `+
				`$s.Arguments='"'+$env:MS_EXE+'"'; $s.WorkingDirectory=(Split-Path $env:MS_EXE); `+
				`$s.IconLocation=$env:MS_EXE+',0'; $s.Description='Per-program Mullvad SOCKS5 proxies'; $s.Save()`)
		cmd.Env = append(os.Environ(), "MS_LNK="+lnk, "MS_HOST="+conhost, "MS_EXE="+exe)
		if out, err := winutil.Hidden(cmd).CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %v %s", lnk, err, out)
		}
		ui.OK("created %s", lnk)
	}
	ui.Info("%s", ui.Dim("Open mullsocks from these shortcuts to see the cat on the taskbar; pin it from there."))
	return nil
}
