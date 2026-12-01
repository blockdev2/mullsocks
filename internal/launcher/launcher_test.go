package launcher

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/blockdev2/mullsocks/internal/config"
)

func TestResolveWildcardPicksNewest(t *testing.T) {
	d := t.TempDir()
	for _, v := range []string{"app-1.0.9", "app-1.0.10", "app-1.0.9270"} {
		os.MkdirAll(filepath.Join(d, v), 0o700)
		os.WriteFile(filepath.Join(d, v, "Discord.exe"), nil, 0o600)
	}
	got, err := Resolve(filepath.Join(d, "app-*", "Discord.exe"))
	if err != nil || !strings.Contains(got, "app-1.0.9270") {
		t.Fatalf("%s %v", got, err)
	}
	t.Setenv("MS_TEST_DIR", d)
	if got2, err := Resolve(`%MS_TEST_DIR%\app-*\Discord.exe`); err != nil || got2 != got {
		t.Fatalf("%%VAR%% expansion: %s %v", got2, err)
	}
	if _, err := Resolve(filepath.Join(d, "nope-*", "x.exe")); err == nil {
		t.Fatal("expected error")
	}
	if _, err := Resolve(filepath.Join(d, "missing.exe")); err == nil {
		t.Fatal("expected error")
	}
}

func TestDetect(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "resources.pak"), nil, 0o600)
	if Detect(filepath.Join(d, "Discord.exe")) != config.MethodChromium {
		t.Error("electron app with .pak must be chromium")
	}
	if Detect(`C:\Program Files\Firefox Developer Edition\firefox.exe`) != config.MethodFirefox {
		t.Error("firefox")
	}
	if Detect(filepath.Join(t.TempDir(), "curl.exe")) != config.MethodEnv {
		t.Error("fallback is env")
	}
}

func app(method string) (config.Config, config.App) {
	return config.Default(), config.App{Name: "x", Path: "x", Exit: config.DefaultServer, Port: 2081, Method: method}
}

func TestChromiumPlan(t *testing.T) {
	c, a := app(config.MethodChromium)
	a.Args = []string{"--foo"}
	p, err := Build(c, a, `C:\d\Discord.exe`)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"--proxy-server=socks5://127.0.0.1:2081",
		"--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE 127.0.0.1",
		"--disable-quic",
		"--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
		"--foo",
	} {
		if !slices.Contains(p.Args, want) {
			t.Errorf("missing %s in %v", want, p.Args)
		}
	}
	if !slices.Contains(p.Env, "NODE_USE_ENV_PROXY=1") || !slices.Contains(p.Env, "HTTPS_PROXY=http://127.0.0.1:2081") {
		t.Errorf("electron's node side needs env proxy: %v", p.Env)
	}
	a.AllowUDP = true
	p, _ = Build(c, a, `C:\d\Discord.exe`)
	if slices.Contains(p.Args, "--force-webrtc-ip-handling-policy=disable_non_proxied_udp") {
		t.Error("allow_udp must drop the WebRTC restriction")
	}
}

func TestFirefoxPlan(t *testing.T) {
	c, a := app(config.MethodFirefox)
	p, err := Build(c, a, `C:\f\firefox.exe`)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(p.Args, "-no-remote") || !slices.Contains(p.Args, p.Profile) {
		t.Fatalf("args %v", p.Args)
	}
	for _, want := range []string{
		`user_pref("network.proxy.type", 1);`,
		`user_pref("network.proxy.socks", "127.0.0.1");`,
		`user_pref("network.proxy.socks_port", 2081);`,
		`user_pref("network.proxy.socks_remote_dns", true);`,
		`user_pref("network.proxy.failover_direct", false);`,
		`user_pref("network.trr.mode", 5);`,
		`user_pref("media.peerconnection.ice.proxy_only", true);`,
	} {
		if !strings.Contains(p.Prefs, want) {
			t.Errorf("missing %s", want)
		}
	}
}

func TestEnvAndNone(t *testing.T) {
	c, a := app(config.MethodEnv)
	p, _ := Build(c, a, `C:\curl.exe`)
	if !slices.Contains(p.Env, "ALL_PROXY=socks5h://127.0.0.1:2081") {
		t.Errorf("%v", p.Env)
	}
	c, a = app(config.MethodNone)
	if _, err := Build(c, a, ""); err == nil {
		t.Error("none cannot be launched")
	}
}

func TestJavaAndBrowsers(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "jbr", "bin"), 0o700)
	os.WriteFile(filepath.Join(d, "jbr", "bin", "java.exe"), nil, 0o600)
	if Detect(filepath.Join(d, "idea64.exe")) != config.MethodJava {
		t.Error("bundled JBR must be detected as java")
	}
	if Detect(`C:\x\javaw.exe`) != config.MethodJava {
		t.Error("javaw.exe")
	}
	c, a := app(config.MethodJava)
	p, _ := Build(c, a, `C:\x\javaw.exe`)
	found := false
	for _, e := range p.Env {
		if strings.HasPrefix(e, "JAVA_TOOL_OPTIONS=") && strings.Contains(e, "-DsocksProxyHost=127.0.0.1 -DsocksProxyPort=2081") {
			found = true
		}
	}
	if !found {
		t.Errorf("java env: %v", p.Env)
	}
	c, a = app(config.MethodChromium)
	p, _ = Build(c, a, `C:\Program Files\Google\Chrome\Application\chrome.exe`)
	if p.Profile == "" || !slices.Contains(p.Args, "--user-data-dir="+p.Profile) {
		t.Errorf("browsers need a dedicated profile: %v", p.Args)
	}
	p, _ = Build(c, a, `C:\d\Discord.exe`)
	if p.Profile != "" {
		t.Error("Electron apps keep their own data dir (no logout)")
	}
}

func TestDetectChromiumBrowserByName(t *testing.T) {
	// Brave/Chrome keep their .pak files in a version folder, not next to the exe.
	if m := Detect(`C:\nowhere\Brave-Browser\Application\brave.exe`); m != config.MethodChromium {
		t.Fatalf("brave detected as %s", m)
	}
}
