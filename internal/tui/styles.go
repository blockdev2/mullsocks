package tui

import (
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// Palette: black background, white foreground, one grey for secondary text.
// Every style sets the background so nothing falls back to the terminal's.
var (
	black = lipgloss.Color("#000000")
	white = lipgloss.Color("#FFFFFF")
	grey  = lipgloss.Color("#8A8A8A")

	base     = lipgloss.NewStyle().Foreground(white).Background(black)
	dim      = base.Foreground(grey)
	bold     = base.Bold(true)
	title    = bold.Padding(0, 1)
	sel      = lipgloss.NewStyle().Foreground(black).Background(white).Bold(true) // selected row
	btnStyle = base.Border(lipgloss.NormalBorder()).
			BorderForeground(white).BorderBackground(black).Padding(0, 1)
	btnFocus = btnStyle.Foreground(black).Background(white).Bold(true)
	btnOff   = btnStyle.Foreground(grey).BorderForeground(grey)
	panel    = base.Border(lipgloss.NormalBorder()).
			BorderForeground(grey).BorderBackground(black).Padding(0, 1)
	rule = dim
)

// bgSeq re-applies the black background after every reset so gaps between
// styled segments are black too. Empty when colours are off (NO_COLOR, pipes).
func bgSeq() string {
	switch lipgloss.ColorProfile() {
	case termenv.TrueColor:
		return "\x1b[48;2;0;0;0m"
	case termenv.ANSI256, termenv.ANSI:
		return "\x1b[40m"
	}
	return ""
}

// paintBackground makes the whole frame black, padding each line to width.
func paintBackground(frame string, width int) string {
	bg := bgSeq()
	if bg == "" || os.Getenv("NO_COLOR") != "" {
		return frame
	}
	lines := strings.Split(frame, "\n")
	for i, l := range lines {
		pad := width - lipgloss.Width(l)
		if pad < 0 {
			pad = 0
		}
		l = strings.ReplaceAll(l, "\x1b[0m", "\x1b[0m"+bg)
		lines[i] = bg + l + strings.Repeat(" ", pad) + "\x1b[0m"
	}
	return strings.Join(lines, "\n")
}
