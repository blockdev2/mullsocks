package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/blockdev2/mullsocks/internal/config"
	"github.com/blockdev2/mullsocks/internal/launcher"
	"github.com/blockdev2/mullsocks/internal/mullvad"
	"github.com/blockdev2/mullsocks/internal/probe"
	"github.com/blockdev2/mullsocks/internal/procnet"
	"github.com/blockdev2/mullsocks/internal/ui"
	"github.com/blockdev2/mullsocks/internal/winutil"
)

type AddFlags struct {
	Name, Exit, Method, Args string
	AllowUDP                 bool
}

// AppAdd registers (or updates) a program. An existing app keeps its port.
func AppAdd(path string, f AddFlags) error {
	c, err := config.Load(config.Path())
	if err != nil {
		return err
	}
	exe, err := launcher.Resolve(path)
	if err != nil && f.Method != config.MethodNone {
		return err
	}
	name := f.Name
	if name == "" {
		name = config.NameFromPath(path)
	}
	a, exists := c.App(name)
	if !exists {
		a = config.App{Name: name, Port: c.NextPort(), Exit: config.DefaultServer, Method: config.MethodAuto}
	}
	a.Path = path
	if f.Exit != "" {
		a.Exit = f.Exit
	}
	if f.Method != "" {
		a.Method = f.Method
	}
	if f.Args != "" {
		a.Args = strings.Fields(f.Args)
	}
	a.AllowUDP = f.AllowUDP
	if err := c.Upsert(a); err != nil {
		return err
	}
	if err := c.Save(config.Path()); err != nil {
		return err
	}
	method := a.Method
	if method == config.MethodAuto && exe != "" {
		method = "auto → " + launcher.Detect(exe)
	}
	ui.OK("%s: %s:%d → %s (method %s)", a.Name, c.Listen, a.Port, config.ShortExit(a.Exit), method)
	if _, on := running(); on {
		ui.Warn("Run 'mullsocks restart' so the engine picks up the new configuration.")
	}
	return nil
}

func AppRemove(name string) error {
	c, err := config.Load(config.Path())
	if err != nil {
		return err
	}
	if !c.Remove(name) {
		return fmt.Errorf("program %q does not exist", name)
	}
	if err := c.Save(config.Path()); err != nil {
		return err
	}
	ui.OK("%s removed", name)
	return nil
}

func AppList(asJSON bool) error {
	c, err := config.Load(config.Path())
	if err != nil {
		return err
	}
	if asJSON {
		b, _ := json.MarshalIndent(c.Apps, "", "  ")
		ui.Plain("%s", b)
		return nil
	}
	if len(c.Apps) == 0 {
		ui.Info("No programs yet. E.g.: mullsocks app add \"C:\\...\\firefox.exe\" --exit de-fra-wg-socks5-001")
		return nil
	}
	ui.Title("Programs")
	for _, a := range c.Apps {
		extra := ""
		if a.AllowUDP {
			extra = "  [UDP allowed]"
		}
		ui.KV(a.Name, fmt.Sprintf("%s:%d → %-24s %-8s %s%s", c.Listen, a.Port, config.ShortExit(a.Exit), a.Method, a.Path, extra))
	}
	return nil
}

// CloseAll ends every running copy of a program (all windows, tray icon and
// helper processes started from the same executable), so it can be opened
// again through its proxy.
func CloseAll(name string) error {
	c, err := config.Load(config.Path())
	if err != nil {
		return err
	}
	a, ok := c.App(name)
	if !ok {
		return fmt.Errorf("program %q does not exist (see 'mullsocks app list')", name)
	}
	exe, err := launcher.Resolve(a.Path)
	if err != nil {
		return err
	}
	snap, err := procnet.Take()
	if err != nil {
		return err
	}
	n := 0
	for _, p := range snap.Procs {
		if strings.EqualFold(p.Path, exe) && winutil.Kill(p.PID) == nil {
			n++
		}
	}
	if n == 0 {
		ui.OK("%s was not running", a.Name)
	} else {
		ui.OK("closed %s (%d process(es))", a.Name, n)
	}
	return nil
}

func Launch(name string, dryRun, force, noVerify bool) error {
	c, err := config.Load(config.Path())
	if err != nil {
		return err
	}
	a, ok := c.App(name)
	if !ok {
		return fmt.Errorf("program %q does not exist (see 'mullsocks app list')", name)
	}
	exe, err := launcher.Resolve(a.Path)
	if err != nil {
		return err
	}
	p, err := launcher.Build(c, a, exe)
	if err != nil {
		return err
	}
	ui.Title("Launch " + a.Name)
	ui.KV("Executable", p.Exe)
	ui.KV("Method", p.Method)
	ui.KV("Proxy", fmt.Sprintf("%s:%d → %s", c.Listen, a.Port, config.ShortExit(a.Exit)))
	if len(p.Args) > 0 {
		ui.KV("Arguments", strings.Join(p.Args, " "))
	}
	for _, n := range p.Notes {
		ui.Info("%s", ui.Dim("• "+n))
	}
	if dryRun {
		if p.Prefs != "" {
			ui.Title("user.js")
			ui.Plain("%s", p.Prefs)
		}
		return nil
	}
	// A program already open would just receive a "new window" message and
	// keep its old, unproxied settings: refuse instead of pretending.
	if snap, err := procnet.Take(); err == nil && len(snap.PIDs(exe, p.Profile)) > 0 && !force {
		return fmt.Errorf("%s is already running; close it (including from the tray) so the proxy can be applied, or use --force", a.Name)
	}
	if err := ensureRunning(); err != nil {
		return err
	}
	pid, err := launcher.Start(p)
	if err != nil {
		return err
	}
	ui.OK("%s started (PID %d)", a.Name, pid)
	if noVerify {
		return nil
	}
	ui.Info("%s", ui.Dim("Waiting for traffic to check that the proxy was applied..."))
	exe2 := exe
	for i := 0; i < 30; i++ { // up to ~30s for the app to open connections
		time.Sleep(time.Second)
		snap, err := procnet.Take()
		if err != nil {
			break
		}
		r := procnet.Classify(snap, snap.PIDs(exe2, p.Profile), c.Listen, a.Port, ports(c))
		if r.ViaProxy+r.Direct > 0 && i >= 4 {
			break
		}
	}
	return Verify(name, false, false)
}

func ports(c config.Config) map[int]bool {
	m := map[int]bool{}
	for _, a := range c.Routes() {
		m[a.Port] = true
	}
	return m
}

// Result is one line of a verification.
type Result struct {
	App    string `json:"app"`
	Check  string `json:"check"`
	Status string `json:"status"` // ok | warn | fail
	Detail string `json:"detail"`
}

// expectedHost is the exit hostname am.i.mullvad.net should report. chosen is
// the server picked at start (needed for country/city exits).
func expectedHost(exit, chosen string, st mullvad.Status) string {
	if strings.Contains(chosen, "-wg-socks5-") {
		return chosen
	}
	h, _, _ := config.SplitServer(exit)
	if strings.HasSuffix(h, config.RelayDomain) {
		return strings.TrimSuffix(h, config.RelayDomain)
	}
	// 10.64.0.1 is the SOCKS server of the relay we are connected to.
	return strings.Replace(st.Details.Location.Hostname, "-wg-", "-wg-socks5-", 1)
}

// Verify proves, per app, the exit, DNS, and that the program's sockets really
// go through its proxy. It returns an error if any check fails.
func Verify(only string, details, asJSON bool) error {
	rs, err := VerifyResults(only, details)
	if err != nil {
		return err
	}
	return report(rs, asJSON)
}

// VerifyResults runs every check and returns the results without printing.
func VerifyResults(only string, details bool) ([]Result, error) {
	c, err := config.Load(config.Path())
	if err != nil {
		return nil, err
	}
	var rs []Result
	add := func(app, check, status, f string, a ...any) {
		rs = append(rs, Result{app, check, status, fmt.Sprintf(f, a...)})
	}
	st, err := mullvad.GetStatus()
	switch {
	case err != nil:
		add("-", "Mullvad", "fail", "%v", err)
	case !st.Connected():
		add("-", "Mullvad", "fail", "not connected (%s)", st.State)
	default:
		add("-", "Mullvad", "ok", "connected to %s", st.Details.Location.Hostname)
	}
	s, on := running()
	if !on {
		add("-", "Engine", "fail", "stopped (run 'mullsocks start')")
	} else if s.Hash != configHash() {
		add("-", "Engine", "warn", "config changed since start (run 'mullsocks restart')")
	} else {
		add("-", "Engine", "ok", "running (PID %d)", s.PID)
	}
	if sys := GetSystemState(); sys.Dangling {
		add(config.SystemName, "Windows", "fail", "Windows proxy points at a stopped engine: apps following it have no internet (run start or restore)")
	} else if c.SystemProxy.Enabled && on && (only == "" || only == config.SystemName) {
		if sys.Active {
			add(config.SystemName, "Windows", "ok", "Windows proxy points at %s", sys.Addr)
		} else {
			add(config.SystemName, "Windows", "fail", "enabled, but Windows does not point at %s (another program changed it? run restart)", sys.Addr)
		}
	}
	snap, snapErr := procnet.Take()
	chosen := readChosen()
	found := false
	for _, a := range c.Routes() {
		if only != "" && a.Name != only {
			continue
		}
		found = true
		addr := net.JoinHostPort(c.Listen, fmt.Sprint(a.Port))
		if !on {
			continue
		}
		// 1) exit through this app's port
		if e, err := probe.ExitVia(addr, 12*time.Second); err != nil {
			add(a.Name, "Exit", "fail", "no connection through port %d: %v", a.Port, err)
		} else if want := expectedHost(a.Exit, chosen[a.Name], st); !e.Mullvad || !strings.Contains(e.Type, "SOCKS") {
			add(a.Name, "Exit", "fail", "%s is not a Mullvad SOCKS exit (%q)", e.IP, e.Type)
		} else if e.Hostname != want {
			add(a.Name, "Exit", "fail", "exited via %s, expected %s", e.Hostname, want)
		} else {
			add(a.Name, "Exit", "ok", "%s — %s, %s (%s)", e.IP, e.City, e.Country, e.Hostname)
		}
		// 2) DNS through this port
		if res, err := probe.DNSLeakVia(addr, 12*time.Second); err != nil {
			add(a.Name, "DNS", "fail", "%v", err)
		} else {
			var bad []string
			for _, r := range res {
				if !r.MullvadDNS && !r.Quad9 { // Mullvad's relays forward to Quad9 since 2025
					bad = append(bad, r.IP)
				}
			}
			switch {
			case len(res) == 0:
				add(a.Name, "DNS", "warn", "no resolver observed")
			case len(bad) > 0:
				add(a.Name, "DNS", "fail", "resolvers outside Mullvad: %s", strings.Join(bad, ", "))
			default:
				add(a.Name, "DNS", "ok", "resolved at the exit server (Mullvad DNS)")
			}
		}
		// 3) does the real program use it?
		if a.Method == config.MethodNone || snapErr != nil {
			continue
		}
		exe, err := launcher.Resolve(a.Path)
		if err != nil {
			add(a.Name, "Program", "warn", "%v", err)
			continue
		}
		marker := ""
		if pl, err := launcher.Build(c, a, exe); err == nil {
			marker = pl.Profile // only our instance when it has a dedicated profile
		}
		pids := snap.PIDs(exe, marker)
		if len(pids) == 0 {
			add(a.Name, "Program", "warn", "not running (use 'mullsocks launch %s')", a.Name)
			continue
		}
		r := procnet.Classify(snap, pids, c.Listen, a.Port, ports(c))
		// Connections to the Windows proxy's port still exit through Mullvad,
		// just with the Windows exit: Electron apps' updaters and helpers
		// follow the system proxy. Count them apart from real cross-wiring.
		viaWindows := 0
		if r.WrongPort > 0 && c.SystemProxy.Enabled {
			other := ports(c)
			delete(other, c.SystemProxy.Port)
			viaWindows = r.WrongPort - procnet.Classify(snap, pids, c.Listen, a.Port, other).WrongPort
			r.WrongPort -= viaWindows
		}
		switch {
		case r.Direct > 0:
			d := ""
			if details {
				d = " → " + strings.Join(r.DirectTo, ", ")
			}
			add(a.Name, "Program", "fail", "%d connection(s) OUTSIDE the proxy (plain VPN), %d through it%s", r.Direct, r.ViaProxy, d)
		case r.WrongPort > 0:
			add(a.Name, "Program", "fail", "%d connection(s) on another program's port", r.WrongPort)
		case r.ViaProxy == 0:
			add(a.Name, "Program", "warn", "%d process(es), no connections right now", r.Processes)
		default:
			add(a.Name, "Program", "ok", "%d process(es), %d connection(s), all through the proxy", r.Processes, r.ViaProxy)
		}
		if viaWindows > 0 {
			add(a.Name, "Windows proxy", "warn", "%d connection(s) used the Windows proxy instead (exit %s), still through Mullvad", viaWindows, config.ShortExit(c.SystemProxy.Exit))
		}
		if r.UDPOpen > 0 && !a.AllowUDP {
			add(a.Name, "UDP", "warn", "%d UDP socket(s) outside loopback (local discovery/mDNS or WebRTC); UDP does not use the proxy", r.UDPOpen)
		}
	}
	if only != "" && !found {
		return nil, fmt.Errorf("program %q does not exist", only)
	}
	return rs, nil
}

func report(rs []Result, asJSON bool) error {
	fails := 0
	for _, r := range rs {
		if r.Status == "fail" {
			fails++
		}
	}
	if asJSON {
		b, _ := json.MarshalIndent(rs, "", "  ")
		ui.Plain("%s", b)
	} else {
		ui.Title("Verification")
		for _, r := range rs {
			line := fmt.Sprintf("%-10s %-9s %s", r.App, r.Check, r.Detail)
			switch r.Status {
			case "ok":
				ui.OK("%s", line)
			case "warn":
				ui.Warn("%s", line)
			default:
				ui.Fail("%s", line)
			}
		}
	}
	if fails > 0 {
		return fmt.Errorf("%d check(s) failed", fails)
	}
	return nil
}

func Status(asJSON bool) error {
	c, _ := config.Load(config.Path())
	s, on := running()
	st, merr := mullvad.GetStatus()
	if asJSON {
		b, _ := json.MarshalIndent(map[string]any{"running": on, "state": s, "mullvad": st.State, "apps": c.Apps}, "", "  ")
		ui.Plain("%s", b)
		return nil
	}
	ui.Title("Status")
	if on {
		ui.OK("Engine running (PID %d, since %s)", s.PID, s.Started.Format("15:04:05"))
		if s.Hash != configHash() {
			ui.Warn("Config changed since start: run 'mullsocks restart'")
		}
	} else {
		ui.Info("Engine stopped.")
	}
	if merr != nil {
		ui.Fail("Mullvad: %v", merr)
	} else if st.Connected() {
		ui.KV("Mullvad", "connected — "+st.Details.Location.Hostname)
	} else {
		ui.Warn("Mullvad: %s (proxied programs are blocked)", st.State)
	}
	return AppList(false)
}

func Servers(filter string) error {
	list, err := mullvad.SocksServers()
	if err != nil {
		return err
	}
	n := 0
	for _, s := range list {
		if filter == "" || strings.Contains(s, filter) {
			ui.Plain("%s", s)
			n++
		}
	}
	ui.Info("%s", ui.Dim(fmt.Sprintf("%d server(s). Use: mullsocks app add <exe> --exit <name>", n)))
	return nil
}

func ConfigCmd(args []string) error {
	c, err := config.Load(config.Path())
	if err != nil {
		return err
	}
	if len(args) == 0 || args[0] == "show" {
		b, _ := json.MarshalIndent(c, "", "  ")
		ui.Plain("%s", b)
		ui.Info("%s", ui.Dim(config.Path()))
		return nil
	}
	switch args[0] {
	case "path":
		ui.Plain("%s", config.Path())
		return nil
	case "set":
		if len(args) != 3 {
			return errors.New("usage: config set <key> <value>  (listen, vpn_interface, log_level)")
		}
		if err := c.Set(args[1], args[2]); err != nil {
			return err
		}
		if err := c.Save(config.Path()); err != nil {
			return err
		}
		ui.OK("%s = %s", args[1], args[2])
		return nil
	}
	return fmt.Errorf("unknown subcommand %q (show, set, path)", args[0])
}
