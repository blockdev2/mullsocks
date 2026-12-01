package config

import (
	"path/filepath"
	"testing"
)

func app(name string, port int) App {
	return App{Name: name, Path: `C:\x\` + name + ".exe", Exit: DefaultServer, Port: port, Method: MethodAuto}
}

func TestSplitServer(t *testing.T) {
	cases := []struct {
		in   string
		host string
		port int
		err  bool
	}{
		{"10.64.0.1:1080", "10.64.0.1", 1080, false},
		{"10.64.0.1", "10.64.0.1", 1080, false},
		{"de-fra-wg-socks5-001", "de-fra-wg-socks5-001.relays.mullvad.net", 1080, false},
		{"SE-GOT-WG-SOCKS5-004.relays.mullvad.net:1080", "se-got-wg-socks5-004.relays.mullvad.net", 1080, false},
		{"10.64.0.1:0", "", 0, true},
		{"", "", 0, true},
	}
	for _, c := range cases {
		h, p, err := SplitServer(c.in)
		if (err != nil) != c.err || h != c.host || p != c.port {
			t.Errorf("%q -> %q %d %v", c.in, h, p, err)
		}
	}
	if ShortExit("de-fra-wg-socks5-001.relays.mullvad.net:1080") != "de-fra-wg-socks5-001" {
		t.Error("ShortExit")
	}
}

func TestValidate(t *testing.T) {
	ok := Default()
	ok.Apps = []App{app("firefox", 2081), app("discord", 2082)}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := map[string]func(*Config){
		"listen on LAN": func(c *Config) { c.Listen = "0.0.0.0" },
		"dup name":      func(c *Config) { c.Apps[1].Name = "firefox" },
		"dup port":      func(c *Config) { c.Apps[1].Port = 2081 },
		"low port":      func(c *Config) { c.Apps[0].Port = 80 },
		"bad name":      func(c *Config) { c.Apps[0].Name = "Fire Fox" },
		"bad method":    func(c *Config) { c.Apps[0].Method = "magic" },
		"empty exit":    func(c *Config) { c.Apps[0].Exit = "" },
		"two wildcards": func(c *Config) { c.Apps[0].Path = `C:\*\*\a.exe` },
		"no path":       func(c *Config) { c.Apps[0].Path = "" },
		"bad log level": func(c *Config) { c.LogLevel = "loud" },
	}
	for name, mut := range bad {
		c := ok
		c.Apps = append([]App{}, ok.Apps...)
		mut(&c)
		if c.Validate() == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	none := ok
	none.Apps = []App{{Name: "docker", Exit: DefaultServer, Port: 2083, Method: MethodNone}}
	if err := none.Validate(); err != nil {
		t.Errorf("method none needs no path: %v", err)
	}
}

func TestUpsertRemoveNextPort(t *testing.T) {
	c := Default()
	if c.NextPort() != FirstAppPort {
		t.Fatal("first port")
	}
	if err := c.Upsert(app("firefox", c.NextPort())); err != nil {
		t.Fatal(err)
	}
	if err := c.Upsert(app("discord", c.NextPort())); err != nil || c.Apps[1].Port != 2082 {
		t.Fatalf("%v %+v", err, c.Apps)
	}
	upd := app("firefox", 2081)
	upd.Exit = "de-fra-wg-socks5-001"
	if err := c.Upsert(upd); err != nil || len(c.Apps) != 2 || c.Apps[0].Exit != upd.Exit {
		t.Fatalf("replace: %v %+v", err, c.Apps)
	}
	if err := c.Upsert(app("other", 2082)); err == nil || len(c.Apps) != 2 {
		t.Fatal("conflicting upsert must fail and leave config untouched")
	}
	if !c.Remove("firefox") || c.NextPort() != 2081 {
		t.Fatal("remove frees the port")
	}
}

func TestNameFromPath(t *testing.T) {
	if n := NameFromPath(`C:\Program Files\Firefox Developer Edition\firefox.exe`); n != "firefox" {
		t.Fatal(n)
	}
	if n := NameFromPath(`C:\a\My App.exe`); n != "my-app" {
		t.Fatal(n)
	}
}

func TestSaveLoadAndSet(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	c := Default()
	c.Apps = []App{app("firefox", 2081)}
	if err := c.Save(p); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil || len(got.Apps) != 1 || got.Apps[0].Name != "firefox" {
		t.Fatalf("%+v %v", got, err)
	}
	if err := got.Set("listen", "192.168.1.5"); err == nil || got.Listen != "127.0.0.1" {
		t.Fatal("non-loopback listen must be rejected")
	}
}

func TestSystemProxyConfig(t *testing.T) {
	c := Default()
	c.Apps = []App{app("firefox", 2081)}
	if n := len(c.Routes()); n != 1 {
		t.Fatalf("disabled system proxy must not be served, got %d routes", n)
	}
	c.SystemProxy.Enabled, c.SystemProxy.Exit = true, "jp"
	r := c.Routes()
	if len(r) != 2 || r[1].Name != SystemName || r[1].Port != 2080 || r[1].Exit != "jp" || r[1].Method != MethodNone {
		t.Fatalf("system route: %+v", r)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := c
	bad.Apps = []App{app("system", 2081)}
	if bad.Validate() == nil {
		t.Error("app name 'system' is reserved")
	}
	bad = c
	bad.Apps = []App{app("firefox", 2080)}
	if bad.Validate() == nil {
		t.Error("an app must not take the system proxy port, even when it is disabled")
	}
	if c.NextPort() == 2080 {
		t.Error("NextPort must skip the system port")
	}
}
