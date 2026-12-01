package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/blockdev2/mullsocks/internal/app"
	"github.com/blockdev2/mullsocks/internal/config"
)

// Layout constants (cells).
const (
	listW = 34 // left column: the exits list
	gap   = 3  // between list and inspector
)

func (m Model) View() string {
	if m.w < minW || m.h < minH {
		msg := fmt.Sprintf("Window too small: %dx%d.\nResize to at least %dx%d.\n\nq to quit", m.w, m.h, minW, minH)
		return m.zones.Scan(paintBackground(lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center, base.Render(msg),
			lipgloss.WithWhitespaceBackground(black)), m.w))
	}
	var body string
	switch m.mode {
	case modeAdd:
		body = m.viewForm()
	case modePick:
		body = m.viewPick()
	case modeExits:
		body = m.viewPicker()
	case modeConfirm:
		body = m.viewConfirm()
	case modeHelp:
		body = m.viewHelp()
	default:
		body = m.viewMain()
	}
	header, footer := m.viewHeader(), m.viewFooter()
	room := m.h - lipgloss.Height(header) - lipgloss.Height(footer)
	body = clipLines(body, room)
	parts := []string{header, body}
	if g := room - lipgloss.Height(body); g > 0 {
		parts = append(parts, strings.Repeat("\n", g-1))
	}
	frame := lipgloss.JoinVertical(lipgloss.Left, append(parts, footer)...)
	return m.zones.Scan(paintBackground(clipLines(frame, m.h), m.w))
}

func clipLines(s string, n int) string {
	l := strings.Split(s, "\n")
	if n < 0 {
		n = 0
	}
	if len(l) > n {
		l = l[:n]
	}
	return strings.Join(l, "\n")
}

func (m Model) hr() string { return rule.Render(strings.Repeat("─", m.w-2)) }

// ---- header / footer ----

func (m Model) viewHeader() string {
	left := title.Render("mullsocks")
	var eng string
	switch {
	case !m.loaded:
		eng = dim.Render("loading…")
	case m.ov.Running && m.ov.Stale:
		eng = bold.Render("! Engine on · restart to apply (r)")
	case m.ov.Running:
		eng = bold.Render("● Engine on") + dim.Render(fmt.Sprintf(" pid %d", m.ov.PID))
	default:
		eng = base.Render("○ Engine off") + dim.Render(" · s to start")
	}
	eng = m.zones.Mark("engine", eng) // click toggles the engine
	vpn := base.Render("✗ Mullvad " + m.ov.Mullvad)
	if m.ov.Mullvad == "connected" {
		vpn = base.Render("✓ Mullvad ") + dim.Render(m.ov.Relay)
	}
	right := eng + base.Render("    ") + vpn + base.Render(" ")
	pad := m.w - lipgloss.Width(left) - lipgloss.Width(right)
	line := ansi.Truncate(left+base.Render(strings.Repeat(" ", max(1, pad)))+right, m.w, "…")
	return lipgloss.JoinVertical(lipgloss.Left, "", line, " "+m.hr())
}

func (m Model) viewFooter() string {
	var hints string
	switch m.mode {
	case modeAdd:
		hints = "tab/↑↓ field  ←→ method  space toggle  enter next  ctrl+s save  esc cancel"
	case modeExits:
		hints = "type to search  ↑↓ move  →/enter open country  enter choose  ← back  esc close"
	case modeConfirm:
		hints = "←→ choose  enter confirm  y yes  n no"
	case modeHelp:
		hints = "any key or click to go back"
	default:
		hints = m.contextHints()
	}
	status := dim.Render(hints)
	if m.busy != "" {
		status = bold.Render("… "+m.busy) + dim.Render("   "+hints)
	}
	return lipgloss.JoinVertical(lipgloss.Left, " "+m.hr(), " "+ansi.Truncate(status, m.w-2, "…"))
}

// contextHints lists the keys that matter for the current selection.
func (m Model) contextHints() string {
	var keys []string
	for _, c := range m.controls() {
		if c.Enabled {
			keys = append(keys, c.Key+" "+strings.ToLower(c.Label))
		}
	}
	return "↑↓ select  " + strings.Join(keys, "  ") + "  ·  s engine  V verify all  ? help  q quit"
}

// ---- main screen ----

func (m Model) viewMain() string {
	bodyH := m.h - lipgloss.Height(m.viewHeader()) - lipgloss.Height(m.viewFooter())
	gw, gh := m.globeSize(bodyH)
	rw := m.w - gw // right side: list, inspector and activity
	inspW := rw - listW - gap - 2
	top := lipgloss.JoinHorizontal(lipgloss.Top,
		base.Render(" "), m.viewList(), base.Render(strings.Repeat(" ", gap-1)),
		m.viewInspector(inspW))
	logH := m.h - 5 - lipgloss.Height(top) - 2
	right := lipgloss.JoinVertical(lipgloss.Left, "", top, "", m.viewLog(max(2, logH), rw))
	if gw == 0 {
		return right
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, m.viewGlobe(gw, gh), right)
}

// ---- list ----

// compactExit is the short exit shown in the list: "de", "us-nyc",
// "de-fra-001", or "relay".
func compactExit(exit string) string {
	switch {
	case exit == "" || exit == config.DefaultServer:
		return "relay"
	case config.ExitKind(exit) != config.ExitServer:
		return strings.ToLower(exit)
	}
	return strings.Replace(config.ShortExit(exit), "-wg-socks5-", "-", 1)
}

func statusOf(rs []app.Result) string {
	if len(rs) == 0 {
		return "·"
	}
	s := "✓"
	for _, r := range rs {
		if r.Status == "fail" {
			return "✗"
		}
		if r.Status == "warn" {
			s = "!"
		}
	}
	return s
}

func (m Model) row(i int, name, exit, state string) string {
	w := listW - 2
	line := fmt.Sprintf(" %-13s %-10s %s", ansi.Truncate(name, 13, "…"), ansi.Truncate(exit, 10, "…"), state)
	line = ansi.Truncate(line, w, "…")
	line += strings.Repeat(" ", max(0, w-lipgloss.Width(line)))
	st := base
	if i == m.sel {
		st = sel
		line = "▌" + line[1:]
	}
	return m.zones.Mark(rowZone(i), st.Render(line))
}

func (m Model) windowsState() string {
	s := m.ov.System
	switch {
	case s.Dangling:
		return "✗ dead"
	case s.Enabled && s.Active:
		return "● on"
	case s.Enabled:
		return "◐ on"
	}
	return "○ off"
}

func (m Model) viewList() string {
	rows := []string{bold.Render(" Exits") + dim.Render(fmt.Sprintf("  %d program(s) + Windows", len(m.ov.Apps))), ""}
	rows = append(rows, m.row(0, "Windows", compactExit(m.ov.System.Exit), m.windowsState()))
	rows = append(rows, dim.Render(" "+strings.Repeat("╌", listW-4)))
	for i, a := range m.ov.Apps {
		rows = append(rows, m.row(m.appRow(i), a.Name, compactExit(a.Exit), statusOf(m.results[a.Name])))
	}
	if len(m.ov.Apps) == 0 {
		rows = append(rows, dim.Render("  No programs yet."))
	}
	rows = append(rows, "", m.row(m.addRowIndex(), "+ Add program", "", ""))
	rows = append(rows, "", dim.Render(" ✓ ok ! warn ✗ issue · unchecked"))
	return lipgloss.NewStyle().Width(listW).Background(black).Render(strings.Join(rows, "\n"))
}

// ---- inspector ----

// exitLabel turns an exit spec into words: "Germany · any server",
// "Frankfurt, Germany · any server", or the server name.
func (m Model) exitLabel(exit string) string {
	if exit == "" || exit == config.DefaultServer {
		return "Connected relay · follows Mullvad"
	}
	for _, c := range m.exits {
		if c.Value == strings.ToLower(exit) {
			switch c.Kind {
			case config.ExitCountry:
				return countryName(c) + " · any server"
			case config.ExitCity:
				return countryName(c) + " · any server"
			}
			return c.Value + " · " + c.Label
		}
	}
	return config.ShortExit(exit)
}

// inUse is the server and IP the exit really uses, from the engine's choice
// and the last verification.
func (m Model) inUse(route, exit string) (string, string) {
	server := m.ov.Chosen[route]
	if server == "" && config.ExitKind(exit) == config.ExitServer && exit != config.DefaultServer {
		server = config.ShortExit(exit)
	}
	if !m.ov.Running {
		return "engine off", ""
	}
	ip := "not verified yet · v"
	for _, r := range m.results[route] {
		if r.Check == "Exit" && r.Status == "ok" {
			ip, _, _ = strings.Cut(r.Detail, " — ")
			ip += " · verified"
		}
	}
	if server == "" {
		server = "picked at start"
	}
	return server, ip
}

var methodNames = map[string]string{
	config.MethodAuto:     "Automatic",
	config.MethodFirefox:  "Firefox profile",
	config.MethodChromium: "Chromium flags + Node",
	config.MethodJava:     "Java options",
	config.MethodEnv:      "Environment variables",
	config.MethodNone:     "Manual (port only)",
}

// field renders one editable row: label, value, and its key; focused rows
// are inverted, the whole row is clickable.
func (m Model) field(i int, label, value, key string, w int) string {
	lab := fmt.Sprintf("%-9s ", label)
	end := " " + key + " ›"
	value = ansi.Truncate(value, w-lipgloss.Width(lab)-lipgloss.Width(end)-1, "…")
	pad := strings.Repeat(" ", max(1, w-lipgloss.Width(lab)-lipgloss.Width(value)-lipgloss.Width(end)))
	if i == m.focus {
		return m.zones.Mark(ctlZone(i), sel.Render(lab+value+pad+end))
	}
	return m.zones.Mark(ctlZone(i), dim.Render(lab)+base.Render(value+pad)+dim.Render(end))
}

func (m Model) info(label, value string, w int) string {
	return dim.Render(fmt.Sprintf("%-9s ", label)) + base.Render(ansi.Truncate(value, w-10, "…"))
}

// buttonsRow lays the buttons out left to right, wrapping to a new row when
// the next one would not fit in w.
func (m Model) buttonsRow(cs []control, w int) string {
	var rows []string
	var out []string
	for i, c := range cs {
		if c.Field {
			continue
		}
		st := btnStyle
		switch {
		case i == m.focus:
			st = btnFocus
		case !c.Enabled:
			st = btnOff
		}
		b := m.zones.Mark(ctlZone(i), st.Render(buttonLabel(st, c.Label, c.Key)))
		if len(out) > 0 && lipgloss.Width(lipgloss.JoinHorizontal(lipgloss.Top, out...))+lipgloss.Width(b) > w {
			rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, out...))
			out = nil
		}
		out = append(out, b, base.Height(lipgloss.Height(b)).Render("  ")) // full-height gap: filled buttons must not touch
	}
	rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, out...))
	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

func (m Model) viewInspector(w int) string {
	cs := m.controls()
	var lines []string
	switch {
	case m.onWindows():
		lines = m.inspectWindows(cs, w)
	case m.onAddRow():
		lines = []string{
			bold.Render("Add a program"), "",
			base.Render("Pick an executable and the country it should exit from."),
			dim.Render("Browsers, Electron apps (Discord, Slack…), Java apps and"),
			dim.Render("command-line tools are set up automatically."), "",
			m.buttonsRow(cs, w),
		}
	default:
		lines = m.inspectApp(cs, w)
	}
	return lipgloss.NewStyle().Width(w).Background(black).Render(strings.Join(lines, "\n"))
}

func (m Model) inspectWindows(cs []control, w int) []string {
	s := m.ov.System
	state := "Off · Windows uses its own settings"
	switch {
	case s.Dangling:
		state = "Points at a stopped engine: apps that follow it have no internet"
	case s.Enabled && s.Active:
		state = "On · apps that follow the Windows proxy exit here"
	case s.Enabled:
		state = "On · applied when the engine starts"
	case s.Foreign != "":
		state = "Off · Windows uses " + s.Foreign
	}
	server, ip := m.inUse(config.SystemName, s.Exit)
	lines := []string{
		bold.Render("Windows proxy"),
		dim.Render(ansi.Truncate(state, w, "…")),
		"",
		m.info("Exit", m.exitLabel(s.Exit), w),
	}
	if s.Enabled {
		lines = append(lines, m.info("In use", server, w), m.info("", ip, w))
	}
	lines = append(lines,
		m.info("Port", s.Addr, w),
		m.info("Covers", "Edge, Chrome, Store and .NET apps", w),
		m.info("Bypass", "local network (192.168.*, 10.*)", w),
		"",
		m.buttonsRow(cs, w),
	)
	return append(lines, m.problems(config.SystemName, w)...)
}

func (m Model) inspectApp(cs []control, w int) []string {
	a, _ := m.current()
	udp := "Blocked · TCP only through the proxy"
	if a.AllowUDP {
		udp = "Allowed outside the proxy, over the VPN"
	}
	server, ip := m.inUse(a.Name, a.Exit)
	lines := []string{
		bold.Render(a.Name) + dim.Render("  "+ansi.Truncate(a.Path, w-len(a.Name)-2, "…")),
		"",
		m.info("Exit", m.exitLabel(a.Exit), w),
		m.info("In use", server, w),
		m.info("", ip, w),
		m.field(0, "Method", methodNames[a.Method], "m", w),
		m.field(1, "UDP", udp, "u", w),
		m.info("Port", fmt.Sprintf("%s:%d", m.ov.Listen, a.Port), w),
		"",
		m.buttonsRow(cs, w),
	}
	return append(lines, m.problems(a.Name, w)...)
}

// problems lists failed or warning checks from the last verification.
func (m Model) problems(route string, w int) []string {
	var out []string
	for _, r := range m.results[route] {
		if r.Status == "ok" {
			continue
		}
		sym := map[string]string{"warn": "!", "fail": "✗"}[r.Status]
		out = append(out, base.Render(ansi.Truncate(sym+" "+r.Check+": "+r.Detail, w, "…")))
	}
	return out
}

// ---- activity ----

func (m Model) viewLog(h, w int) string {
	route, title := m.logView()
	head := " " + dim.Render("Activity · "+title+" ")
	rows := []string{head + rule.Render(strings.Repeat("─", max(0, w-1-lipgloss.Width(head))))}
	var lines []logLine
	for _, l := range m.log {
		if l.Route == route || route == config.SystemName && l.Route == "" {
			lines = append(lines, l)
		}
	}
	start := max(0, len(lines)-(h-1))
	if len(lines) == 0 {
		rows = append(rows, dim.Render("  Nothing yet for "+title+". Traffic destinations are never logged."))
	}
	for _, l := range lines[start:] {
		sym := map[string]string{"ok": "✓", "warn": "!", "fail": "✗", "info": " "}[l.Status]
		line := dim.Render("  "+l.At.Format("15:04:05")+" ") + base.Render(sym+" "+l.Text)
		rows = append(rows, ansi.Truncate(line, w-2, "…"))
	}
	return strings.Join(rows, "\n")
}

// ---- modals ----

func (m Model) modal(w int, content string) string {
	box := panel.BorderForeground(white).Width(w).Render(content)
	return lipgloss.Place(m.w, m.h-6, lipgloss.Center, lipgloss.Center, box, lipgloss.WithWhitespaceBackground(black))
}

// buttonLabel underlines the shortcut letter inside the label (exact case
// first, then any case); when the letter is not in the label it appends "[k]".
func buttonLabel(st lipgloss.Style, label, key string) string {
	i := strings.Index(label, key)
	if i < 0 {
		i = strings.Index(strings.ToLower(label), strings.ToLower(key))
	}
	seg := lipgloss.NewStyle().Foreground(st.GetForeground()).Background(st.GetBackground()).Bold(st.GetBold())
	if i < 0 {
		return seg.Render(label + " [" + key + "]")
	}
	return seg.Render(label[:i]) + seg.Underline(true).Render(label[i:i+len(key)]) + seg.Render(label[i+len(key):])
}

func (m Model) viewForm() string {
	f := m.form
	field := func(i int, label, value string) string {
		marker := base.Render("  ")
		if f.field == i {
			marker = bold.Render("› ")
		}
		return m.zones.Mark(fieldZone(i), marker+dim.Render(fmt.Sprintf("%-10s", label))+value)
	}
	btn := func(i int, label string) string {
		if f.field == i {
			return m.zones.Mark(fieldZone(i), btnFocus.Render(label))
		}
		return m.zones.Mark(fieldZone(i), btnStyle.Render(label))
	}
	method := config.Methods[f.method]
	udp := "[ ] blocked"
	if f.udp {
		udp = "[x] allowed outside the proxy"
	}
	exit := f.inputs[fExit].View()
	if v := f.inputs[fExit].Value(); v != "" {
		exit = base.Render(m.exitLabel(v))
	}
	rows := []string{
		bold.Render("Add program"), "",
		field(fPath, "Path", f.inputs[fPath].View()),
		field(fName, "Name", f.inputs[fName].View()),
		field(fExit, "Exit", exit),
		field(fMethod, "Method", base.Render("‹ "+methodNames[method]+" ›")),
		field(fUDP, "UDP", base.Render(udp)),
		"",
		lipgloss.JoinHorizontal(lipgloss.Top, base.Render("  "), btn(fSave, "Save"), base.Render(" "), btn(fCancel, "Cancel")),
	}
	if f.err != "" {
		rows = append(rows, "", base.Render("✗ "+f.err))
	}
	return m.modal(min(84, m.w-4), strings.Join(rows, "\n"))
}

func (m Model) viewPicker() string {
	p := m.picker
	heading := "Choose an exit"
	switch {
	case p.target == sysTarget:
		heading = "Exit for the Windows proxy"
	case p.target != "":
		heading = "Exit for " + p.target
	}
	w := min(80, m.w-4)
	leftW := 26
	rightW := w - leftW - 6
	maxRows := max(3, m.h-16)

	var left []string
	cs := p.countries()
	start := max(0, p.ci-maxRows+1)
	for i := start; i < len(cs) && i < start+maxRows; i++ {
		c := cs[i]
		count := ""
		if c.Code != relayCode {
			count = fmt.Sprint(c.Count)
		}
		line := fmt.Sprintf(" %-*s%4s ", leftW-6, ansi.Truncate(c.Name, leftW-6, "…"), count)
		st := base
		switch {
		case i == p.ci && p.col == 0:
			st = sel
		case i == p.ci:
			st = bold
		}
		left = append(left, m.zones.Mark(pcZone(i), st.Render(line)))
	}
	var right []string
	opts := p.options()
	ostart := max(0, p.ri-maxRows+1)
	for i := ostart; i < len(opts) && i < ostart+maxRows; i++ {
		o := opts[i]
		text := o.Label
		switch o.Kind {
		case config.ExitCity:
			name, _, _ := strings.Cut(o.Label, " · ")
			text = "Any server in " + name
		case config.ExitServer:
			if o.Value != config.DefaultServer {
				text = o.Value
			}
		}
		line := " " + ansi.Truncate(text, rightW-2, "…")
		line += strings.Repeat(" ", max(0, rightW-lipgloss.Width(line)))
		st := base
		if i == p.ri && p.col == 1 {
			st = sel
		} else if o.Kind == config.ExitServer && o.Value != config.DefaultServer {
			st = dim
		}
		right = append(right, m.zones.Mark(prZone(i), st.Render(line)))
	}
	switch {
	case !p.loaded:
		left = []string{dim.Render(" loading Mullvad servers…")}
	case len(cs) == 0:
		left = []string{dim.Render(" nothing matches")}
	}
	cols := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(leftW).Background(black).Render(strings.Join(left, "\n")),
		dim.Render(strings.Repeat("│\n", max(1, max(len(left), len(right)))-1)+"│"),
		base.Render(" "),
		lipgloss.NewStyle().Width(rightW).Background(black).Render(strings.Join(right, "\n")))
	rows := []string{
		bold.Render(heading),
		dim.Render("A country or city picks a working server there each time the engine starts."),
		"",
		base.Render("Search  ") + p.input.View(),
		"",
		cols,
	}
	return m.modal(w, strings.Join(rows, "\n"))
}

func (m Model) viewConfirm() string {
	yl, nl := "Yes", "No"
	if m.confirm.YesText != "" {
		yl, nl = m.confirm.YesText, m.confirm.NoText
	}
	yes, no := btnStyle.Render(yl), btnFocus.Render(nl)
	if !m.confirm.OnNo {
		yes, no = btnFocus.Render(yl), btnStyle.Render(nl)
	}
	w := min(70, m.w-4)
	text := lipgloss.NewStyle().Width(w - 4).Background(black).Foreground(white).Render(m.confirm.Text)
	return m.modal(w, strings.Join([]string{bold.Render("Confirm"), "", text, "",
		lipgloss.JoinHorizontal(lipgloss.Top, m.zones.Mark("yes", yes), base.Render(" "), m.zones.Mark("no", no))}, "\n"))
}

func (m Model) viewHelp() string {
	keys := [][2]string{
		{"↑ ↓", "select Windows, a program, or Add program"},
		{"tab ← →", "move between fields and buttons"},
		{"enter", "use the focused field or button"},
		{"e / g", "change the exit of a program / of Windows"},
		{"m  u", "change method / allow UDP"},
		{"o  v  d", "open, verify, remove the program"},
		{"w", "Windows proxy on / off"},
		{"a", "add a program"},
		{"s  r", "start or stop / restart the engine"},
		{"V", "verify everything"},
		{"q", "quit (the engine keeps running)"},
	}
	rows := []string{bold.Render("Keys"), ""}
	for _, k := range keys {
		rows = append(rows, base.Render(fmt.Sprintf("%-10s", k[0]))+dim.Render(k[1]))
	}
	rows = append(rows, "", dim.Render("Everything can also be clicked. Verify checks the exit IP,"), dim.Render("DNS, and that every connection of the program uses its proxy."))
	return m.modal(64, strings.Join(rows, "\n"))
}
