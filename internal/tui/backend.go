// Package tui is the interactive terminal front-end. It only talks to the
// rest of the program through Backend, so it can be tested headless.
package tui

import (
	"strings"

	"github.com/blockdev2/mullsocks/internal/app"
	"github.com/blockdev2/mullsocks/internal/detect"
)

// Backend is every operation the TUI can trigger. Text results are the
// lines the CLI would have printed.
type Backend interface {
	Overview() app.Overview
	Start() ([]string, error)
	Stop() ([]string, error)
	Restart() ([]string, error)
	Launch(name string) ([]string, error)
	Verify(name string) ([]app.Result, error)
	Add(path string, f app.AddFlags) ([]string, error)
	Remove(name string) ([]string, error)
	Exits() ([]app.Choice, error)
	// SetSystem turns the Windows proxy on/off (enable != nil) and/or changes
	// its exit (exit != ""); the engine is restarted when needed.
	SetSystem(enable *bool, exit string) ([]string, error)
	// Detect lists installed programs; Browse opens the Windows file picker.
	Detect() ([]detect.Program, error)
	// CloseAll ends every running copy of a program.
	CloseAll(name string) ([]string, error)
	// Restore gives Windows its own proxy settings back.
	Restore() ([]string, error)
	Browse() (string, error)
}

// Real is the production backend.
type Real struct{}

func (Real) Overview() app.Overview { return app.GetOverview() }
func (Real) Start() ([]string, error) {
	return app.Capture(func() error { return app.Start(false) })
}
func (Real) Stop() ([]string, error)    { return app.Capture(app.Stop) }
func (Real) Restart() ([]string, error) { return app.Capture(app.Restart) }
func (Real) Launch(n string) ([]string, error) {
	return app.Capture(func() error { return app.Launch(n, false, false, true) })
}
func (Real) Verify(n string) ([]app.Result, error) { return app.VerifyResults(n, false) }
func (Real) Add(p string, f app.AddFlags) ([]string, error) {
	return app.Capture(func() error { return app.AppAdd(p, f) })
}
func (Real) Remove(n string) ([]string, error) {
	return app.Capture(func() error { return app.AppRemove(n) })
}
func (Real) Exits() ([]app.Choice, error) { return app.ExitChoices() }
func (Real) SetSystem(enable *bool, exit string) ([]string, error) {
	return app.Capture(func() error { return app.SystemSet(enable, exit) })
}

func (Real) Detect() ([]detect.Program, error) { return detect.Programs() }
func (Real) Browse() (string, error)           { return detect.Browse() }

func (Real) CloseAll(n string) ([]string, error) {
	return app.Capture(func() error { return app.CloseAll(n) })
}

func (Real) Restore() ([]string, error) { return app.Capture(app.Restore) }

// clean strips the CLI's "[ ok ]" style markers; the TUI draws its own.
func clean(l string) string {
	for _, p := range []string{"[ ok ] ", "[warn] ", "[FAIL] "} {
		l = strings.TrimPrefix(l, p)
	}
	return l
}
