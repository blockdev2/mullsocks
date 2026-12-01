// Package engine turns a Config into a sing-box configuration and runs it.
package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"

	"github.com/blockdev2/mullsocks/internal/config"
)

// Exit is a resolved SOCKS5 server (hostnames are resolved before start so
// the engine never needs DNS of its own).
type Exit struct {
	Host string // server actually chosen (a country exit resolves to one server)
	IP   netip.Addr
	Port int
}

// Build returns the sing-box JSON: per app, one loopback "mixed" (SOCKS5+HTTP)
// inbound routed only to that app's SOCKS5 outbound. There is no direct
// outbound, so nothing can leave except through the chosen Mullvad exit.
// exits is keyed by app name.
func Build(c config.Config, exits map[string]Exit) ([]byte, error) {
	if len(c.Routes()) == 0 {
		return nil, errors.New("nothing to serve: add a program or enable the Windows proxy")
	}
	level := "fatal" // sing-box logs destinations at error/info level; fatal keeps them out
	if c.LogLevel == "debug" {
		level = "debug"
	}
	var inbounds, outbounds, rules []any
	for _, a := range c.Routes() {
		e, ok := exits[a.Name]
		if !ok || !e.IP.Is4() {
			return nil, fmt.Errorf("app %q: exit %q not resolved to IPv4", a.Name, a.Exit)
		}
		in, out := "in-"+a.Name, "out-"+a.Name
		inbounds = append(inbounds, map[string]any{
			"type": "mixed", "tag": in,
			"listen": c.Listen, "listen_port": a.Port,
		})
		outbounds = append(outbounds, map[string]any{
			"type": "socks", "tag": out, "version": "5",
			"server": e.IP.String(), "server_port": e.Port,
			// Pinned to the Mullvad adapter: if the VPN drops, dialing fails
			// instead of using the physical NIC (fail-closed).
			"bind_interface": c.VPNInterface,
		})
		rules = append(rules, map[string]any{"inbound": in, "action": "route", "outbound": out})
	}
	// Anything unmatched (impossible today) is rejected, never routed by default.
	rules = append(rules, map[string]any{"action": "reject"})
	cfg := map[string]any{
		"log":       map[string]any{"level": level, "timestamp": true},
		"inbounds":  inbounds,
		"outbounds": outbounds,
		"route":     map[string]any{"rules": rules},
	}
	return json.MarshalIndent(cfg, "", "  ")
}
