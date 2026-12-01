package engine

import (
	"encoding/json"
	"net/netip"
	"testing"

	"github.com/blockdev2/mullsocks/internal/config"
)

func cfg() (config.Config, map[string]Exit) {
	c := config.Default()
	c.Apps = []config.App{
		{Name: "firefox", Path: `C:\f.exe`, Exit: "de-fra-wg-socks5-001", Port: 2081, Method: "firefox"},
		{Name: "discord", Path: `C:\d.exe`, Exit: config.DefaultServer, Port: 2082, Method: "chromium"},
	}
	return c, map[string]Exit{
		"firefox": {"de-fra-wg-socks5-001", netip.MustParseAddr("10.124.0.53"), 1080},
		"discord": {"10.64.0.1", netip.MustParseAddr("10.64.0.1"), 1080},
	}
}

func build(t *testing.T, c config.Config, e map[string]Exit) map[string]any {
	t.Helper()
	raw, err := Build(c, e)
	if err != nil {
		t.Fatal(err)
	}
	if err := Check(raw); err != nil { // sing-box's own parser must accept it
		t.Fatalf("sing-box rejected config: %v\n%s", err, raw)
	}
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return m
}

func list(m map[string]any, k string) []map[string]any {
	var out []map[string]any
	for _, x := range m[k].([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}

func TestEachAppHasItsOwnExit(t *testing.T) {
	c, e := cfg()
	m := build(t, c, e)
	ins, outs := list(m, "inbounds"), list(m, "outbounds")
	if len(ins) != 2 || len(outs) != 2 {
		t.Fatalf("want 2/2, got %d/%d", len(ins), len(outs))
	}
	for i, in := range ins {
		if in["type"] != "mixed" || in["listen"] != "127.0.0.1" {
			t.Errorf("inbound %d: %v", i, in)
		}
	}
	if outs[0]["server"] != "10.124.0.53" || outs[1]["server"] != "10.64.0.1" {
		t.Errorf("exits mixed up: %v", outs)
	}
	rules := m["route"].(map[string]any)["rules"].([]any)
	r0 := rules[0].(map[string]any)
	if r0["inbound"] != "in-firefox" || r0["outbound"] != "out-firefox" {
		t.Errorf("firefox must route to its own exit: %v", r0)
	}
}

func TestFailClosed(t *testing.T) {
	c, e := cfg()
	m := build(t, c, e)
	for _, o := range list(m, "outbounds") {
		if o["type"] != "socks" {
			t.Fatalf("only socks outbounds allowed (no direct): %v", o)
		}
		if o["bind_interface"] != "Mullvad" {
			t.Fatal("every exit must be pinned to the Mullvad interface")
		}
	}
	rules := m["route"].(map[string]any)["rules"].([]any)
	if last := rules[len(rules)-1].(map[string]any); last["action"] != "reject" {
		t.Fatal("unmatched traffic must be rejected")
	}
	if m["log"].(map[string]any)["level"] != "fatal" {
		t.Fatal("quiet mode must not log destinations")
	}
}

func TestErrors(t *testing.T) {
	c, e := cfg()
	delete(e, "discord")
	if _, err := Build(c, e); err == nil {
		t.Fatal("unresolved exit must fail")
	}
	c.Apps = nil
	if _, err := Build(c, e); err == nil {
		t.Fatal("no apps must fail")
	}
}
