// Package app implements the CLI commands on top of the other packages.
package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/blockdev2/mullsocks/internal/config"
	"github.com/blockdev2/mullsocks/internal/engine"
	"github.com/blockdev2/mullsocks/internal/mullvad"
	"github.com/blockdev2/mullsocks/internal/probe"
	"github.com/blockdev2/mullsocks/internal/ui"
	"github.com/blockdev2/mullsocks/internal/winutil"
)

func file(name string) string { return filepath.Join(config.Dir(), name) }

var (
	statePath  = func() string { return file("state.json") }
	enginePath = func() string { return file("engine.json") }
	logPath    = func() string { return file("mullsocks.log") }
)

// State is written by the engine process; it never contains traffic data.
type State struct {
	PID     int       `json:"pid"`
	Started time.Time `json:"started"`
	Ready   bool      `json:"ready"`
	Hash    string    `json:"hash"` // of config.json at start: detects later changes
	Error   string    `json:"error,omitempty"`
}

func readState() (State, bool) {
	var s State
	b, err := os.ReadFile(statePath())
	if err != nil {
		return s, false
	}
	return s, json.Unmarshal(b, &s) == nil
}

func writeState(s State) error {
	b, _ := json.MarshalIndent(s, "", "  ")
	tmp := statePath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, statePath())
}

func running() (State, bool) {
	s, ok := readState()
	return s, ok && s.Ready && winutil.Alive(s.PID)
}

func hash(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:8]) }

// prepare checks Mullvad, resolves and probes every exit, and builds the engine config.
func prepare(c config.Config) ([]byte, map[string]engine.Exit, error) {
	st, err := mullvad.GetStatus()
	if err != nil {
		return nil, nil, fmt.Errorf("could not query Mullvad: %w", err)
	}
	if !st.Connected() {
		return nil, nil, fmt.Errorf("Mullvad VPN is not connected (%s)", st.State)
	}
	exits := map[string]engine.Exit{}
	var relays []mullvad.Relay // loaded only if some app uses a country/city exit
	for _, a := range c.Routes() {
		var cands []string
		if config.ExitKind(a.Exit) == config.ExitServer {
			cands = []string{a.Exit}
		} else {
			if relays == nil {
				if relays, err = mullvad.Relays(); err != nil {
					return nil, nil, err
				}
			}
			if cands = Candidates(a.Exit, a.Name, relays); len(cands) == 0 {
				return nil, nil, fmt.Errorf("exit %s: no Mullvad server there (see 'mullsocks countries')", config.ShortExit(a.Exit))
			}
		}
		e, err := firstWorking(cands)
		if err != nil {
			return nil, nil, fmt.Errorf("app %s, exit %s: %w", a.Name, config.ShortExit(a.Exit), err)
		}
		exits[a.Name] = e
	}
	raw, err := engine.Build(c, exits)
	if err != nil {
		return nil, nil, err
	}
	if err := engine.Check(raw); err != nil {
		return nil, nil, fmt.Errorf("configuration rejected by the engine: %w", err)
	}
	return raw, exits, nil
}

// maxTries bounds how many servers of a country are probed at start.
const maxTries = 6

// Candidates orders the SOCKS servers of a country ("de") or city ("de-fra").
// The list is rotated by the app name, so two apps in one country usually get
// different servers (different IPs), and the same app keeps the same one.
func Candidates(exit, app string, relays []mullvad.Relay) []string {
	exit = strings.ToLower(strings.TrimSpace(exit))
	var match []string
	for _, r := range relays {
		if r.Country == exit || r.Country+"-"+r.City == exit {
			match = append(match, r.Socks)
		}
	}
	if len(match) == 0 {
		return nil
	}
	h := fnv.New32a()
	h.Write([]byte(app))
	k := int(h.Sum32() % uint32(len(match)))
	return append(match[k:], match[:k]...)
}

// firstWorking resolves and probes candidates until one accepts SOCKS5.
func firstWorking(cands []string) (engine.Exit, error) {
	var last error
	for i, c := range cands {
		if i == maxTries {
			break
		}
		host, port, err := config.SplitServer(c)
		if err != nil {
			return engine.Exit{}, err
		}
		ip, err := resolve4(host)
		if err != nil {
			last = fmt.Errorf("%s: %w", config.ShortExit(c), err)
			continue
		}
		addr := net.JoinHostPort(ip.String(), fmt.Sprint(port))
		if err := probe.Socks5Greet(addr, 4*time.Second); err != nil {
			last = fmt.Errorf("%s (%s) is not responding: %w", config.ShortExit(c), addr, err)
			continue
		}
		return engine.Exit{Host: config.ShortExit(c), IP: ip, Port: port}, nil
	}
	return engine.Exit{}, last
}

// chosenPath maps app name → server picked at start (for status and verify).
var chosenPath = func() string { return file("exits.json") }

func readChosen() map[string]string {
	m := map[string]string{}
	if b, err := os.ReadFile(chosenPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func resolve4(host string) (netip.Addr, error) {
	if a, err := netip.ParseAddr(host); err == nil {
		if !a.Is4() {
			return a, errors.New("must be IPv4")
		}
		return a, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("does not resolve")
	}
	return ips[0].Unmap(), nil
}

// Start launches the engine in the background (no admin needed).
func Start(dryRun bool) error {
	c, err := config.Load(config.Path())
	if err != nil {
		return err
	}
	if s, ok := running(); ok {
		return fmt.Errorf("already running (PID %d); use 'restart' to apply changes", s.PID)
	}
	raw, exits, err := prepare(c)
	if err != nil {
		return err
	}
	ui.Title("Per-program proxies")
	for _, a := range c.Routes() {
		e := exits[a.Name]
		via := e.Host
		if config.ExitKind(a.Exit) != config.ExitServer {
			via = config.ShortExit(a.Exit) + " → " + e.Host
		}
		ui.KV(a.Name, fmt.Sprintf("%s:%d  →  %s (%s)", c.Listen, a.Port, via, e.IP))
	}
	if c.SystemProxy.Enabled {
		ui.Info("%s", ui.Dim("Local ports on "+c.Listen+", and the Windows proxy setting (restored on stop)."))
	} else {
		ui.Info("%s", ui.Dim("No system network changes: only local ports on "+c.Listen+"."))
	}
	if dryRun {
		ui.Title("Engine configuration (sing-box)")
		ui.Plain("%s", raw)
		return nil
	}
	if err := os.MkdirAll(config.Dir(), 0o700); err != nil {
		return err
	}
	chosen := map[string]string{}
	for name, e := range exits {
		chosen[name] = e.Host
	}
	if b, _ := json.Marshal(chosen); os.WriteFile(chosenPath(), b, 0o600) != nil {
		return fmt.Errorf("write %s", chosenPath())
	}
	if err := os.WriteFile(enginePath(), raw, 0o600); err != nil {
		return err
	}
	_ = os.Remove(statePath())
	pid, err := winutil.SpawnDetached([]string{"run"}, logPath())
	if err != nil {
		return err
	}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
		s, ok := readState()
		if ok && s.PID == pid && s.Ready {
			ui.OK("Engine running (PID %d)", pid)
			return applySystem(c) // only once the port it points to is live
		}
		if ok && s.Error != "" {
			return fmt.Errorf("engine failed: %s", s.Error)
		}
		if !winutil.Alive(pid) {
			return fmt.Errorf("engine exited; see %s", logPath())
		}
	}
	return fmt.Errorf("timed out waiting for the engine (log: %s)", logPath())
}

func Stop() error {
	// Hand the Windows proxy back first, so programs that follow it are never
	// left pointing at a port that is about to close.
	if err := releaseSystem(); err != nil {
		return err
	}
	s, ok := readState()
	if !ok || !winutil.Alive(s.PID) {
		ui.Info("Not running.")
		_ = os.Remove(statePath())
		return nil
	}
	if err := winutil.SignalStop(); err != nil || !winutil.WaitExit(s.PID, 10*time.Second) {
		_ = winutil.Kill(s.PID)
		winutil.WaitExit(s.PID, 5*time.Second)
	}
	_ = os.Remove(statePath())
	ui.OK("Engine stopped: configured programs have no connectivity until the next start (fail-closed)")
	return nil
}

func Restart() error {
	if err := Stop(); err != nil {
		return err
	}
	return Start(false)
}

// configHash identifies the config.json the engine was started with.
func configHash() string {
	b, _ := os.ReadFile(config.Path())
	return hash(b)
}

// ensureRunning starts the engine if needed and refuses a stale one.
func ensureRunning() error {
	s, ok := running()
	if !ok {
		return Start(false)
	}
	if s.Hash != configHash() {
		return errors.New("the configuration changed since start; run 'mullsocks restart'")
	}
	return nil
}

// Daemon is the hidden `run` command that owns the listeners.
func Daemon() error {
	raw, err := os.ReadFile(enginePath())
	if err != nil {
		return err
	}
	s := State{PID: os.Getpid(), Started: time.Now(), Hash: configHash()}
	_ = writeState(s)
	logf("engine starting (pid %d)", s.PID)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ev, err := winutil.StopEvent()
	if err != nil {
		return err
	}
	go func() { winutil.WaitEvent(ev); logf("stop requested"); cancel() }()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	go func() { <-sig; cancel() }()
	go watchMullvad(ctx)
	err = engine.Run(ctx, raw, func() {
		s.Ready = true
		_ = writeState(s)
		logf("engine up")
	})
	if err != nil {
		s.Error = err.Error()
		_ = writeState(s)
		logf("engine error: %v", err)
		return err
	}
	logf("engine stopped")
	return nil
}

func watchMullvad(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	last := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if st, err := mullvad.GetStatus(); err == nil && st.State != last {
			if st.State != "connected" {
				logf("mullvad: %s — proxied apps are blocked until it reconnects (fail-closed)", st.State)
			} else if last != "" {
				logf("mullvad: connected again")
			}
			last = st.State
		}
	}
}

func logf(f string, a ...any) {
	fmt.Fprintf(os.Stderr, "%s %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(f, a...))
}
