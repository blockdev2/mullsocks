// Package probe performs read-only network checks. Destinations are never logged.
package probe

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

// Socks5Greet checks that a SOCKS5 server accepts "no auth".
func Socks5Greet(addr string, timeout time.Duration) error {
	c, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(timeout))
	if _, err := c.Write([]byte{5, 1, 0}); err != nil {
		return err
	}
	b := make([]byte, 2)
	if _, err := io.ReadFull(c, b); err != nil {
		return err
	}
	if b[0] != 5 || b[1] != 0 {
		return fmt.Errorf("unexpected reply %v", b)
	}
	return nil
}

// ExitInfo is the subset of am.i.mullvad.net/json we use.
type ExitInfo struct {
	IP       string `json:"ip"`
	Country  string `json:"country"`
	City     string `json:"city"`
	Mullvad  bool   `json:"mullvad_exit_ip"`
	Hostname string `json:"mullvad_exit_ip_hostname"`
	Type     string `json:"mullvad_server_type"`
}

// Resolver is one DNS server seen by the leak test.
type Resolver struct {
	IP         string `json:"ip"`
	MullvadDNS bool   `json:"mullvad_dns"`
	Hostname   string `json:"mullvad_dns_hostname"`
	Quad9      bool   `json:"quad9_dns"`
}

// via returns an HTTP client that goes through the SOCKS5 proxy at addr.
// Go's socks5 proxy sends hostnames to the proxy, so DNS resolves remotely.
func via(addr string, timeout time.Duration) *http.Client {
	u := &url.URL{Scheme: "socks5", Host: addr}
	return &http.Client{Timeout: timeout, Transport: &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}}
}

func getJSON(c *http.Client, u string, v any) error {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json") // the DNS check answers text otherwise
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(v)
}

// ExitVia reports the public exit seen through the local proxy at addr.
func ExitVia(addr string, timeout time.Duration) (ExitInfo, error) {
	var e ExitInfo
	return e, getJSON(via(addr, timeout), "https://am.i.mullvad.net/json", &e)
}

// DNSLeakVia makes the proxy resolve a unique name, then asks Mullvad which
// resolvers performed that lookup.
func DNSLeakVia(addr string, timeout time.Duration) ([]Resolver, error) {
	c := via(addr, timeout)
	// The check domain is regional; asked through the exit, it is the one
	// that exit's resolver reports to.
	var cfg struct {
		Domain string `json:"dns_leak_domain"`
	}
	if err := getJSON(c, "https://am.i.mullvad.net/config", &cfg); err != nil {
		return nil, fmt.Errorf("DNS check unavailable: %w", err)
	}
	if cfg.Domain == "" {
		return nil, fmt.Errorf("DNS check unavailable: no dns_leak_domain")
	}
	// Each request to a fresh random name forces a lookup; the answer lists
	// the resolvers that made it. Several names, like mullvad.net/check,
	// catch resolvers that only some lookups go through.
	seen := map[string]bool{}
	var out []Resolver
	var err error
	for i := 0; i < 3; i++ {
		id := make([]byte, 16)
		rand.Read(id)
		var rs []Resolver
		if e := getJSON(c, "https://"+hex.EncodeToString(id)+"."+cfg.Domain, &rs); e != nil {
			err = e
			continue
		}
		for _, r := range rs {
			if !seen[r.IP] {
				seen[r.IP] = true
				out = append(out, r)
			}
		}
	}
	if len(out) == 0 && err != nil {
		return nil, fmt.Errorf("no DNS lookup observed by Mullvad (%w)", err)
	}
	return out, nil
}
