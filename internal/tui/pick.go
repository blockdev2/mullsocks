package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/blockdev2/mullsocks/internal/detect"
)

// ---- add program, step 1: choose the program ----
//
// A searchable list: "Browse…" (Windows file picker), "Type a path", then
// every program detected on this PC. Choosing one opens the form prefilled.

const (
	pickBrowse = iota
	pickManual
	pickFirst // first detected program
)

type pick struct {
	q        string // search text
	i        int    // selected item
	loading  bool
	browsing bool
	err      string
}

type detectMsg struct {
	list []detect.Program
	err  error
}
type browseMsg struct {
	path string
	err  error
}

func pickZone(i int) string { return fmt.Sprintf("pick:%d", i) }

func (m *Model) openAdd() tea.Cmd {
	m.pick = pick{}
	m.mode = modePick
	if m.progs != nil {
		return nil
	}
	m.pick.loading = true
	be := m.be
	return func() tea.Msg { l, err := be.Detect(); return detectMsg{l, err} }
}

// found is the detected programs matching the search.
func (m Model) found() []detect.Program {
	q := strings.ToLower(strings.TrimSpace(m.pick.q))
	var out []detect.Program
	for _, p := range m.progs {
		if q == "" || strings.Contains(strings.ToLower(p.Name), q) || strings.Contains(strings.ToLower(p.Path), q) {
			out = append(out, p)
		}
	}
	return out
}

func (m Model) pickCount() int { return pickFirst + len(m.found()) }

func (m Model) updatePick(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := &m.pick
	switch k.Type {
	case tea.KeyEsc:
		m.mode = modeMain
	case tea.KeyUp, tea.KeyShiftTab:
		p.i = (p.i - 1 + m.pickCount()) % m.pickCount()
	case tea.KeyDown, tea.KeyTab:
		p.i = (p.i + 1) % m.pickCount()
	case tea.KeyPgDown:
		p.i = min(p.i+10, m.pickCount()-1)
	case tea.KeyPgUp:
		p.i = max(p.i-10, 0)
	case tea.KeyEnter:
		return m.choosePick(p.i)
	case tea.KeyBackspace:
		if p.q != "" {
			p.q = string([]rune(p.q)[:len([]rune(p.q))-1])
			p.i = min(p.i, m.pickCount()-1)
		}
	case tea.KeyRunes, tea.KeySpace:
		p.q += string(k.Runes)
		if k.Type == tea.KeySpace {
			p.q += " "
		}
		if len(m.found()) > 0 {
			p.i = pickFirst // typing jumps to the first match
		} else {
			p.i = min(p.i, m.pickCount()-1)
		}
	}
	return m, nil
}

func (m Model) choosePick(i int) (tea.Model, tea.Cmd) {
	switch i {
	case pickBrowse:
		if m.pick.browsing {
			return m, nil
		}
		m.pick.browsing, m.pick.err = true, ""
		be := m.be
		return m, func() tea.Msg { p, err := be.Browse(); return browseMsg{p, err} }
	case pickManual:
		return m, m.openForm("")
	}
	if f := m.found(); i-pickFirst < len(f) {
		return m, m.openForm(f[i-pickFirst].Path)
	}
	return m, nil
}

// openForm shows the details form; with a path, it starts on the exit.
func (m *Model) openForm(path string) tea.Cmd {
	m.form = newForm()
	m.mode = modeAdd
	if path != "" {
		m.form.inputs[fPath].SetValue(path)
		m.form.field = fExit
	}
	return m.form.focusCmd()
}

// added reports whether a path is already one of the programs.
func (m Model) added(path string) bool {
	for _, a := range m.ov.Apps {
		if strings.EqualFold(a.Path, path) {
			return true
		}
	}
	return false
}

// tailTrunc keeps the end of a path, which is the informative part.
func tailTrunc(s string, w int) string {
	r := []rune(s)
	if w <= 1 || len(r) <= w {
		return s
	}
	return "…" + string(r[len(r)-w+1:])
}

func (m Model) viewPick() string {
	w := min(96, m.w-4)
	inner := w - 4
	p := m.pick
	nameW := 26
	line := func(i int, left, right string, rightStyle lipgloss.Style) string {
		mark := "  "
		if i == p.i {
			mark = "› "
		}
		left = ansi.Truncate(left, nameW, "…")
		right = tailTrunc(right, inner-nameW-4)
		pad := strings.Repeat(" ", max(1, nameW-lipgloss.Width(left)+1))
		if i == p.i {
			txt := mark + left + pad + right
			return m.zones.Mark(pickZone(i), sel.Render(txt+strings.Repeat(" ", max(0, inner-lipgloss.Width(txt)))))
		}
		return m.zones.Mark(pickZone(i), bold.Render(mark)+base.Render(left+pad)+rightStyle.Render(right))
	}

	search := dim.Render("type to search")
	if p.q != "" {
		search = base.Render(p.q) + sel.Render(" ")
	}
	browse := "opens the Windows file picker"
	if p.browsing {
		browse = "waiting for the file picker…"
	}
	rows := []string{
		bold.Render("Add program"),
		dim.Render("Pick what to route through Mullvad. Its exit country comes next."),
		"",
		dim.Render("Search  ") + search,
		"",
		line(pickBrowse, "Browse for an .exe…", browse, dim),
		line(pickManual, "Type the path by hand", "for portable apps and command-line tools", dim),
		"",
	}
	found := m.found()
	switch {
	case p.loading:
		rows = append(rows, dim.Render("  Looking for installed programs…"))
	case p.err != "":
		rows = append(rows, base.Render("  ✗ "+p.err))
	case len(m.progs) == 0:
		rows = append(rows, dim.Render("  No installed programs found. Browse or type the path instead."))
	case len(found) == 0:
		rows = append(rows, dim.Render(fmt.Sprintf("  Nothing matches %q.", p.q)))
	default:
		rows = append(rows, dim.Render(fmt.Sprintf("  Found on this PC (%d)", len(found))))
		// scroll window keeping the selection visible
		room := max(3, m.h-6-lipgloss.Height(strings.Join(rows, "\n"))-4)
		start := 0
		if sel := p.i - pickFirst; sel >= room {
			start = sel - room + 1
		}
		end := min(len(found), start+room)
		for j := start; j < end; j++ {
			st := dim
			path := found[j].Path
			if m.added(path) {
				path = "added · " + path
				st = base
			}
			rows = append(rows, line(pickFirst+j, found[j].Name, path, st))
		}
		if end < len(found) {
			rows = append(rows, dim.Render(fmt.Sprintf("  … %d more, ↓ or search", len(found)-end)))
		}
	}
	rows = append(rows, "", dim.Render("↑↓ choose   enter select   esc cancel"))
	return m.modal(w, strings.Join(rows, "\n"))
}
