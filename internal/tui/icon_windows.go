//go:build windows

package tui

import (
	"os"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/blockdev2/mullsocks/internal/winutil"
)

// setIcon prepares the console window. The classic console (conhost) does
// 24-bit colour on Windows 10+, but sets no variable saying so, so the colour
// detection falls back to 16 colours: force true colour there, and pick a
// font whose borders draw solid there.
func setIcon() {
	winutil.SetConsoleIcon()
	if winutil.ClassicConsole() && os.Getenv("NO_COLOR") == "" {
		winutil.UseConsoleFont()
		winutil.NoQuickEdit()
		lipgloss.SetColorProfile(termenv.TrueColor)
	}
}
