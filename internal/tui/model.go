package tui

import (
	"fmt"
	"github.com/blockdev2/mullsocks/internal/detect"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	zone "github.com/lrstanley/bubblezone"

	"github.com/blockdev2/mullsocks/internal/app"
	"github.com/blockdev2/mullsocks/internal/config"
)

type mode int

const (
	modeMain mode = iota
	modeAdd
	modePick // add program, step 1: which program
	modeExits
	modeConfirm
	modeHelp
)

const (
	minW, minH  = 80, 24
	refreshEach = 4 * time.Second
	logMax      = 200
)

type logLine struct {
	At     time.Time
	Status string // ok | warn | fail | info
	Text   string
	Route  string // program it is about ("system" = Windows proxy, "" = general)
}

type confirmState struct {
	Text string
	Yes  tea.Cmd
	OnNo bool // which option is highlighted
	// Optional second action and button names; without them No just closes.
	No              tea.Cmd
	YesText, NoText string
}

// Model is the whole UI state. The list has three kinds of rows: row 0 is
// the Windows proxy, rows 1..n are programs, the last row is "Add program".
type Model struct {
	be       Backend
	now      func() time.Time
	w, h     int
	ov       app.Overview
	loaded   bool
	sel      int // selected list row
	focus    int // focused inspector control, -1 = none
	mode     mode
	busy     string // running operation, "" when idle
	log      []logLine
	logRoute string                  // route new log lines belong to while handling a result
	results  map[string][]app.Result // last verification per route ("system" = Windows)
	exits    []app.Choice            // all countries/cities/servers, for names and the picker
	form     form
	picker   picker
	confirm  confirmState
	cam      camera // globe animation state
	pick     pick
	progs    []detect.Program // detected programs, loaded once
	zones    *zone.Manager    // clickable regions of the last frame
}

func New(be Backend) Model {
	return Model{be: be, now: time.Now, results: map[string][]app.Result{}, w: minW, h: minH, focus: -1, zones: zone.New()}
}

// ---- messages ----

type overviewMsg app.Overview
type tickMsg struct{}
type animMsg struct{}
type doneMsg struct {
	op      string
	lines   []string
	err     error
	changed bool // config changed: offer a restart if the engine runs
}
type verifyMsg struct {
	name string
	rs   []app.Result
	err  error
}
type serversMsg struct {
	list []app.Choice
	err  error
}
type verifyLaterMsg struct{ name string }

// ---- commands (all I/O happens here, never in Update/View) ----

func (m Model) refresh() tea.Cmd {
	be := m.be
	return func() tea.Msg { return overviewMsg(be.Overview()) }
}

func (m Model) loadExits() tea.Cmd {
	be := m.be
	return func() tea.Msg {
		l, err := be.Exits()
		return serversMsg{l, err}
	}
}

func tick() tea.Cmd { return tea.Tick(refreshEach, func(time.Time) tea.Msg { return tickMsg{} }) }

func run(op string, changed bool, f func() ([]string, error)) tea.Cmd {
	return func() tea.Msg {
		l, err := f()
		return doneMsg{op: op, lines: l, err: err, changed: changed}
	}
}

func (m Model) verify(name string) tea.Cmd {
	be := m.be
	return func() tea.Msg {
		rs, err := be.Verify(name)
		return verifyMsg{name, rs, err}
	}
}

func (m Model) Init() tea.Cmd { return tea.Batch(m.refresh(), m.loadExits(), tick(), anim()) }

// ---- selection ----

func (m Model) rows() int        { return len(m.ov.Apps) + 2 }
func (m Model) onWindows() bool  { return m.sel == 0 }
func (m Model) onAddRow() bool   { return m.sel == len(m.ov.Apps)+1 }
func (m Model) addRowIndex() int { return len(m.ov.Apps) + 1 }
func (m *Model) selectRow(i int) { m.sel, m.focus = max(0, min(i, m.rows()-1)), -1 }
func (m Model) appRow(i int) int { return i + 1 }
func (m Model) routeName() string { // name used for results/verify of the selection
	if m.onWindows() {
		return config.SystemName
	}
	a, _ := m.current()
	return a.Name
}

func (m Model) current() (config.App, bool) {
	if i := m.sel - 1; i >= 0 && i < len(m.ov.Apps) {
		return m.ov.Apps[i], true
	}
	return config.App{}, false
}

func (m *Model) addLog(status, f string, a ...any) {
	m.logFor(m.logRoute, status, f, a...)
}

// logFor adds a line to one program's activity.
func (m *Model) logFor(route, status, f string, a ...any) {
	m.log = append(m.log, logLine{m.now(), status, fmt.Sprintf(f, a...), route})
	if len(m.log) > logMax {
		m.log = m.log[len(m.log)-logMax:]
	}
}

// ---- inspector controls ----

// control is one focusable thing in the inspector: an editable field or a
// button. Every control has a shortcut key and can be clicked.
type control struct {
	Key     string
	Label   string // button text, or field name
	Field   bool
	Enabled bool
	Do      func(m *Model) tea.Cmd
}

func (m Model) controls() []control {
	switch {
	case m.onWindows():
		on := "Turn on"
		if m.ov.System.Enabled {
			on = "Turn off"
		}
		return []control{
			{"c", "Change Region", false, true, (*Model).openExitsForSystem},
			{"w", on, false, true, (*Model).toggleSystem},
			{"v", "Verify", false, m.ov.Running && m.ov.System.Enabled, (*Model).verifyOne},
		}
	case m.onAddRow():
		return []control{{"a", "Add program", false, true, (*Model).openAdd}}
	}
	a, _ := m.current()
	return []control{
		{"m", "Method", true, true, (*Model).cycleMethod},
		{"u", "UDP", true, a.Method != config.MethodNone, (*Model).toggleUDP},
		{"c", "Change Region", false, true, (*Model).openExitsForApp},
		{"o", "Open", false, a.Method != config.MethodNone, (*Model).launch},
		{"v", "Verify", false, m.ov.Running, (*Model).verifyOne},
		{"x", "Close all", false, a.Method != config.MethodNone, (*Model).askCloseAll},
		{"d", "Remove", false, true, (*Model).askRemove},
	}
}

// sysTarget is the picker target meaning "the Windows proxy", not an app.
const sysTarget = "\x00windows"

// ---- actions ----

func (m *Model) start(op string, cmd tea.Cmd) tea.Cmd {
	m.busy = op
	return cmd
}

func (m *Model) toggleEngine() tea.Cmd {
	if m.ov.Running {
		return m.start("Stopping engine", run("Stop engine", false, m.be.Stop))
	}
	if len(m.ov.Apps) == 0 && !m.ov.System.Enabled {
		m.addLog("warn", "nothing to run yet: add a program or turn on the Windows proxy")
		return nil
	}
	return m.start("Starting engine", run("Start engine", false, m.be.Start))
}

func (m *Model) restart() tea.Cmd {
	if !m.ov.Running {
		m.addLog("warn", "the engine is not running")
		return nil
	}
	return m.start("Restarting engine", run("Restart", false, m.be.Restart))
}

func (m *Model) verifyAll() tea.Cmd {
	if !m.ov.Running {
		m.addLog("warn", "start the engine first (s)")
		return nil
	}
	return m.start("Verifying all", m.verify(""))
}

func (m *Model) verifyOne() tea.Cmd {
	n := m.routeName()
	return m.start("Verifying "+n, m.verify(n))
}

func (m *Model) launch() tea.Cmd {
	a, _ := m.current()
	be := m.be
	return m.start("Opening "+a.Name, run("Open "+a.Name, false, func() ([]string, error) { return be.Launch(a.Name) }))
}

func (m *Model) openExits(target, current string) tea.Cmd {
	m.picker = newPicker(target, m.exits, current)
	m.mode = modeExits
	cmds := []tea.Cmd{m.picker.input.Focus()}
	if len(m.exits) == 0 {
		cmds = append(cmds, m.loadExits())
	}
	return tea.Batch(cmds...)
}

func (m *Model) openExitsForSystem() tea.Cmd { return m.openExits(sysTarget, m.ov.System.Exit) }

func (m *Model) openExitsForApp() tea.Cmd {
	a, _ := m.current()
	return m.openExits(a.Name, a.Exit)
}

func (m *Model) toggleSystem() tea.Cmd {
	enable := !m.ov.System.Enabled
	op := "Windows proxy off"
	if enable {
		op = "Windows proxy on"
	}
	be := m.be
	return m.start(op, run(op, false, func() ([]string, error) { return be.SetSystem(&enable, "") }))
}

func (m *Model) askCloseAll() tea.Cmd {
	a, _ := m.current()
	be := m.be
	m.confirm = confirmState{
		Text: fmt.Sprintf("Close every running copy of %s, including the tray icon? Unsaved work in it is lost.", a.Name),
		Yes:  run("Close all "+a.Name, false, func() ([]string, error) { return be.CloseAll(a.Name) }),
		OnNo: true,
	}
	m.mode = modeConfirm
	return nil
}

// offerReopen follows a failed Open of an app that is already running
// without the proxy: close all of it and open it again, proxied.
func (m *Model) offerReopen(name string) {
	be := m.be
	m.confirm = confirmState{
		Text: fmt.Sprintf("%s is already open without the proxy. Close all of it and open it again through the proxy? Unsaved work in it is lost.", name),
		Yes: run("Open "+name, false, func() ([]string, error) {
			l, err := be.CloseAll(name)
			if err != nil {
				return l, err
			}
			time.Sleep(1500 * time.Millisecond) // let it release its profile lock
			l2, err := be.Launch(name)
			return append(l, l2...), err
		}),
	}
	m.mode = modeConfirm
}

// offerOrphanFix runs when the interface opens while Windows still points
// at a stopped engine (it crashed, or the PC restarted). Apps that follow
// the Windows proxy have no internet until one of the two fixes runs; it is
// never done silently, since restoring would let them out without a proxy.
func (m *Model) offerOrphanFix() {
	be := m.be
	m.confirm = confirmState{
		Text: "Windows still points at mullsocks, but the engine is stopped, so programs that follow the Windows proxy have no internet.\n\n" +
			"Start the engine to use the Windows exit again, or restore your own Windows proxy settings. Esc leaves it blocked.",
		Yes:     run("Start engine", false, be.Start),
		No:      run("Restore Windows proxy", false, be.Restore),
		YesText: "Start engine",
		NoText:  "Restore Windows settings",
	}
	m.mode = modeConfirm
}

func (m *Model) askRemove() tea.Cmd {
	a, _ := m.current()
	be := m.be
	m.confirm = confirmState{
		Text: fmt.Sprintf("Remove %s from the list? The program itself is not touched.", a.Name),
		Yes:  run("Remove "+a.Name, true, func() ([]string, error) { return be.Remove(a.Name) }),
		OnNo: true,
	}
	m.mode = modeConfirm
	return nil
}

// saveApp re-saves the selected app after mutate changes a copy of it.
func (m *Model) saveApp(op string, mutate func(*config.App)) tea.Cmd {
	a, ok := m.current()
	if !ok {
		return nil
	}
	mutate(&a)
	f := app.AddFlags{Name: a.Name, Exit: a.Exit, Method: a.Method, Args: strings.Join(a.Args, " "), AllowUDP: a.AllowUDP}
	be, path := m.be, a.Path
	return m.start("Saving", run(op, true, func() ([]string, error) { return be.Add(path, f) }))
}

func (m *Model) cycleMethod() tea.Cmd {
	return m.saveApp("Method", func(a *config.App) {
		for i, x := range config.Methods {
			if x == a.Method {
				a.Method = config.Methods[(i+1)%len(config.Methods)]
				return
			}
		}
		a.Method = config.MethodAuto
	})
}

func (m *Model) toggleUDP() tea.Cmd {
	return m.saveApp("UDP", func(a *config.App) { a.AllowUDP = !a.AllowUDP })
}

// setExit applies a choice from the picker.
func (m *Model) setExit(target, exit string) tea.Cmd {
	if target == sysTarget {
		be := m.be
		return m.start("Saving", run("Windows proxy exit", false, func() ([]string, error) { return be.SetSystem(nil, exit) }))
	}
	for i, a := range m.ov.Apps {
		if a.Name == target {
			m.sel = m.appRow(i)
			return m.saveApp("Exit of "+a.Name, func(a *config.App) { a.Exit = exit })
		}
	}
	return nil
}

// ---- update ----

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, nil
	case tickMsg:
		return m, tea.Batch(m.refresh(), tick())
	case animMsg:
		m.animate()
		return m, anim()
	case overviewMsg:
		if msg.Err != "" && msg.Err != m.ov.Err {
			m.addLog("fail", "configuration: %s", msg.Err)
		}
		first := !m.loaded
		m.ov, m.loaded = app.Overview(msg), true
		if first && m.ov.System.Dangling && m.mode == modeMain {
			m.offerOrphanFix()
		}
		if m.sel >= m.rows() {
			m.selectRow(m.rows() - 1)
		}
		if m.focus >= len(m.controls()) {
			m.focus = -1
		}
		return m, nil
	case doneMsg:
		m.busy = ""
		m.logRoute = m.routeOf(msg.op)
		for _, l := range msg.lines {
			m.addLog("info", "%s", clean(l))
		}
		if msg.err != nil {
			m.addLog("fail", "%s: %v", msg.op, msg.err)
		} else {
			m.addLog("ok", "%s: done", msg.op)
		}
		cmds := []tea.Cmd{m.refresh()}
		if name, ok := strings.CutPrefix(msg.op, "Open "); ok && msg.err != nil && strings.Contains(msg.err.Error(), "already running") {
			m.offerReopen(name)
		}
		if strings.HasPrefix(msg.op, "Open ") && msg.err == nil {
			name := strings.TrimPrefix(msg.op, "Open ")
			m.addLog("info", "checking %s in 8s, once it has opened connections", name)
			cmds = append(cmds, tea.Tick(8*time.Second, func(time.Time) tea.Msg { return verifyLaterMsg{name} }))
		}
		if msg.changed && msg.err == nil && m.ov.Running {
			be := m.be
			m.confirm = confirmState{
				Text: "Saved. Restart the engine now so it takes effect? Open connections drop for a moment.",
				Yes:  run("Restart", false, be.Restart),
			}
			m.mode = modeConfirm
		}
		m.logRoute = ""
		return m, tea.Batch(cmds...)
	case verifyLaterMsg:
		if m.busy != "" {
			return m, nil
		}
		return m, m.start("Verifying "+msg.name, m.verify(msg.name))
	case verifyMsg:
		m.busy = ""
		if msg.err != nil {
			m.addLog("fail", "verification: %v", msg.err)
			return m, nil
		}
		fails := 0
		per := map[string][]app.Result{}
		for _, r := range msg.rs {
			per[r.App] = append(per[r.App], r)
			if r.Status == "fail" {
				fails++
			}
		}
		for name, rs := range per {
			if name != "-" {
				m.results[name] = rs
			}
		}
		scope := msg.name
		if scope == "" {
			scope = "everything"
		} else if scope == config.SystemName {
			scope = "Windows proxy"
		}
		if fails > 0 {
			m.logFor(msg.name, "fail", "verified %s: %d problem(s)", scope, fails)
		} else {
			m.logFor(msg.name, "ok", "verified %s: all good", scope)
		}
		for _, r := range msg.rs {
			if r.Status != "ok" {
				route := r.App
				if route == "-" {
					route = ""
				}
				m.logFor(route, r.Status, "%s: %s", r.Check, r.Detail)
			}
		}
		return m, nil
	case serversMsg:
		if msg.err != nil {
			m.addLog("fail", "list Mullvad servers: %v", msg.err)
		}
		m.exits = msg.list
		if m.mode == modeExits {
			m.picker.setItems(msg.list)
		}
		return m, nil
	case detectMsg:
		m.pick.loading = false
		m.progs = msg.list
		if m.progs == nil {
			m.progs = []detect.Program{}
		}
		if msg.err != nil {
			m.pick.err = "could not list installed programs: " + msg.err.Error()
		}
		if m.pick.q != "" && len(m.found()) > 0 {
			m.pick.i = pickFirst // typed before the list arrived
		}
		return m, nil
	case browseMsg:
		m.pick.browsing = false
		switch {
		case msg.err != nil:
			m.pick.err = "the file picker failed: " + msg.err.Error()
		case msg.path != "" && m.mode == modePick:
			return m, m.openForm(msg.path)
		}
		return m, nil
	case tea.MouseMsg:
		return m.updateMouse(msg)
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case modeAdd:
			return m.updateForm(msg)
		case modePick:
			return m.updatePick(msg)
		case modeExits:
			return m.updatePicker(msg)
		case modeConfirm:
			return m.updateConfirm(msg)
		case modeHelp:
			m.mode = modeMain
			return m, nil
		}
		return m.updateMain(msg)
	}
	return m, nil
}

func displayName(route string) string {
	if route == config.SystemName {
		return "Windows"
	}
	return route
}

// global keys work everywhere on the main screen.
var global = map[string]func(m *Model) tea.Cmd{
	"s": (*Model).toggleEngine,
	"r": (*Model).restart,
	"V": (*Model).verifyAll,
	"a": (*Model).openAdd,
	"w": func(m *Model) tea.Cmd { m.selectRow(0); return m.toggleSystem() },
	"g": func(m *Model) tea.Cmd { m.selectRow(0); return m.openExitsForSystem() },
	// e: older shortcut for "Change exit" on the selected program
	"e": func(m *Model) tea.Cmd {
		if m.onWindows() || m.onAddRow() {
			return nil
		}
		return m.openExitsForApp()
	},
}

func (m Model) updateMain(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	cs := m.controls()
	switch k.String() {
	case "q":
		return m, tea.Quit
	case "esc":
		m.focus = -1
		return m, nil
	case "?":
		m.mode = modeHelp
		return m, nil
	case "up", "k":
		m.selectRow(m.sel - 1)
		return m, nil
	case "down", "j":
		m.selectRow(m.sel + 1)
		return m, nil
	case "home":
		m.selectRow(0)
		return m, nil
	case "end":
		m.selectRow(m.rows() - 1)
		return m, nil
	case "tab", "right", "l":
		m.focus = (m.focus + 1) % len(cs)
		return m, nil
	case "shift+tab", "left", "h":
		if m.focus <= 0 {
			m.focus = len(cs) - 1
		} else {
			m.focus--
		}
		return m, nil
	case "enter", " ":
		if m.focus < 0 {
			return m.press(primary(m, cs)) // Enter on a row runs its main action
		}
		return m.press(cs[m.focus])
	}
	for i, c := range cs {
		if k.String() == c.Key {
			m.focus = i
			return m.press(c)
		}
	}
	if f, ok := global[k.String()]; ok {
		if m.busy != "" {
			m.addLog("warn", "please wait: %s", strings.ToLower(m.busy))
			return m, nil
		}
		cmd := f(&m)
		return m, cmd
	}
	return m, nil
}

// primary is the action Enter runs on a row: open a program, toggle the
// Windows proxy, or add a program.
func primary(m Model, cs []control) control {
	for _, c := range cs {
		if !c.Field && c.Enabled {
			return c
		}
	}
	return cs[0]
}

func (m Model) press(c control) (tea.Model, tea.Cmd) {
	if m.busy != "" {
		m.addLog("warn", "please wait: %s", strings.ToLower(m.busy))
		return m, nil
	}
	if !c.Enabled {
		reason := "not available right now"
		if c.Label == "Verify" {
			reason = "start the engine first (s)"
		}
		m.addLog("warn", "%s: %s", c.Label, reason)
		return m, nil
	}
	cmd := c.Do(&m)
	return m, cmd
}

func (m Model) updateConfirm(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "left", "right", "tab", "shift+tab", "h", "l":
		m.confirm.OnNo = !m.confirm.OnNo
	case "y":
		m.mode = modeMain
		return m, m.start("Working", m.confirm.Yes)
	case "n":
		m.mode = modeMain
		if m.confirm.No != nil {
			return m, m.start("Working", m.confirm.No)
		}
	case "esc", "q":
		m.mode = modeMain
	case "enter", " ":
		m.mode = modeMain
		if !m.confirm.OnNo {
			return m, m.start("Working", m.confirm.Yes)
		}
		if m.confirm.No != nil {
			return m, m.start("Working", m.confirm.No)
		}
	}
	return m, nil
}
