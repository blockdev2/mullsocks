package procnet

import (
	"reflect"
	"testing"
)

const devFx = `C:\Program Files\Firefox Developer Edition\firefox.exe`

func snap() Snapshot {
	return Snapshot{
		Procs: []Proc{
			{PID: 1, Path: devFx},
			{PID: 2, PPID: 1, Path: `C:\Program Files\Firefox Developer Edition\FIREFOX.EXE`}, // helper, case differs
			{PID: 3, Path: `C:\Program Files\Mozilla Firefox\firefox.exe`},                    // normal Firefox: not ours
		},
		Conns: []Conn{
			{1, "tcp", "127.0.0.1|5000", "127.0.0.1|2081", "Established"},
			{2, "tcp", "127.0.0.1|5001", "127.0.0.1|2081", "Established"},
			{2, "tcp", "10.138.166.84|5002", "151.101.1.1|443", "Established"}, // bypass
			{1, "tcp", "127.0.0.1|5003", "127.0.0.1|2082", "Established"},      // other app's port
			{1, "tcp", "127.0.0.1|5004", "127.0.0.1|9222", "Established"},      // local IPC
			{1, "udp", "0.0.0.0|5353", "", ""},                                 // possible bypass
			{1, "udp", "127.0.0.1|6000", "", ""},                               // loopback: fine
			{3, "tcp", "1.2.3.4|1", "8.8.8.8|443", "Established"},              // other program
		},
	}
}

func TestPIDsMatchesFullPathOnly(t *testing.T) {
	p := snap().PIDs(devFx, "")
	if len(p) != 2 || !p[1] || !p[2] || p[3] {
		t.Fatalf("%v", p)
	}
}

// A browser with a dedicated profile: only that instance and its children
// count, not the user's normal window of the same browser.
func TestPIDsWithProfileMarker(t *testing.T) {
	chrome := `C:\Program Files\Google\Chrome\Application\chrome.exe`
	prof := `C:\Users\A\AppData\Local\mullsocks\profiles\chrome`
	s := Snapshot{Procs: []Proc{
		{PID: 10, Path: chrome, Cmd: `"chrome.exe"`},                            // normal Chrome
		{PID: 11, PPID: 10, Path: chrome, Cmd: `chrome.exe --type=renderer`},    // its child
		{PID: 20, Path: chrome, Cmd: `chrome.exe --user-data-dir=` + prof},      // ours
		{PID: 21, PPID: 20, Path: chrome, Cmd: `chrome.exe --type=gpu-process`}, // our child
		{PID: 22, PPID: 21, Path: chrome, Cmd: `chrome.exe --type=utility`},     // grandchild
		{PID: 30, PPID: 20, Path: `C:\Windows\notepad.exe`, Cmd: `notepad`},     // other exe
	}}
	got := s.PIDs(chrome, prof)
	want := map[int]bool{20: true, 21: true, 22: true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestClassify(t *testing.T) {
	s := snap()
	r := Classify(s, s.PIDs(devFx, ""), "127.0.0.1", 2081, map[int]bool{2081: true, 2082: true})
	want := Report{Processes: 2, ViaProxy: 2, Direct: 1, Loopback: 1, UDPOpen: 1, WrongPort: 1}
	r.DirectTo = nil
	if !reflect.DeepEqual(r, want) {
		t.Fatalf("got %+v want %+v", r, want)
	}
}
