package tui

import (
	"errors"
	"github.com/blockdev2/mullsocks/internal/detect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/blockdev2/mullsocks/internal/app"
	"github.com/blockdev2/mullsocks/internal/config"
)

type fake struct {
	ov       app.Overview
	added    []app.AddFlags
	removed  []string
	started  int
	sysCalls int
	closed   []string
	restored int
}

func (f *fake) Overview() app.Overview { return f.ov }
func (f *fake) Start() ([]string, error) {
	f.started++
	return []string{"[ ok ] Engine running (PID 9)"}, nil
}
func (f *fake) Stop() ([]string, error)             { return nil, nil }
func (f *fake) Restart() ([]string, error)          { return nil, nil }
func (f *fake) Launch(string) ([]string, error)     { return nil, nil }
func (f *fake) Verify(string) ([]app.Result, error) { return nil, nil }
func (f *fake) Add(p string, fl app.AddFlags) ([]string, error) {
	f.added = append(f.added, fl)
	return nil, nil
}
func (f *fake) Remove(n string) ([]string, error) { f.removed = append(f.removed, n); return nil, nil }
func (f *fake) SetSystem(enable *bool, exit string) ([]string, error) {
	if enable != nil {
		f.ov.System.Enabled = *enable
	}
	if exit != "" {
		f.ov.System.Exit = exit
	}
	f.sysCalls++
	return nil, nil
}
func (f *fake) Exits() ([]app.Choice, error) { return exits(), nil }
func (f *fake) Detect() ([]detect.Program, error) {
	return []detect.Program{{Name: "Brave", Path: `C:\b\brave.exe`}, {Name: "Telegram", Path: `C:\t\Telegram.exe`}}, nil
}
func (f *fake) CloseAll(n string) ([]string, error) { f.closed = append(f.closed, n); return nil, nil }
func (f *fake) Restore() ([]string, error)          { f.restored++; return nil, nil }
func (f *fake) Browse() (string, error)             { return `C:\x\picked.exe`, nil }

func exits() []app.Choice {
	return []app.Choice{
		{Value: config.DefaultServer, Label: "connected relay", Kind: config.ExitServer},
		{Value: "de", Label: "Germany · any server (2)", Kind: config.ExitCountry},
		{Value: "jp", Label: "Japan · any server (1)", Kind: config.ExitCountry},
		{Value: "de-fra", Label: "Frankfurt, Germany · any server (2)", Kind: config.ExitCity},
		{Value: "jp-tyo", Label: "Tokyo, Japan · any server (1)", Kind: config.ExitCity},
		{Value: "de-fra-wg-socks5-001", Label: "Frankfurt, Germany", Kind: config.ExitServer},
		{Value: "de-fra-wg-socks5-002", Label: "Frankfurt, Germany", Kind: config.ExitServer},
		{Value: "jp-tyo-wg-socks5-203", Label: "Tokyo, Japan", Kind: config.ExitServer},
	}
}

func setup(t *testing.T) (Model, *fake) {
	t.Helper()
	f := &fake{ov: app.Overview{Running: true, PID: 42, Mullvad: "connected", Relay: "se-got-wg-004", Listen: "127.0.0.1",
		Apps: []config.App{
			{Name: "firefox-dev", Path: `C:\f\firefox.exe`, Exit: "de", Port: 2081, Method: "firefox"},
			{Name: "discord", Path: `C:\d\Discord.exe`, Exit: config.DefaultServer, Port: 2082, Method: "auto"},
		},
		System: app.SystemState{Exit: "jp", Addr: "127.0.0.1:2080"},
	}}
	m := New(f)
	m.now = func() time.Time { return time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC) }
	m = step(m, tea.WindowSizeMsg{Width: 110, Height: 32})
	m = step(m, overviewMsg(f.ov))
	m = step(m, serversMsg{list: exits()})
	return m, f
}

func step(m Model, msg tea.Msg) Model {
	n, _ := m.Update(msg)
	return n.(Model)
}

// press sends keys and runs the resulting commands (one level deep).
func press(m Model, keys ...string) Model {
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "up":
			msg = tea.KeyMsg{Type: tea.KeyUp}
		case "right":
			msg = tea.KeyMsg{Type: tea.KeyRight}
		case "ctrl+s":
			msg = tea.KeyMsg{Type: tea.KeyCtrlS}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		n, cmd := m.Update(msg)
		m = drain(n.(Model), cmd)
	}
	return m
}

func drain(m Model, cmd tea.Cmd) Model {
	if cmd == nil {
		return m
	}
	switch msg := cmd().(type) {
	case doneMsg, verifyMsg, serversMsg, detectMsg, browseMsg:
		n, _ := m.Update(msg)
		return n.(Model)
	case tea.BatchMsg:
		for _, c := range msg {
			m = drain(m, c)
		}
	}
	return m
}

func TestListHasWindowsProgramsAndAddRow(t *testing.T) {
	m, _ := setup(t)
	if !m.onWindows() {
		t.Fatal("Windows is the first row")
	}
	m = press(m, "down")
	if a, _ := m.current(); a.Name != "firefox-dev" {
		t.Fatalf("second row is the first program, got %q", a.Name)
	}
	m = press(m, "down", "down")
	if !m.onAddRow() {
		t.Fatal("last row is Add program")
	}
	m = press(m, "down")
	if !m.onAddRow() {
		t.Fatal("selection clamps at the end")
	}
	m = press(m, "enter")
	if m.mode != modePick {
		t.Fatal("Enter on Add program opens the program picker")
	}
}

func TestPerAppCountryInTwoSteps(t *testing.T) {
	m, f := setup(t)
	m = press(m, "down", "down") // discord
	m = press(m, "e")
	if m.mode != modeExits || m.picker.target != "discord" {
		t.Fatal("e opens the exit picker for the selected program")
	}
	m = press(m, "japan")
	if c, _ := m.picker.selected(); c.Code != "jp" {
		t.Fatalf("search selects the country, got %+v", c)
	}
	m = press(m, "enter") // into Japan
	if m.picker.col != 1 || m.picker.options()[0].Value != "jp" {
		t.Fatal("right column starts with 'any server in Japan'")
	}
	m = press(m, "down", "enter") // Tokyo city
	if len(f.added) != 1 || f.added[0].Exit != "jp-tyo" || f.added[0].Name != "discord" || f.added[0].Method != "auto" {
		t.Fatalf("city exit saved for discord only, keeping its method: %+v", f.added)
	}
	if m.mode != modeConfirm {
		t.Fatal("running engine: offer a restart so it takes effect")
	}
}

func TestPickerOpensOnCurrentExit(t *testing.T) {
	m, _ := setup(t)
	m = press(m, "down", "e") // firefox-dev, exit "de"
	if c, _ := m.picker.selected(); c.Code != "de" {
		t.Fatalf("picker should open on Germany, got %+v", c)
	}
}

func TestInlineMethodAndUDP(t *testing.T) {
	m, f := setup(t)
	m = press(m, "down", "m")
	if len(f.added) != 1 || f.added[0].Method != config.MethodChromium {
		t.Fatalf("m cycles the method (firefox → chromium): %+v", f.added)
	}
	m = press(m, "n", "u")
	if len(f.added) != 2 || !f.added[1].AllowUDP {
		t.Fatalf("u toggles UDP: %+v", f.added)
	}
}

func TestWindowsHasItsOwnExit(t *testing.T) {
	m, f := setup(t)
	m = press(m, "w")
	if f.sysCalls != 1 || !f.ov.System.Enabled {
		t.Fatal("w turns the Windows proxy on")
	}
	m = step(m, overviewMsg(f.ov))
	m = press(m, "g", "germany", "enter", "enter")
	if f.ov.System.Exit != "de" {
		t.Fatalf("g chooses the Windows exit: %q", f.ov.System.Exit)
	}
	if len(f.added) != 0 {
		t.Fatal("changing Windows must not touch any program")
	}
}

func TestRemoveNeedsConfirmation(t *testing.T) {
	m, f := setup(t)
	m = press(m, "down", "d")
	if m.mode != modeConfirm || !m.confirm.OnNo {
		t.Fatal("remove asks, defaulting to No")
	}
	m = press(m, "enter")
	if len(f.removed) != 0 {
		t.Fatal("No must not remove")
	}
	m = press(m, "d", "y")
	if len(f.removed) != 1 || f.removed[0] != "firefox-dev" {
		t.Fatalf("removed %v", f.removed)
	}
}

func TestAddFlowUsesPicker(t *testing.T) {
	m, f := setup(t)
	m = press(m, "a", "down", "enter", `C:\x\curl.exe`, "tab", "curl", "tab", "enter") // exit field → picker
	if m.mode != modeExits || m.picker.target != "" {
		t.Fatal("Enter on the exit field opens the picker for the form")
	}
	m = press(m, "germany", "enter", "enter")
	if m.mode != modeAdd || m.form.inputs[fExit].Value() != "de" {
		t.Fatalf("picker fills the form: %q", m.form.inputs[fExit].Value())
	}
	m = press(m, "ctrl+s")
	if len(f.added) != 1 || f.added[0].Name != "curl" || f.added[0].Exit != "de" {
		t.Fatalf("%+v", f.added)
	}
}

func TestAddPicksDetectedOrBrowsed(t *testing.T) {
	m, _ := setup(t)
	m = press(m, "a")
	if len(m.progs) != 2 || m.mode != modePick {
		t.Fatalf("detected programs load: %+v", m.progs)
	}
	m = press(m, "tele", "enter")
	if m.mode != modeAdd || m.form.inputs[fPath].Value() != `C:\t\Telegram.exe` || m.form.field != fExit {
		t.Fatalf("a detected program fills the path: %q", m.form.inputs[fPath].Value())
	}
	m = press(m, "esc", "a", "enter") // Browse…
	if m.mode != modeAdd || m.form.inputs[fPath].Value() != `C:\x\picked.exe` {
		t.Fatalf("browse fills the path: %q", m.form.inputs[fPath].Value())
	}
}

func TestBusyAndDisabled(t *testing.T) {
	m, f := setup(t)
	f.ov.Running = false
	m = step(m, overviewMsg(f.ov))
	m = press(m, "down", "v")
	if !strings.Contains(m.log[len(m.log)-1].Text, "start the engine") {
		t.Fatal("verify without engine explains what to do")
	}
	m.busy = "x"
	m = press(m, "s")
	if f.started != 0 {
		t.Fatal("busy blocks new actions")
	}
}

func TestVerifyShowsIPInInspector(t *testing.T) {
	m, f := setup(t)
	f.ov.Chosen = map[string]string{"firefox-dev": "de-fra-wg-socks5-001"}
	m = step(m, overviewMsg(f.ov))
	m = step(m, verifyMsg{rs: []app.Result{
		{App: "firefox-dev", Check: "Exit", Status: "ok", Detail: "185.213.155.190 — Frankfurt, Germany (de-fra-wg-socks5-001)"},
		{App: "discord", Check: "Program", Status: "fail", Detail: "2 connection(s) OUTSIDE the proxy"},
	}})
	m = press(m, "down")
	v := m.View()
	for _, want := range []string{"de-fra-wg-socks5-001", "185.213.155.190", "Germany · any server", "✓"} {
		if !strings.Contains(v, want) {
			t.Errorf("inspector lacks %q", want)
		}
	}
	m = press(m, "down")
	if !strings.Contains(m.View(), "OUTSIDE the proxy") {
		t.Error("problems of the selected program are shown")
	}
}

func fits(t *testing.T, name string, v string, w, h int) {
	t.Helper()
	lines := strings.Split(v, "\n")
	if len(lines) > h {
		t.Errorf("%s %dx%d: %d lines", name, w, h, len(lines))
	}
	for i, l := range lines {
		if lw := lipgloss.Width(l); lw > w {
			t.Errorf("%s %dx%d: line %d is %d wide: %q", name, w, h, i, lw, l)
		}
	}
}

func TestEveryScreenFits(t *testing.T) {
	for _, s := range [][2]int{{80, 24}, {110, 32}, {160, 45}} {
		m, _ := setup(t)
		m = step(m, tea.WindowSizeMsg{Width: s[0], Height: s[1]})
		screens := map[string]Model{
			"windows": m,
			"app":     press(m, "down"),
			"addrow":  press(m, "down", "down", "down"),
			"form":    press(m, "a"),
			"picker":  press(m, "down", "e"),
			"picker2": press(m, "down", "e", "enter"),
			"confirm": press(m, "down", "d"),
			"help":    press(m, "?"),
		}
		for name, sc := range screens {
			fits(t, name, sc.View(), s[0], s[1])
		}
		v := m.View()
		for _, want := range []string{"mullsocks", "Windows", "firefox-dev", "Add program", "Turn on", "Engine on", "? help"} {
			if !strings.Contains(v, want) {
				t.Errorf("%v: main screen lacks %q", s, want)
			}
		}
	}
}

func TestTooSmallAndEmpty(t *testing.T) {
	m, _ := setup(t)
	if !strings.Contains(step(m, tea.WindowSizeMsg{Width: 60, Height: 20}).View(), "too small") {
		t.Fatal("below minimum size shows a message")
	}
	e := New(&fake{})
	e = step(e, tea.WindowSizeMsg{Width: 100, Height: 30})
	e = step(e, overviewMsg(app.Overview{Mullvad: "connected"}))
	v := e.View()
	if !strings.Contains(v, "No programs yet") || !strings.Contains(v, "Engine off") {
		t.Fatalf("empty state:\n%s", v)
	}
}

func TestDanglingWindowsProxyIsLoud(t *testing.T) {
	m, f := setup(t)
	f.ov.System = app.SystemState{Enabled: true, Active: true, Dangling: true, Exit: "jp"}
	m = step(m, overviewMsg(f.ov))
	if v := m.View(); !strings.Contains(v, "✗ dead") || !strings.Contains(v, "no internet") {
		t.Fatal("a Windows proxy pointing at a stopped engine must be obvious")
	}
}

// click renders the frame, waits for the zone (the manager is async) and
// clicks its top-left cell.
func click(t *testing.T, m Model, id string) Model {
	t.Helper()
	m.View()
	time.Sleep(30 * time.Millisecond) // let the zone worker replace the previous frame's positions
	for i := 0; i < 100; i++ {
		if z := m.zones.Get(id); z != nil && !z.IsZero() {
			n, cmd := m.Update(tea.MouseMsg{X: z.StartX, Y: z.StartY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
			return drain(n.(Model), cmd)
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("zone %s never rendered", id)
	return m
}

func TestMouse(t *testing.T) {
	m, f := setup(t)
	m = click(t, m, rowZone(2)) // discord
	if a, _ := m.current(); a.Name != "discord" {
		t.Fatal("click selects a row")
	}
	m = click(t, m, ctlZone(2)) // Change exit button
	if m.mode != modeExits {
		t.Fatal("click on Change exit opens the picker")
	}
	m = click(t, m, pcZone(2)) // Japan (0 = relay, 1 = Germany)
	if c, _ := m.picker.selected(); c.Code != "jp" || m.picker.col != 1 {
		t.Fatalf("click on a country opens it: %+v", c)
	}
	m = click(t, m, prZone(0)) // any server in Japan
	if len(f.added) != 1 || f.added[0].Exit != "jp" {
		t.Fatalf("click on an option saves it: %+v", f.added)
	}
	m = click(t, m, "no")
	m = click(t, m, rowZone(0))
	m = click(t, m, ctlZone(1)) // Turn on
	if !f.ov.System.Enabled {
		t.Fatal("click on Turn on enables the Windows proxy")
	}
	n, _ := m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if n.(Model).sel != 1 {
		t.Fatal("wheel moves the selection")
	}
}

func TestGlobeFollowsSelection(t *testing.T) {
	m, f := setup(t)
	m = step(m, serversMsg{list: append(exits(), app.Choice{Value: "se-got-wg-socks5-004", Label: "Gothenburg, Sweden", Kind: config.ExitServer, Lat: 57.7, Lon: 11.97})})
	f.ov.Chosen = map[string]string{"firefox-dev": "de-fra-wg-socks5-002"}
	m = step(m, overviewMsg(f.ov))
	m = step(m, tea.WindowSizeMsg{Width: 150, Height: 40})
	if l, ok := m.locate(); !ok || l.server != "jp" || l.exact || l.place != "Tokyo, Japan" {
		t.Fatalf("windows: %+v", l)
	}
	m = step(m, tea.KeyMsg{Type: tea.KeyDown}) // firefox-dev, chosen server
	if l, _ := m.locate(); l.server != "de-fra-wg-socks5-002" || !l.exact {
		t.Fatalf("firefox: %+v", l)
	}
	m = step(m, tea.KeyMsg{Type: tea.KeyDown}) // discord, connected relay
	if l, _ := m.locate(); l.server != "se-got-wg-socks5-004" || l.lat != 57.7 {
		t.Fatalf("discord: %+v", l)
	}
	if v := m.View(); !strings.Contains(v, "Gothenburg, Sweden") || !strings.Contains(v, "●") {
		t.Fatal("globe caption missing")
	}
}

func TestCloseAllAndReopen(t *testing.T) {
	m, f := setup(t)
	m = press(m, "down", "x")
	if m.mode != modeConfirm || !m.confirm.OnNo {
		t.Fatal("Close all asks first, No highlighted")
	}
	m = press(m, "esc")
	m = step(m, doneMsg{op: "Open firefox-dev", err: errors.New("firefox-dev is already running; close it")})
	if m.mode != modeConfirm || !strings.Contains(m.confirm.Text, "Close all of it") {
		t.Fatal("a failed Open offers to close and reopen")
	}
	m = drain(m, m.confirm.Yes)
	if len(f.closed) != 1 || f.closed[0] != "firefox-dev" {
		t.Fatalf("closed %v", f.closed)
	}
}

func TestActivityIsPerProgram(t *testing.T) {
	m, _ := setup(t)
	m = step(m, doneMsg{op: "Open discord", lines: []string{"discord started (PID 1)"}})
	m = step(m, doneMsg{op: "Start engine", lines: []string{"Engine running"}})
	m = step(m, verifyMsg{name: "firefox-dev", rs: []app.Result{{App: "firefox-dev", Check: "DNS", Status: "fail", Detail: "boom"}}})
	if m.logRoute != "" {
		t.Fatal("route tag must not leak into later lines")
	}
	win := m.viewLog(20, 100)
	if !strings.Contains(win, "Engine running") || strings.Contains(win, "discord started") || strings.Contains(win, "boom") {
		t.Fatalf("Windows row shows general events only:\n%s", win)
	}
	m = press(m, "down") // firefox-dev
	if v := m.viewLog(20, 100); !strings.Contains(v, "DNS: boom") || strings.Contains(v, "discord") || strings.Contains(v, "Engine running") {
		t.Fatalf("firefox-dev log:\n%s", v)
	}
	m = press(m, "down") // discord
	if v := m.viewLog(20, 100); !strings.Contains(v, "discord started") || strings.Contains(v, "boom") {
		t.Fatalf("discord log:\n%s", v)
	}
}

func TestOrphanedWindowsProxyAsksOnOpen(t *testing.T) {
	f := &fake{ov: app.Overview{Mullvad: "connected", Listen: "127.0.0.1",
		System: app.SystemState{Enabled: true, Active: true, Dangling: true, Exit: "se"}}}
	m := New(f)
	m = step(m, tea.WindowSizeMsg{Width: 110, Height: 32})
	m = step(m, overviewMsg(f.ov))
	if m.mode != modeConfirm || m.confirm.No == nil {
		t.Fatal("an orphaned Windows proxy must be offered a fix on open")
	}
	if v := m.View(); !strings.Contains(v, "Start engine") || !strings.Contains(v, "Restore Windows settings") {
		t.Fatal("both fixes are named on the buttons")
	}
	m = press(m, "n")
	if f.restored != 1 {
		t.Fatal("the second button restores the Windows settings")
	}
	m = step(m, overviewMsg(f.ov)) // later refreshes do not ask again
	if m.mode == modeConfirm {
		t.Fatal("asked only once")
	}
	e := New(f)
	e = step(e, tea.WindowSizeMsg{Width: 110, Height: 32})
	e = step(e, overviewMsg(f.ov))
	e = press(e, "esc")
	if f.restored != 1 || f.started != 0 {
		t.Fatal("Esc changes nothing (stays fail-closed)")
	}
}
