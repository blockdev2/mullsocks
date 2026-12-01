// Package procnet answers "is this program really using its proxy?" by
// inspecting the OS socket tables of all of its processes.
package procnet

import (
	"encoding/json"
	"fmt"
	"github.com/blockdev2/mullsocks/internal/winutil"
	"net/netip"
	"os/exec"
	"path/filepath"
	"strings"
)

type Conn struct {
	PID    int    `json:"pid"`
	Proto  string `json:"proto"` // tcp | udp
	Local  string `json:"local"`
	Remote string `json:"remote"` // empty for UDP endpoints
	State  string `json:"state"`
}

type Proc struct {
	PID  int    `json:"pid"`
	PPID int    `json:"ppid"`
	Path string `json:"path"`
	Cmd  string `json:"cmd"`
}

type Snapshot struct {
	Procs []Proc `json:"procs"`
	Conns []Conn `json:"conns"`
}

// Only reads; one PowerShell call for processes, TCP and UDP tables.
const script = `$ErrorActionPreference='SilentlyContinue'
$procs = @(Get-CimInstance Win32_Process | ? ExecutablePath | % { [pscustomobject]@{pid=[int]$_.ProcessId; ppid=[int]$_.ParentProcessId; path=$_.ExecutablePath; cmd="$($_.CommandLine)"} })
$tcp = @(Get-NetTCPConnection | ? { $_.State -ne 'Listen' -and $_.State -ne 'Bound' } | % { [pscustomobject]@{pid=[int]$_.OwningProcess; proto='tcp'; local="$($_.LocalAddress)|$($_.LocalPort)"; remote="$($_.RemoteAddress)|$($_.RemotePort)"; state="$($_.State)"} })
$udp = @(Get-NetUDPEndpoint | % { [pscustomobject]@{pid=[int]$_.OwningProcess; proto='udp'; local="$($_.LocalAddress)|$($_.LocalPort)"; remote=''; state=''} })
[pscustomobject]@{procs=$procs; conns=@($tcp + $udp)} | ConvertTo-Json -Depth 3 -Compress`

func Take() (Snapshot, error) {
	var s Snapshot
	out, err := winutil.Hidden(exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)).Output()
	if err != nil {
		return s, fmt.Errorf("list connections: %w", err)
	}
	return s, json.Unmarshal(out, &s)
}

// PIDs returns the processes whose executable is exe (all Electron/Firefox
// helper processes share it). Matching by full path keeps a normal Firefox
// separate from Firefox Developer Edition.
//
// marker, when set (a dedicated profile dir), narrows this to the instance
// started by mullsocks: processes whose command line contains it, plus their
// descendants with the same exe. A normal browser window of the same program
// is then neither blamed for leaks nor treated as "already running".
func (s Snapshot) PIDs(exe, marker string) map[int]bool {
	want := strings.ToLower(filepath.Clean(exe))
	same := map[int]Proc{}
	for _, p := range s.Procs {
		if strings.ToLower(filepath.Clean(p.Path)) == want {
			same[p.PID] = p
		}
	}
	m := map[int]bool{}
	if marker == "" {
		for pid := range same {
			m[pid] = true
		}
		return m
	}
	mk := strings.ToLower(filepath.Clean(marker))
	for pid, p := range same {
		if strings.Contains(strings.ToLower(p.Cmd), mk) {
			m[pid] = true
		}
	}
	for grew := true; grew; { // add descendants until stable
		grew = false
		for pid, p := range same {
			if !m[pid] && m[p.PPID] {
				m[pid], grew = true, true
			}
		}
	}
	return m
}

// Report classifies the sockets of one program.
type Report struct {
	Processes int      `json:"processes"`
	ViaProxy  int      `json:"via_proxy"`  // TCP to our listen:port
	Direct    int      `json:"direct"`     // TCP to anything non-loopback: bypass
	Loopback  int      `json:"loopback"`   // other local IPC, harmless
	UDPOpen   int      `json:"udp_open"`   // UDP sockets bound to non-loopback: possible bypass
	WrongPort int      `json:"wrong_port"` // TCP to another mullsocks port (another app's exit)
	DirectTo  []string `json:"-"`          // destinations, only shown on request (privacy)
}

// Classify counts the sockets of pids. ours lists every port mullsocks serves.
func Classify(s Snapshot, pids map[int]bool, listen string, port int, ours map[int]bool) Report {
	r := Report{Processes: len(pids)}
	for _, c := range s.Conns {
		if !pids[c.PID] {
			continue
		}
		if c.Proto == "udp" {
			if a, _, ok := split(c.Local); ok && !a.IsLoopback() {
				r.UDPOpen++
			}
			continue
		}
		ra, rp, ok := split(c.Remote)
		if !ok {
			continue
		}
		switch {
		case ra.String() == listen && rp == port:
			r.ViaProxy++
		case ra.IsLoopback() && ours[rp]:
			r.WrongPort++
		case ra.IsLoopback() || ra.IsUnspecified():
			r.Loopback++
		default:
			r.Direct++
			r.DirectTo = append(r.DirectTo, strings.Replace(c.Remote, "|", ":", 1))
		}
	}
	return r
}

func split(s string) (netip.Addr, int, bool) {
	h, p, ok := strings.Cut(s, "|")
	if !ok {
		return netip.Addr{}, 0, false
	}
	a, err := netip.ParseAddr(h)
	if err != nil {
		return a, 0, false
	}
	var n int
	fmt.Sscan(p, &n)
	return a.Unmap(), n, true
}
