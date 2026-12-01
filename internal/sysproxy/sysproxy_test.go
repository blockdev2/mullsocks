package sysproxy

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// Uses a throwaway key: the real Internet Settings are never touched.
func testKey(t *testing.T) registry.Key {
	t.Helper()
	keyPath = `Software\mullsocks-test-` + t.Name()
	k, _, err := registry.CreateKey(registry.CURRENT_USER, keyPath, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		k.Close()
		registry.DeleteKey(registry.CURRENT_USER, keyPath)
	})
	return k
}

func TestEnableDisableRestoresExactly(t *testing.T) {
	k := testKey(t)
	k.SetDWordValue("ProxyEnable", 1)
	k.SetStringValue("ProxyServer", "corp-proxy:8080")
	k.SetStringValue("AutoConfigURL", "http://wpad/proxy.pac")
	// ProxyOverride deliberately absent
	before, _ := Get()

	backup := filepath.Join(t.TempDir(), "b.json")
	if err := Enable("127.0.0.1:2080", backup); err != nil {
		t.Fatal(err)
	}
	now, _ := Get()
	if !now.IsOurs("127.0.0.1:2080") {
		t.Fatalf("not applied: %+v", now)
	}
	if now.AutoConfigURL != nil {
		t.Fatal("a PAC script would override the proxy; it must be removed while active")
	}
	// A second Enable (e.g. restart after a crash) must keep the ORIGINAL backup.
	if err := Enable("127.0.0.1:2080", backup); err != nil {
		t.Fatal(err)
	}
	restored, err := Disable(backup)
	if err != nil || !restored {
		t.Fatal(restored, err)
	}
	after, _ := Get()
	if after.Enable != before.Enable || *after.Server != "corp-proxy:8080" || *after.AutoConfigURL != "http://wpad/proxy.pac" {
		t.Fatalf("not restored: %+v", after)
	}
	if after.Override != nil {
		t.Fatal("a value that did not exist before must be deleted, not left empty")
	}
	if again, _ := Disable(backup); again {
		t.Fatal("without a backup, Disable must not touch anything")
	}
}

func TestOursBypassesLAN(t *testing.T) {
	s := Ours("127.0.0.1:2080")
	if *s.Server != "127.0.0.1:2080" || s.Enable != 1 {
		t.Fatal(s)
	}
	for _, want := range []string{"<local>", "192.168.*", "10.*"} {
		if !contains(*s.Override, want) {
			t.Errorf("override lacks %s", want)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
