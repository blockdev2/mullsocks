package app

import (
	"io"
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"

	"github.com/blockdev2/mullsocks/internal/sysproxy"
	"github.com/blockdev2/mullsocks/internal/ui"
)

// orphaned recreates what a crash leaves behind: the user's own proxy
// settings saved in the backup, Windows pointing at mullsocks, and no engine
// running. Everything lives in a throwaway registry key and data folder.
func orphaned(t *testing.T) registry.Key {
	t.Helper()
	t.Setenv("LOCALAPPDATA", t.TempDir()) // config, state and backup files
	path := `Software\mullsocks-test-` + t.Name()
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sysproxy.UseKeyForTest(path))
	t.Cleanup(func() { k.Close(); registry.DeleteKey(registry.CURRENT_USER, path) })
	ui.SetOutput(io.Discard) // keep test output quiet
	t.Cleanup(func() { ui.SetOutput(os.Stdout) })

	// the user's own settings before mullsocks
	k.SetDWordValue("ProxyEnable", 1)
	k.SetStringValue("ProxyServer", "corp-proxy:8080")
	if err := os.MkdirAll(file(""), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := sysproxy.Enable(GetSystemState().Addr, sysBackupPath()); err != nil {
		t.Fatal(err)
	}
	return k
}

func TestOrphanedProxyIsDetected(t *testing.T) {
	orphaned(t)
	s := GetSystemState()
	if !s.Active || !s.Dangling {
		t.Fatalf("Windows points at a stopped engine but state is %+v", s)
	}
}

func TestRestoreGivesBackTheUsersSettings(t *testing.T) {
	k := orphaned(t)
	if err := Restore(); err != nil {
		t.Fatal(err)
	}
	en, _, _ := k.GetIntegerValue("ProxyEnable")
	srv, _, _ := k.GetStringValue("ProxyServer")
	if en != 1 || srv != "corp-proxy:8080" {
		t.Fatalf("not restored exactly: enable=%d server=%q", en, srv)
	}
	if _, err := os.Stat(sysBackupPath()); !os.IsNotExist(err) {
		t.Fatal("backup should be gone once restored")
	}
	if s := GetSystemState(); s.Active || s.Dangling {
		t.Fatalf("still orphaned after restore: %+v", s)
	}
}

func TestRestoreWithoutBackupSwitchesProxyOff(t *testing.T) {
	k := orphaned(t)
	os.Remove(sysBackupPath()) // backup lost too
	if err := Restore(); err != nil {
		t.Fatal(err)
	}
	if en, _, _ := k.GetIntegerValue("ProxyEnable"); en != 0 {
		t.Fatal("without a backup, the dead proxy must be switched off, not left on")
	}
	if s := GetSystemState(); s.Dangling {
		t.Fatalf("still orphaned: %+v", s)
	}
}
