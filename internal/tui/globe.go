package tui

import (
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/blockdev2/mullsocks/internal/config"
	"github.com/blockdev2/mullsocks/internal/globe"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Beacon palette: from a white-hot core to the dark green of the beam's tail.
var beam = []lipgloss.Color{"#F2FFF6", "#9BFFC4", "#4DF08C", "#22C55E", "#15803D", "#0B4F27"}

var marker = base.Foreground(lipgloss.Color("#4DF08C")).Bold(true)

const frameEvery = 70 * time.Millisecond

func anim() tea.Cmd { return tea.Tick(frameEvery, func(time.Time) tea.Msg { return animMsg{} }) }

// camera is where the globe faces; it glides towards the selected server.
type camera struct {
	lat, lon float64
	ready    bool // first position set (no spin on start-up)
	frame    int
}

// animate advances one frame: ease the camera towards the target, taking
// the short way round, with a speed cap so long trips visibly spin.
func (m *Model) animate() {
	m.cam.frame++
	loc, ok := m.locate()
	if !ok {
		return
	}
	if !m.cam.ready {
		m.cam = camera{lat: loc.lat, lon: loc.lon, ready: true, frame: m.cam.frame}
		return
	}
	dlon := math.Mod(loc.lon-m.cam.lon+540, 360) - 180
	m.cam.lon = math.Mod(m.cam.lon+ease(dlon)+540, 360) - 180
	m.cam.lat += ease(loc.lat - m.cam.lat)
}

func ease(d float64) float64 {
	if math.Abs(d) < 0.2 {
		return d
	}
	step := d * 0.16
	if math.Abs(step) > 8 {
		step = math.Copysign(8, d)
	}
	if math.Abs(step) < 0.2 {
		step = math.Copysign(0.2, d)
	}
	return step
}

// globeSize is the globe column for a body of bodyH rows: a compact globe
// (cells are ~1:2, so twice as wide as tall), none when space is short.
func (m Model) globeSize(bodyH int) (w, h int) {
	h = min(bodyH-4, 17)
	w = min(2*h, m.w-listW-gap-2-52) // keep the inspector readable
	if w < 20 {
		return 0, 0
	}
	return w + 3, w / 2
}

// located is the server the selected row really exits from, if known.
type located struct {
	server, place string
	lat, lon      float64
	exact         bool // the actual server, not just one in the country/city
}

func (m Model) locate() (located, bool) {
	var route, exit string
	switch {
	case m.onAddRow():
		return located{}, false
	case m.onWindows():
		route, exit = config.SystemName, m.ov.System.Exit
	default:
		a, _ := m.current()
		route, exit = a.Name, a.Exit
	}
	server, exact := hostOnly(m.ov.Chosen[route]), true
	switch {
	case server != "":
	case exit == "" || exit == config.DefaultServer:
		server = strings.Replace(m.ov.Relay, "-wg-", "-wg-socks5-", 1) // the connected relay
	case config.ExitKind(exit) == config.ExitServer:
		server = hostOnly(exit)
	default:
		server, exact = strings.ToLower(exit)+"-", false // engine not started yet: any server there
	}
	for _, c := range m.exits {
		if c.Kind == config.ExitServer && c.Value != config.DefaultServer && strings.HasPrefix(c.Value, server) {
			if exact {
				server = c.Value
			}
			return located{strings.TrimSuffix(server, "-"), c.Label, c.Lat, c.Lon, exact}, true
		}
	}
	return located{}, false
}

// hostOnly turns "de-fra-wg-socks5-001.relays.mullvad.net:1080" into the
// relay name.
func hostOnly(s string) string {
	s = strings.ToLower(s)
	s, _, _ = strings.Cut(s, ":")
	s, _, _ = strings.Cut(s, ".")
	return s
}

// cell is one drawn character with its style.
type cell struct {
	r  rune
	st lipgloss.Style
}

func (m Model) viewGlobe(w, h int) string {
	loc, ok := m.locate()
	clat, clon := m.cam.lat, m.cam.lon
	if !m.cam.ready {
		clat, clon = loc.lat, loc.lon
		if !ok {
			clat, clon = 20, 10
		}
	}
	gw := w - 3
	p := globe.Render(gw, h, clat, clon, loc.lat, loc.lon)
	const top = 3 // headroom above the globe for the beam
	grid := make([][]cell, h+top)
	for y := range grid {
		grid[y] = make([]cell, gw)
		for x := range grid[y] {
			grid[y][x] = cell{' ', base}
			if y >= top {
				switch p.Kinds[y-top][x] {
				case globe.Land:
					grid[y][x] = cell{p.Runes[y-top][x], base}
				case globe.Edge:
					grid[y][x] = cell{p.Runes[y-top][x], dim}
				}
			}
		}
	}
	if ok && p.MarkOK {
		m.beacon(grid, p.MarkX, p.MarkY+top)
	}
	rows := []string{""}
	for _, row := range grid {
		var b strings.Builder
		b.WriteString(base.Render(" "))
		for _, c := range row {
			b.WriteString(c.st.Render(string(c.r)))
		}
		rows = append(rows, b.String())
	}
	caption := dim.Render("  no server selected")
	if ok {
		where := "  ● " + loc.place
		what := "    " + loc.server
		if !loc.exact {
			what = "    any server in " + loc.server + " · picked at start"
		}
		caption = marker.Render(ansi.Truncate(where, w-1, "…")) + "\n" + dim.Render(ansi.Truncate(what, w-1, "…"))
	}
	rows = append(rows, "", caption)
	return lipgloss.NewStyle().Width(w).Background(black).Render(strings.Join(rows, "\n"))
}

// beacon draws a pillar of light rising from the server: a pulsing core,
// a beam that breathes in height with a spark climbing it, a flare that
// twinkles at the top, and ripples spreading along the ground.
func (m Model) beacon(g [][]cell, x, y int) {
	f := m.cam.frame
	put := func(cx, cy int, r rune, c lipgloss.Color, bold bool) {
		if cy >= 0 && cy < len(g) && cx >= 0 && cx < len(g[cy]) {
			g[cy][cx] = cell{r, base.Foreground(c).Bold(bold)}
		}
	}
	// ground ripples: a ring that expands left and right, fading out
	if r := f / 2 % 5; r > 0 {
		c := beam[min(r, len(beam)-1)]
		put(x-r, y, '·', c, false)
		put(x+r, y, '·', c, false)
	}
	put(x-1, y, '◂', beam[2], true)
	put(x+1, y, '▸', beam[2], true)
	// beam: 4..6 cells tall, breathing
	height := 5 + int(math.Round(math.Sin(float64(f)/6)))
	spark := f % (height + 3)
	for i := 1; i <= height; i++ {
		c := beam[min(1+i*(len(beam)-2)/height, len(beam)-1)]
		r := '┃'
		if i > height*2/3 {
			r = '│'
		}
		if i == spark {
			c, r = beam[0], '┃'
		}
		put(x, y-i, r, c, i == spark)
	}
	flare := []rune{'✦', '✧', '·', '✧'}[f/3%4]
	put(x, y-height-1, flare, beam[1+f/3%2], true)
	// core pulses between white-hot and bright green
	core := beam[0]
	if f/4%2 == 1 {
		core = beam[2]
	}
	put(x, y, '●', core, true)
}
