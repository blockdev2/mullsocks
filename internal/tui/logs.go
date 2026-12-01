package tui

import (
	"strings"

	"github.com/blockdev2/mullsocks/internal/config"
)

// Each program has its own activity. The Windows row also shows general
// events (engine start/stop, configuration).

// routeOf finds the program an operation was about, from its name
// ("Open discord", "Close all brave", "Windows proxy exit").
func (m Model) routeOf(op string) string {
	if strings.Contains(op, "Windows") {
		return config.SystemName
	}
	best := ""
	for _, a := range m.ov.Apps {
		if (strings.HasSuffix(op, " "+a.Name) || strings.Contains(op, " "+a.Name+" ")) && len(a.Name) > len(best) {
			best = a.Name
		}
	}
	return best
}

// logView is the route whose activity is shown, and its title.
func (m Model) logView() (route, title string) {
	if a, ok := m.current(); ok && !m.onWindows() && !m.onAddRow() {
		return a.Name, a.Name
	}
	return config.SystemName, "Windows and engine"
}
