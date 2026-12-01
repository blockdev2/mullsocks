package app

import (
	"fmt"

	"github.com/blockdev2/mullsocks/internal/config"
	"github.com/blockdev2/mullsocks/internal/sysproxy"
	"github.com/blockdev2/mullsocks/internal/ui"
)

// sysBackupPath holds the user's own Windows proxy settings while ours are
// active. Its presence means "Windows currently points at mullsocks".
var sysBackupPath = func() string { return file("sysproxy-backup.json") }

func systemAddr(c config.Config) string {
	return fmt.Sprintf("%s:%d", c.Listen, c.SystemProxy.Port)
}

// applySystem makes the Windows proxy match the config (after a start).
func applySystem(c config.Config) error {
	if !c.SystemProxy.Enabled {
		return releaseSystem()
	}
	if err := sysproxy.Enable(systemAddr(c), sysBackupPath()); err != nil {
		return fmt.Errorf("set Windows proxy: %w", err)
	}
	ui.OK("Windows proxy → %s (exit %s)", systemAddr(c), config.ShortExit(c.SystemProxy.Exit))
	return nil
}

// releaseSystem restores the user's own Windows proxy settings, if ours are set.
func releaseSystem() error {
	restored, err := sysproxy.Disable(sysBackupPath())
	if err != nil {
		return fmt.Errorf("restore Windows proxy: %w", err)
	}
	if restored {
		ui.OK("Windows proxy restored to your previous settings")
	}
	return nil
}

// SystemState describes the Windows proxy as it is right now.
type SystemState struct {
	Enabled  bool   // in the config
	Exit     string // configured exit
	Addr     string // local port Windows should point at
	Active   bool   // Windows currently points at it
	Dangling bool   // Windows points at it but the engine is stopped: apps have no internet
	Foreign  string // another proxy the user had configured, if any
}

func GetSystemState() SystemState {
	c, _ := config.Load(config.Path())
	st := SystemState{Enabled: c.SystemProxy.Enabled, Exit: c.SystemProxy.Exit, Addr: systemAddr(c)}
	cur, err := sysproxy.Get()
	if err != nil {
		return st
	}
	st.Active = cur.IsOurs(st.Addr)
	_, on := running()
	st.Dangling = st.Active && !on
	if !st.Active && cur.Enable == 1 && cur.Server != nil {
		st.Foreign = *cur.Server
	}
	return st
}

// SystemSet turns the Windows proxy on/off and/or changes its exit, then
// brings the running engine in line (a restart) so the change takes effect.
func SystemSet(enable *bool, exit string) error {
	c, err := config.Load(config.Path())
	if err != nil {
		return err
	}
	if enable != nil {
		c.SystemProxy.Enabled = *enable
	}
	if exit != "" {
		c.SystemProxy.Exit = exit
	}
	if err := c.Save(config.Path()); err != nil {
		return err
	}
	state := "off"
	if c.SystemProxy.Enabled {
		state = "on"
	}
	ui.OK("Windows proxy: %s · exit %s", state, config.ShortExit(c.SystemProxy.Exit))
	if _, on := running(); on {
		return Restart()
	}
	if c.SystemProxy.Enabled {
		return Start(false)
	}
	return releaseSystem()
}

// SystemStatus prints the Windows proxy state.
func SystemStatus() error {
	s := GetSystemState()
	ui.Title("Windows proxy")
	ui.KV("Configured", map[bool]string{true: "on", false: "off"}[s.Enabled])
	ui.KV("Exit", config.ShortExit(s.Exit))
	ui.KV("Local port", s.Addr)
	switch {
	case s.Dangling:
		ui.Fail("Windows points at mullsocks but the engine is stopped: programs that follow the system proxy have no internet. Run 'mullsocks start' or 'mullsocks restore'.")
	case s.Active:
		ui.OK("Windows is using it")
	case s.Foreign != "":
		ui.Info("Windows uses another proxy: %s", s.Foreign)
	default:
		ui.Info("Windows is not using a proxy")
	}
	return nil
}

// Restore is the emergency command: gives Windows its own proxy settings
// back even after a crash or reboot, and stops a leftover engine.
func Restore() error {
	if err := releaseSystem(); err != nil {
		return err
	}
	if s := GetSystemState(); s.Active {
		// Ours, but the backup is gone: switch the proxy off rather than
		// leave Windows pointing at a dead port.
		if err := sysproxy.Apply(sysproxy.Settings{Enable: 0}); err != nil {
			return err
		}
		ui.Warn("No backup found: Windows proxy switched off")
	}
	if _, on := running(); on {
		return Stop()
	}
	ui.OK("Nothing else to restore")
	return nil
}
