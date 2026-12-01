package app

import (
	"bytes"
	"strings"
	"sync"
	"time"

	"github.com/blockdev2/mullsocks/internal/config"
	"github.com/blockdev2/mullsocks/internal/mullvad"
	"github.com/blockdev2/mullsocks/internal/ui"
)

// Overview is everything a dashboard needs, read without side effects.
type Overview struct {
	Running bool
	PID     int
	Since   time.Time
	Stale   bool // config changed since the engine started
	Mullvad string
	Relay   string
	Listen  string
	Apps    []config.App
	Chosen  map[string]string // app → server picked at start (country/city exits)
	System  SystemState       // the Windows proxy
	Err     string
}

func GetOverview() Overview {
	var o Overview
	c, err := config.Load(config.Path())
	if err != nil {
		o.Err = err.Error()
	}
	o.Listen, o.Apps = c.Listen, c.Apps
	if s, on := running(); on {
		o.Running, o.PID, o.Since, o.Stale = true, s.PID, s.Started, s.Hash != configHash()
		o.Chosen = readChosen()
	}
	o.System = GetSystemState()
	if st, err := mullvad.GetStatus(); err != nil {
		o.Mullvad = "unavailable"
	} else {
		o.Mullvad, o.Relay = st.State, st.Details.Location.Hostname
	}
	return o
}

var captureMu sync.Mutex

// Capture runs fn with all ui output collected, for front-ends that show it
// in their own widgets. Calls are serialised because ui.Out is global.
func Capture(fn func() error) ([]string, error) {
	captureMu.Lock()
	defer captureMu.Unlock()
	var b bytes.Buffer
	old := ui.Out
	ui.SetOutput(&b)
	defer func() { ui.Out = old }()
	err := fn()
	var lines []string
	for _, l := range strings.Split(b.String(), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return lines, err
}
