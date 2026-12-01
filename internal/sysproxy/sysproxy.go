//go:build windows

// Package sysproxy reads and writes the per-user Windows proxy (the one in
// Settings > Network & internet > Proxy). No admin rights are needed. Every
// change is preceded by a backup so it can be undone exactly, even after a
// crash or reboot.
package sysproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// keyPath is a var only so tests can use a throwaway key.
var keyPath = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

// UseKeyForTest points this package at another HKCU key, so tests in other
// packages never touch the real Internet Settings. It returns the undo.
func UseKeyForTest(path string) (undo func()) {
	old := keyPath
	keyPath = path
	return func() { keyPath = old }
}

// Settings are the values we touch. Missing values are recorded as absent so
// restore deletes them instead of writing empty ones.
type Settings struct {
	Enable        uint32  `json:"enable"`
	Server        *string `json:"server"`
	Override      *string `json:"override"`
	AutoConfigURL *string `json:"auto_config_url"` // a PAC script would take precedence
}

func str(k registry.Key, name string) *string {
	v, _, err := k.GetStringValue(name)
	if err != nil {
		return nil
	}
	return &v
}

func Get() (Settings, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, keyPath, registry.QUERY_VALUE)
	if err != nil {
		return Settings{}, err
	}
	defer k.Close()
	en, _, _ := k.GetIntegerValue("ProxyEnable")
	return Settings{uint32(en), str(k, "ProxyServer"), str(k, "ProxyOverride"), str(k, "AutoConfigURL")}, nil
}

func put(k registry.Key, name string, v *string) error {
	if v == nil {
		if err := k.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	return k.SetStringValue(name, *v)
}

// Apply writes s and tells running programs (WinINET) to reload.
func Apply(s Settings) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, keyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.SetDWordValue("ProxyEnable", s.Enable); err != nil {
		return err
	}
	for _, v := range []struct {
		name string
		val  *string
	}{{"ProxyServer", s.Server}, {"ProxyOverride", s.Override}, {"AutoConfigURL", s.AutoConfigURL}} {
		if err := put(k, v.name, v.val); err != nil {
			return fmt.Errorf("%s: %w", v.name, err)
		}
	}
	notify()
	return nil
}

// Ours is the setting that points Windows at the local proxy. Local and
// private addresses bypass it so LAN printers, routers etc. keep working.
func Ours(addr string) Settings {
	server := addr
	override := "<local>;localhost;127.*;10.*;172.16.*;172.17.*;172.18.*;172.19.*;172.2*;172.30.*;172.31.*;192.168.*;169.254.*"
	return Settings{Enable: 1, Server: &server, Override: &override, AutoConfigURL: nil}
}

// IsOurs reports whether the current settings point at addr.
func (s Settings) IsOurs(addr string) bool {
	return s.Enable == 1 && s.Server != nil && *s.Server == addr && s.AutoConfigURL == nil
}

var (
	wininet           = windows.NewLazySystemDLL("wininet.dll")
	internetSetOption = wininet.NewProc("InternetSetOptionW")
)

const (
	optionSettingsChanged = 39
	optionRefresh         = 37
)

func notify() {
	internetSetOption.Call(0, optionSettingsChanged, 0, 0)
	internetSetOption.Call(0, optionRefresh, 0, 0)
}

// Enable backs up the current settings (only if no backup exists yet: after
// a crash the older backup is the true original) and points Windows at addr.
func Enable(addr, backup string) error {
	if _, err := os.Stat(backup); errors.Is(err, os.ErrNotExist) {
		cur, err := Get()
		if err != nil {
			return err
		}
		b, _ := json.MarshalIndent(cur, "", "  ")
		if err := os.WriteFile(backup, b, 0o600); err != nil {
			return err
		}
	}
	return Apply(Ours(addr))
}

// Disable restores the backup exactly and removes it. Without a backup it
// does nothing (the settings were never ours).
func Disable(backup string) (bool, error) {
	b, err := os.ReadFile(backup)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var s Settings
	if err := json.Unmarshal(b, &s); err != nil {
		return false, fmt.Errorf("backup %s: %w", backup, err)
	}
	if err := Apply(s); err != nil {
		return false, err
	}
	return true, os.Remove(backup)
}
