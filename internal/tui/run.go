package tui

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/term"
)

// Run opens the full-screen interface. Bubble Tea restores the terminal
// (alt screen, cursor, raw mode) on every exit path, including panics.
func Run() error {
	if !term.IsTerminal(int(os.Stdout.Fd())) || !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("the interface needs an interactive terminal; use the commands instead (mullsocks help)")
	}
	setIcon()
	p := tea.NewProgram(New(Real{}), tea.WithAltScreen(), tea.WithMouseCellMotion())
	go demo(p)
	_, err := p.Run()
	return err
}

// demo replays MULLSOCKS_DEMO_KEYS (comma separated: down, up, enter, esc,
// tab, or literal text) and quits after MULLSOCKS_DEMO_SECONDS. Used only to
// take screenshots without simulating keyboard input on the desktop.
func demo(p *tea.Program) {
	keys, secs := os.Getenv("MULLSOCKS_DEMO_KEYS"), os.Getenv("MULLSOCKS_DEMO_SECONDS")
	if keys == "" && secs == "" {
		return
	}
	time.Sleep(2 * time.Second) // first overview and server list
	named := map[string]tea.KeyType{"down": tea.KeyDown, "up": tea.KeyUp, "enter": tea.KeyEnter, "esc": tea.KeyEsc, "tab": tea.KeyTab}
	for _, k := range strings.Split(keys, ",") {
		if k == "" {
			continue
		}
		if t, ok := named[k]; ok {
			p.Send(tea.KeyMsg{Type: t})
		} else {
			p.Send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
		}
		time.Sleep(500 * time.Millisecond)
	}
	if n, err := strconv.Atoi(secs); err == nil {
		time.Sleep(time.Duration(n) * time.Second)
		p.Send(tea.Quit())
	}
}
