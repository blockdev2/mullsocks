// Package mullvad reads (never writes) the state of the Mullvad app via its CLI.
package mullvad

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/netip"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/blockdev2/mullsocks/internal/winutil"
)

type Status struct {
	State   string `json:"state"`
	Details struct {
		Endpoint struct {
			Address       string `json:"address"`
			TunnelIface   string `json:"tunnel_interface"`
			EntryEndpoint *struct {
				Address string `json:"address"`
			} `json:"entry_endpoint"`
		} `json:"endpoint"`
		Location struct {
			IPv4     string `json:"ipv4"`
			Hostname string `json:"hostname"`
		} `json:"location"`
	} `json:"details"`
}

func run(args ...string) ([]byte, error) {
	out, err := winutil.Hidden(exec.Command("mullvad", args...)).Output()
	if err != nil {
		return out, fmt.Errorf("mullvad %s: %w", strings.Join(args, " "), err)
	}
	return out, nil
}

func GetStatus() (Status, error) {
	var s Status
	out, err := run("status", "-j")
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(firstLine(out), &s)
}

// The CLI may stream several JSON lines; the first is the current state.
func firstLine(b []byte) []byte {
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		return b[:i]
	}
	return b
}

func (s Status) Connected() bool { return s.State == "connected" }

// RelayIPs are the WireGuard endpoints (exit and, with multihop, entry).
func (s Status) RelayIPs() []netip.Addr {
	var out []netip.Addr
	add := func(a string) {
		if ap, err := netip.ParseAddrPort(a); err == nil {
			out = append(out, ap.Addr())
		}
	}
	add(s.Details.Endpoint.Address)
	if e := s.Details.Endpoint.EntryEndpoint; e != nil {
		add(e.Address)
	}
	return out
}

// LockdownOn reports Mullvad's "Block traffic when the VPN is disconnected".
func LockdownOn() (bool, error) {
	out, err := run("lockdown-mode", "get")
	return strings.Contains(string(out), ": on"), err
}

// SplitTunnelExcludes returns the paths of apps excluded from the VPN.
func SplitTunnelExcludes() (on bool, apps []string, err error) {
	out, err := run("split-tunnel", "get")
	if err != nil {
		return false, nil, err
	}
	return parseSplitTunnel(string(out))
}

func parseSplitTunnel(out string) (bool, []string, error) {
	on := strings.Contains(out, "state: on")
	var apps []string
	inList := false
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(l, "Excluded applications") {
			inList = true
			continue
		}
		if inList && l != "" {
			apps = append(apps, l)
		}
	}
	return on, apps, nil
}

// Relay is one WireGuard relay and its SOCKS5 hostname.
type Relay struct {
	Socks       string // e.g. de-fra-wg-socks5-001
	Country     string // de
	CountryName string // Germany
	City        string // fra
	CityName    string // Frankfurt
	Lat, Lon    float64
}

var (
	countryLine = regexp.MustCompile(`^(\S.*?) \(([a-z]{2})\)\s*$`)
	// The CLI prints signed coordinates with fixed "°N"/"°W" labels (Tokyo is
	// "139.75°W"), so the sign of the number is what counts.
	cityLine  = regexp.MustCompile(`^\t(\S.*?) \(([a-z]{3})\)(?: @ (-?[\d.]+)°N, (-?[\d.]+)°W)?`)
	relayLine = regexp.MustCompile(`^\s*([a-z]{2}-[a-z]{3}-wg-\d+)\s`)
)

// Relays lists every WireGuard relay with its country and city.
func Relays() ([]Relay, error) {
	out, err := run("relay", "list")
	if err != nil {
		return nil, err
	}
	return parseRelays(string(out)), nil
}

func parseRelays(out string) []Relay {
	var res []Relay
	var country, countryName, city, cityName string
	var lat, lon float64
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if m := countryLine.FindStringSubmatch(l); m != nil {
			countryName, country = m[1], m[2]
			continue
		}
		if m := cityLine.FindStringSubmatch(l); m != nil {
			cityName, city = m[1], m[2]
			lat, _ = strconv.ParseFloat(m[3], 64)
			lon, _ = strconv.ParseFloat(m[4], 64)
			continue
		}
		if m := relayLine.FindStringSubmatch(l); m != nil {
			res = append(res, Relay{Socks: strings.Replace(m[1], "-wg-", "-wg-socks5-", 1), Country: country,
				CountryName: countryName, City: city, CityName: cityName, Lat: lat, Lon: lon})
		}
	}
	return res
}

// SocksServers lists the SOCKS5 hostnames of every relay.
func SocksServers() ([]string, error) {
	rs, err := Relays()
	var out []string
	for _, r := range rs {
		out = append(out, r.Socks)
	}
	return out, err
}
