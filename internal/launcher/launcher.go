// Package launcher starts a program configured to use its local proxy.
// Everything that decides *what* to run is pure and unit-tested; only Start
// touches the system.
package launcher

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/blockdev2/mullsocks/internal/config"
)

// Resolve expands a single '*' in path to the newest matching entry
// (e.g. Discord\app-*\Discord.exe after an update).
func Resolve(path string) (string, error) {
	path = expand(path)
	if !strings.Contains(path, "*") {
		if _, err := os.Stat(path); err != nil {
			return "", fmt.Errorf("program not found: %s", path)
		}
		return path, nil
	}
	m, _ := filepath.Glob(path)
	if len(m) == 0 {
		return "", fmt.Errorf("no file matches %s", path)
	}
	return newest(m), nil
}

var winVar = regexp.MustCompile(`%([A-Za-z0-9_()]+)%`)

// expand handles both %VAR% (Windows) and $VAR.
func expand(p string) string {
	p = winVar.ReplaceAllStringFunc(p, func(m string) string {
		if v, ok := os.LookupEnv(m[1 : len(m)-1]); ok {
			return v
		}
		return m
	})
	return os.ExpandEnv(p)
}

// newest orders by version-aware name (app-1.0.10 > app-1.0.9).
func newest(m []string) string {
	sort.Slice(m, func(i, j int) bool { return versionLess(m[i], m[j]) })
	return m[len(m)-1]
}

var chunk = regexp.MustCompile(`\d+|\D+`)

// versionLess is a natural sort: numeric runs compare as numbers.
func versionLess(a, b string) bool {
	pa, pb := chunk.FindAllString(a, -1), chunk.FindAllString(b, -1)
	for i := 0; i < len(pa) && i < len(pb); i++ {
		if pa[i] == pb[i] {
			continue
		}
		na, ea := strconv.Atoi(pa[i])
		nb, eb := strconv.Atoi(pb[i])
		if ea == nil && eb == nil {
			return na < nb
		}
		return pa[i] < pb[i]
	}
	return len(pa) < len(pb)
}

// Detect picks a method from the executable.
func Detect(exe string) string {
	base := strings.ToLower(filepath.Base(exe))
	if base == "firefox.exe" || base == "librewolf.exe" || base == "waterfox.exe" {
		return config.MethodFirefox
	}
	if base == "java.exe" || base == "javaw.exe" {
		return config.MethodJava
	}
	dir := filepath.Dir(exe)
	if chromiumBrowsers[base] {
		return config.MethodChromium
	}
	// Chromium and every Electron/CEF app ship .pak resource files next to the
	// exe, or in a version folder beside it (Brave, Chrome, Edge).
	for _, g := range []string{"*.pak", filepath.Join("*", "*.pak")} {
		if m, _ := filepath.Glob(filepath.Join(dir, g)); len(m) > 0 {
			return config.MethodChromium
		}
	}
	// Apps bundling their own Java runtime (JetBrains IDEs, many launchers).
	for _, rt := range []string{"jbr", "jre", "runtime"} {
		if _, err := os.Stat(filepath.Join(dir, rt, "bin", "java.exe")); err == nil {
			return config.MethodJava
		}
		if _, err := os.Stat(filepath.Join(dir, "..", rt, "bin", "java.exe")); err == nil {
			return config.MethodJava
		}
	}
	return config.MethodEnv
}

// chromiumBrowsers keep one process per profile: launching them while the
// normal browser is open would just open a window there, without the proxy.
// A dedicated --user-data-dir makes them independent.
var chromiumBrowsers = map[string]bool{
	"chrome.exe": true, "msedge.exe": true, "brave.exe": true, "opera.exe": true,
	"vivaldi.exe": true, "chromium.exe": true, "yandex.exe": true, "thorium.exe": true,
}

func IsChromiumBrowser(exe string) bool { return chromiumBrowsers[strings.ToLower(filepath.Base(exe))] }

// JavaOptions makes the JVM use SOCKS5 for every socket (DNS stays local in
// plain Java; with SOCKS the hostname is still sent to the proxy for most
// HTTP clients). Existing options are kept.
func JavaOptions(host string, port int) string {
	opts := fmt.Sprintf("-DsocksProxyHost=%s -DsocksProxyPort=%d -DsocksProxyVersion=5 -Djava.net.preferIPv4Stack=true", host, port)
	if old := os.Getenv("JAVA_TOOL_OPTIONS"); old != "" {
		opts = old + " " + opts
	}
	return opts
}

// Plan is the exact command that Start will run.
type Plan struct {
	Method  string
	Exe     string
	Args    []string
	Env     []string // extra KEY=VALUE
	Profile string   // firefox profile dir (written by Start)
	Prefs   string   // user.js content
	Notes   []string // what the user should know
}

func proxyAddr(c config.Config, a config.App) string {
	return fmt.Sprintf("%s:%d", c.Listen, a.Port)
}

// Build decides how to launch a. exe is the resolved executable.
func Build(c config.Config, a config.App, exe string) (Plan, error) {
	m := a.Method
	if m == config.MethodAuto {
		m = Detect(exe)
	}
	p := Plan{Method: m, Exe: exe}
	addr := proxyAddr(c, a)
	switch m {
	case config.MethodFirefox:
		p.Profile = filepath.Join(config.Dir(), "profiles", a.Name)
		p.Prefs = FirefoxPrefs(c.Listen, a.Port, a.AllowUDP)
		p.Args = []string{"-profile", p.Profile, "-no-remote"}
		p.Notes = append(p.Notes, "dedicated Firefox profile at "+p.Profile+" (separate from your normal profile)")
	case config.MethodChromium:
		p.Args = ChromiumFlags(addr, a.AllowUDP)
		// Electron's Node.js side ignores --proxy-server but honours these env
		// vars (Node >= 22.21); Chromium ignores env when --proxy-server is set.
		p.Env = ProxyEnv(addr)
		if IsChromiumBrowser(exe) {
			p.Profile = filepath.Join(config.Dir(), "profiles", a.Name)
			p.Args = append(p.Args, "--user-data-dir="+p.Profile, "--no-first-run", "--no-default-browser-check")
			p.Notes = append(p.Notes, "dedicated browser profile at "+p.Profile+" (works even with your normal browser open)")
		}
	case config.MethodJava:
		p.Env = append(ProxyEnv(addr), "JAVA_TOOL_OPTIONS="+JavaOptions(c.Listen, a.Port))
		p.Notes = append(p.Notes, "Java: JAVA_TOOL_OPTIONS socksProxyHost/Port (all JVM sockets)")
	case config.MethodEnv:
		p.Env = ProxyEnv(addr)
		p.Notes = append(p.Notes, "via environment variables: works only if the program honours them (verify confirms)")
	case config.MethodNone:
		return p, errors.New("method 'none': configure the program manually to use " + addr)
	default:
		return p, fmt.Errorf("unknown method %q", m)
	}
	if !a.AllowUDP && m != config.MethodEnv {
		p.Notes = append(p.Notes, "UDP (WebRTC/QUIC) disabled: voice/video calls may not work")
	}
	p.Args = append(p.Args, a.Args...)
	return p, nil
}

// ChromiumFlags force all traffic, including DNS, through the SOCKS5 proxy.
func ChromiumFlags(addr string, allowUDP bool) []string {
	f := []string{
		"--proxy-server=socks5://" + addr,
		// With a SOCKS proxy Chromium resolves remotely; this also blocks any
		// local resolution that could leak (except the proxy itself).
		"--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE " + strings.Split(addr, ":")[0],
		"--disable-quic",
	}
	if !allowUDP {
		f = append(f, "--force-webrtc-ip-handling-policy=disable_non_proxied_udp")
	}
	return f
}

// ProxyEnv is understood by curl, git, Go, Python, Node (some), etc.
func ProxyEnv(addr string) []string {
	return []string{
		"ALL_PROXY=socks5h://" + addr, "all_proxy=socks5h://" + addr,
		"HTTP_PROXY=http://" + addr, "http_proxy=http://" + addr,
		"HTTPS_PROXY=http://" + addr, "https_proxy=http://" + addr,
		"NO_PROXY=", "no_proxy=",
		"NODE_USE_ENV_PROXY=1", // Node.js >= 22.21 / Electron main process
	}
}

// FirefoxPrefs is a user.js forcing SOCKS5 with remote DNS and no fallbacks.
func FirefoxPrefs(host string, port int, allowUDP bool) string {
	prefs := [][2]string{
		{"network.proxy.type", "1"},
		{"network.proxy.socks", `"` + host + `"`},
		{"network.proxy.socks_port", fmt.Sprint(port)},
		{"network.proxy.socks_version", "5"},
		{"network.proxy.socks_remote_dns", "true"},
		{"network.proxy.socks5_remote_dns", "true"},
		{"network.proxy.no_proxies_on", `""`},
		{"network.proxy.allow_hijacking_localhost", "false"},
		{"network.proxy.failover_direct", "false"},
		{"network.proxy.share_proxy_settings", "false"},
		{"network.trr.mode", "5"},              // no DoH bypassing the proxy
		{"network.http.http3.enable", "false"}, // QUIC is UDP
		{"network.dns.disablePrefetch", "true"},
		{"network.predictor.enabled", "false"},
		{"browser.shell.checkDefaultBrowser", "false"},
	}
	if !allowUDP {
		prefs = append(prefs,
			[2]string{"media.peerconnection.ice.proxy_only", "true"},
			[2]string{"media.peerconnection.ice.default_address_only", "true"},
			[2]string{"media.peerconnection.ice.no_host", "true"})
	}
	var b strings.Builder
	b.WriteString("// Managed by mullsocks; rewritten on every launch.\n")
	for _, p := range prefs {
		fmt.Fprintf(&b, "user_pref(%q, %s);\n", p[0], p[1])
	}
	return b.String()
}

// Start runs the plan detached and returns the PID.
func Start(p Plan) (int, error) {
	if p.Profile != "" {
		if err := os.MkdirAll(p.Profile, 0o700); err != nil {
			return 0, err
		}
		if p.Prefs != "" {
			if err := os.WriteFile(filepath.Join(p.Profile, "user.js"), []byte(p.Prefs), 0o600); err != nil {
				return 0, err
			}
		}
	}
	cmd := exec.Command(p.Exe, p.Args...)
	cmd.Dir = filepath.Dir(p.Exe)
	cmd.Env = append(os.Environ(), p.Env...)
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	return pid, nil
}
