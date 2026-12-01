//go:build windows

// Package winutil wraps the few Win32 calls the CLI needs. No admin rights.
package winutil

import (
	"os"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// StopEventName is per-session: only this user's session can stop the engine.
const StopEventName = `Local\MullSocksStop`

// Hidden runs a console helper (mullvad.exe, powershell) without flashing a
// window, which otherwise happens whenever the caller has no console (the engine).
func Hidden(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd
}

// SpawnDetached starts this executable with args in the background, logging to logPath.
func SpawnDetached(args []string, logPath string) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	cmd := exec.Command(exe, args...)
	cmd.Stdout, cmd.Stderr = f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP,
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	return pid, nil
}

func StopEvent() (windows.Handle, error) {
	name, _ := windows.UTF16PtrFromString(StopEventName)
	return windows.CreateEvent(nil, 1, 0, name)
}

func WaitEvent(h windows.Handle) { windows.WaitForSingleObject(h, windows.INFINITE) }

// SignalStop asks the running engine to shut down gracefully.
func SignalStop() error {
	name, _ := windows.UTF16PtrFromString(StopEventName)
	h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, name)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.SetEvent(h)
}

// Alive reports whether pid is a running process.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	ev, _ := windows.WaitForSingleObject(h, 0)
	return ev == uint32(windows.WAIT_TIMEOUT)
}

// WaitExit waits up to d for pid to exit.
func WaitExit(pid int, d time.Duration) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return true
	}
	defer windows.CloseHandle(h)
	ev, _ := windows.WaitForSingleObject(h, uint32(d.Milliseconds()))
	return ev == windows.WAIT_OBJECT_0
}

func Kill(pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	procLoadImage     = user32.NewProc("LoadImageW")
	procSendMessage   = user32.NewProc("SendMessageW")
	procConsoleWindow = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow")
)

// SetConsoleIcon gives the console window (title bar and taskbar button) the
// icon embedded in this exe. It works in the classic console (conhost);
// Windows Terminal ignores it and keeps its own icon.
func SetConsoleIcon() {
	hwnd, _, _ := procConsoleWindow.Call()
	if hwnd == 0 {
		return
	}
	var mod windows.Handle
	if windows.GetModuleHandleEx(0, nil, &mod) != nil {
		return
	}
	const imageIcon, wmSetIcon, iconSmall, iconBig = 1, 0x0080, 0, 1
	for _, s := range []struct{ kind, px uintptr }{{iconSmall, 16}, {iconBig, 32}} {
		// resource id 1 is the icon group written by scripts/gen_icon_syso.py
		if h, _, _ := procLoadImage.Call(uintptr(mod), 1, imageIcon, s.px, s.px, 0); h != 0 {
			procSendMessage.Call(hwnd, wmSetIcon, s.kind, h)
		}
	}
}

var (
	procClassName = user32.NewProc("GetClassNameW")
	procSetFont   = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetCurrentConsoleFontEx")
)

// ClassicConsole reports whether we run in the classic console window
// (conhost) rather than Windows Terminal.
func ClassicConsole() bool {
	hwnd, _, _ := procConsoleWindow.Call()
	if hwnd == 0 {
		return false
	}
	buf := make([]uint16, 64)
	n, _, _ := procClassName.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf[:n]) == "ConsoleWindowClass"
}

// UseConsoleFont sets the classic console to Consolas 18: its box-drawing
// lines join into solid borders there (Cascadia Mono leaves dashed gaps), and
// Windows font linking supplies the globe's braille dots.
func UseConsoleFont() {
	type coord struct{ X, Y int16 }
	type fontInfoEx struct {
		Size       uint32
		Font       uint32
		FontSize   coord
		FontFamily uint32
		FontWeight uint32
		FaceName   [32]uint16
	}
	f := fontInfoEx{FontSize: coord{0, 18}, FontFamily: 54, FontWeight: 400}
	f.Size = uint32(unsafe.Sizeof(f))
	copy(f.FaceName[:], windows.StringToUTF16("Consolas"))
	procSetFont.Call(uintptr(windows.Stdout), 0, uintptr(unsafe.Pointer(&f)))
}

// NoQuickEdit turns off the classic console's QuickEdit mode, which turns
// mouse clicks into text selection (a white block) instead of passing them
// to the program.
func NoQuickEdit() {
	h := windows.Handle(os.Stdin.Fd())
	var mode uint32
	if windows.GetConsoleMode(h, &mode) != nil {
		return
	}
	const quickEdit, extended = 0x0040, 0x0080
	_ = windows.SetConsoleMode(h, mode&^quickEdit|extended)
}
