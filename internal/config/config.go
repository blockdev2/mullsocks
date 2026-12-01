// Package config holds the user-editable settings and their validation.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	DefaultServer = "10.64.0.1:1080"
	DefaultPort   = 1080
	RelayDomain   = ".relays.mullvad.net"
	FirstAppPort  = 2081
)

// Launch methods: how a program is told to use its proxy.
const (
	MethodAuto     = "auto"     // detect from the executable
	MethodFirefox  = "firefox"  // dedicated profile with proxy prefs
	MethodChromium = "chromium" // Chrome/Edge/Electron command-line flags
	MethodEnv      = "env"      // ALL_PROXY/HTTP(S)_PROXY environment
	MethodNone     = "none"     // only the port (configure the app yourself, e.g. Docker)
	MethodJava     = "java"     // JAVA_TOOL_OPTIONS socksProxyHost/Port
)

var Methods = []string{MethodAuto, MethodFirefox, MethodChromium, MethodJava, MethodEnv, MethodNone}

// App is one program bound to one local port and one exit.
type App struct {
	Name   string   `json:"name"`
	Path   string   `json:"path"`   // may contain one '*' (e.g. Discord\app-*\Discord.exe)
	Exit   string   `json:"exit"`   // SOCKS5 server: IP, hostname or short relay name
	Port   int      `json:"port"`   // local proxy port on Listen
	Method string   `json:"method"` // see Methods
	Args   []string `json:"args,omitempty"`
	// AllowUDP keeps WebRTC/QUIC UDP usable (e.g. Discord voice). That UDP goes
	// outside the proxy (over the plain Mullvad VPN), so it is off by default.
	AllowUDP bool `json:"allow_udp,omitempty"`
}

type Config struct {
	// Listen is the loopback address the per-app proxies bind to.
	Listen string `json:"listen"`
	// VPNInterface is the Mullvad adapter every proxy connection is pinned to.
	VPNInterface string `json:"vpn_interface"`
	// LogLevel is "quiet" (no destinations ever logged) or "debug" (logs destinations).
	LogLevel string `json:"log_level"`
	Apps     []App  `json:"apps"`
	// SystemProxy points the Windows proxy setting at its own local port, so
	// every program that follows the system proxy uses this exit.
	SystemProxy SystemProxy `json:"system_proxy"`
}

type SystemProxy struct {
	Enabled bool   `json:"enabled"`
	Exit    string `json:"exit"`
	Port    int    `json:"port"`
}

// SystemName is the reserved route name of the Windows proxy.
const SystemName = "system"

func Default() Config {
	return Config{Listen: "127.0.0.1", VPNInterface: "Mullvad", LogLevel: "quiet", Apps: []App{},
		SystemProxy: SystemProxy{Exit: DefaultServer, Port: 2080}}
}

// Routes are all local proxies the engine serves: each app, plus the
// Windows proxy when enabled (as a pseudo-app named "system").
func (c Config) Routes() []App {
	r := append([]App{}, c.Apps...)
	if c.SystemProxy.Enabled {
		r = append(r, App{Name: SystemName, Exit: c.SystemProxy.Exit, Port: c.SystemProxy.Port, Method: MethodNone})
	}
	return r
}

// Dir is where config, state and logs live.
func Dir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "mullsocks")
}

func Path() string { return filepath.Join(Dir(), "config.json") }

// Load reads the config at path; a missing file yields defaults.
func Load(path string) (Config, error) {
	c := Default()
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	return c, c.Validate()
}

func (c Config) Save(path string) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(path, append(b, '\n'), 0o600)
}

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// Exit kinds: a whole country ("de"), a city ("de-fra"), or one server.
const (
	ExitCountry = "country"
	ExitCity    = "city"
	ExitServer  = "server"
)

var (
	countryRe = regexp.MustCompile(`^[a-z]{2}$`)
	cityRe    = regexp.MustCompile(`^[a-z]{2}-[a-z]{3}$`)
)

// ExitKind classifies an exit spec; country/city exits pick a server at start.
func ExitKind(exit string) string {
	e := strings.ToLower(strings.TrimSpace(exit))
	switch {
	case countryRe.MatchString(e):
		return ExitCountry
	case cityRe.MatchString(e):
		return ExitCity
	}
	return ExitServer
}

func (c Config) Validate() error {
	ip, err := netip.ParseAddr(c.Listen)
	if err != nil || !ip.IsLoopback() {
		// Non-loopback would expose unauthenticated proxies to the network.
		return fmt.Errorf("listen: %q must be a loopback address (127.0.0.1)", c.Listen)
	}
	if c.VPNInterface == "" {
		return errors.New("vpn_interface must not be empty")
	}
	if c.LogLevel != "quiet" && c.LogLevel != "debug" {
		return fmt.Errorf("log_level: %q must be quiet or debug", c.LogLevel)
	}
	sp := c.SystemProxy
	if sp.Port < 1024 || sp.Port > 65535 {
		return fmt.Errorf("system_proxy: invalid port %d", sp.Port)
	}
	if _, _, err := SplitServer(sp.Exit); err != nil {
		return fmt.Errorf("system_proxy: %w", err)
	}
	// The system port is reserved even while disabled, so turning it on never clashes.
	names, ports := map[string]bool{SystemName: true}, map[int]bool{sp.Port: true}
	for _, a := range c.Apps {
		if a.Name == SystemName {
			return fmt.Errorf("app name %q is reserved for the Windows proxy", a.Name)
		}
		if !nameRe.MatchString(a.Name) {
			return fmt.Errorf("app %q: name must be lowercase [a-z0-9_-], up to 32 characters", a.Name)
		}
		if names[a.Name] {
			return fmt.Errorf("app %q is duplicated", a.Name)
		}
		names[a.Name] = true
		if a.Port < 1024 || a.Port > 65535 {
			return fmt.Errorf("app %q: invalid port %d", a.Name, a.Port)
		}
		if ports[a.Port] {
			return fmt.Errorf("app %q: port %d already in use", a.Name, a.Port)
		}
		ports[a.Port] = true
		if _, _, err := SplitServer(a.Exit); err != nil {
			return fmt.Errorf("app %q: %w", a.Name, err)
		}
		if !contains(Methods, a.Method) {
			return fmt.Errorf("app %q: method %q (valid: %s)", a.Name, a.Method, strings.Join(Methods, ", "))
		}
		if a.Method != MethodNone && a.Path == "" {
			return fmt.Errorf("app %q: empty path", a.Name)
		}
		if strings.Count(a.Path, "*") > 1 {
			return fmt.Errorf("app %q: only one '*' is allowed in the path", a.Name)
		}
	}
	return nil
}

func contains(v []string, s string) bool {
	for _, x := range v {
		if x == s {
			return true
		}
	}
	return false
}

// App returns the app called name.
func (c Config) App(name string) (App, bool) {
	for _, a := range c.Apps {
		if a.Name == name {
			return a, true
		}
	}
	return App{}, false
}

// NextPort is the lowest free port from FirstAppPort.
func (c Config) NextPort() int {
	used := map[int]bool{c.SystemProxy.Port: true}
	for _, a := range c.Apps {
		used[a.Port] = true
	}
	p := FirstAppPort
	for used[p] {
		p++
	}
	return p
}

// Upsert adds a or replaces the app with the same name, validating the result.
func (c *Config) Upsert(a App) error {
	n := *c
	n.Apps = append([]App{}, c.Apps...)
	replaced := false
	for i := range n.Apps {
		if n.Apps[i].Name == a.Name {
			n.Apps[i], replaced = a, true
		}
	}
	if !replaced {
		n.Apps = append(n.Apps, a)
	}
	sort.Slice(n.Apps, func(i, j int) bool { return n.Apps[i].Port < n.Apps[j].Port })
	if err := n.Validate(); err != nil {
		return err
	}
	*c = n
	return nil
}

func (c *Config) Remove(name string) bool {
	for i, a := range c.Apps {
		if a.Name == name {
			c.Apps = append(c.Apps[:i], c.Apps[i+1:]...)
			return true
		}
	}
	return false
}

var nonName = regexp.MustCompile(`[^a-z0-9_-]+`)

// NameFromPath derives "firefox" from "C:\...\firefox.exe".
func NameFromPath(p string) string {
	n := strings.ToLower(strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)))
	return strings.Trim(nonName.ReplaceAllString(n, "-"), "-")
}

// SplitServer normalises a server spec into host and port.
// "de-fra-wg-socks5-001" -> "de-fra-wg-socks5-001.relays.mullvad.net", 1080.
func SplitServer(s string) (string, int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", 0, errors.New("empty exit server")
	}
	host, port := s, DefaultPort
	if h, p, err := net.SplitHostPort(s); err == nil {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return "", 0, fmt.Errorf("invalid port %q", p)
		}
		host, port = h, n
	}
	if _, err := netip.ParseAddr(host); err != nil && !strings.Contains(host, ".") {
		host += RelayDomain
	}
	return strings.ToLower(host), port, nil
}

// ShortExit strips the relay domain for display.
func ShortExit(s string) string {
	switch ExitKind(s) {
	case ExitCountry:
		return strings.ToLower(s) + " (country)"
	case ExitCity:
		return strings.ToLower(s) + " (city)"
	}
	h, p, err := SplitServer(s)
	if err != nil {
		return s
	}
	h = strings.TrimSuffix(h, RelayDomain)
	if p != DefaultPort {
		return net.JoinHostPort(h, strconv.Itoa(p))
	}
	return h
}

// Set changes one global key from its string form.
func (c *Config) Set(key, value string) error {
	n := *c
	switch key {
	case "listen":
		n.Listen = value
	case "vpn_interface":
		n.VPNInterface = value
	case "log_level":
		n.LogLevel = value
	default:
		return fmt.Errorf("unknown key %q (valid: listen, vpn_interface, log_level; programs via 'app')", key)
	}
	if err := n.Validate(); err != nil {
		return err
	}
	*c = n
	return nil
}
