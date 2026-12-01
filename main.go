// Command mullsocks gives each chosen program its own Mullvad SOCKS5 exit,
// on top of an already-connected Mullvad VPN.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/blockdev2/mullsocks/internal/app"
	"github.com/blockdev2/mullsocks/internal/tui"
	"github.com/blockdev2/mullsocks/internal/ui"
	"golang.org/x/term"
)

var version = "dev"

const usage = `mullsocks %s — give each program its own Mullvad SOCKS5 exit

Interface:
  mullsocks            (or: mullsocks tui)   interactive terminal interface

Programs:
  mullsocks app add PATH [--name N] [--exit SERVER] [--method auto|firefox|chromium|env|none]
                         [--args "..."] [--allow-udp]
  mullsocks app list | app remove NAME
  mullsocks launch NAME [--dry-run] [--force] [--no-verify]
  mullsocks verify [NAME] [--details] [--json]

Windows proxy (every program that follows the system proxy setting):
  mullsocks system on [--exit COUNTRY|CITY|SERVER] | off | status
  mullsocks system exit COUNTRY|CITY|SERVER

Engine:
  mullsocks start [--dry-run] | stop | restart | status [--json]
  mullsocks restore            emergency: give Windows its own proxy settings back

Other:
  mullsocks countries [filter]               countries/cities usable as --exit (de, de-fra)
  mullsocks servers [filter]                 individual SOCKS5 servers
  mullsocks shortcut                         desktop/Start menu shortcut with the cat icon
  mullsocks config [show | set KEY VALUE | path]

PATH may contain one '*' (e.g. %%LOCALAPPDATA%%\Discord\app-*\Discord.exe).
`

func main() {
	if len(os.Args) < 2 {
		if term.IsTerminal(int(os.Stdout.Fd())) {
			if err := tui.Run(); err != nil {
				fail(err)
			}
			return
		}
		fmt.Printf(usage, version)
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	if cmd == "app" || cmd == "system" { // "app add ..." -> sub-command plus its flags
		if len(args) == 0 && cmd == "system" {
			args = []string{"status"}
		}
		if len(args) == 0 {
			fail(fmt.Errorf("usage: app add|list|remove"))
		}
		cmd, args = cmd+" "+args[0], args[1:]
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "show without running")
	asJSON := fs.Bool("json", false, "JSON output")
	details := fs.Bool("details", false, "show destinations of connections outside the proxy")
	force := fs.Bool("force", false, "launch even if the program is already running")
	noVerify := fs.Bool("no-verify", false, "do not verify after launching")
	var af app.AddFlags
	fs.StringVar(&af.Name, "name", "", "program name")
	fs.StringVar(&af.Exit, "exit", "", "exit: country (de), city (de-fra) or server (de-fra-wg-socks5-001)")
	fs.StringVar(&af.Method, "method", "", "auto, firefox, chromium, env or none")
	fs.StringVar(&af.Args, "args", "", "extra program arguments")
	fs.BoolVar(&af.AllowUDP, "allow-udp", false, "allow UDP (voice/video) OUTSIDE the proxy, over the VPN")
	// Allow flags after positional arguments (app add PATH --exit X).
	pos, err := parse(fs, args)
	if err != nil {
		os.Exit(2)
	}
	arg := func(i int) string {
		if i < len(pos) {
			return pos[i]
		}
		return ""
	}

	switch cmd {
	case "start":
		err = app.Start(*dry)
	case "stop":
		err = app.Stop()
	case "restart":
		err = app.Restart()
	case "status":
		err = app.Status(*asJSON)
	case "app add":
		if arg(0) == "" {
			fail(fmt.Errorf("usage: app add PATH [--exit SERVER]"))
		}
		err = app.AppAdd(arg(0), af)
	case "app list":
		err = app.AppList(*asJSON)
	case "app remove":
		err = app.AppRemove(arg(0))
	case "launch":
		err = app.Launch(arg(0), *dry, *force, *noVerify)
	case "verify":
		err = app.Verify(arg(0), *details, *asJSON)
	case "servers":
		err = app.Servers(arg(0))
	case "countries":
		err = app.Countries(arg(0))
	case "system on":
		on := true
		err = app.SystemSet(&on, af.Exit)
	case "system off":
		off := false
		err = app.SystemSet(&off, "")
	case "system exit":
		if arg(0) == "" {
			fail(fmt.Errorf("usage: system exit COUNTRY|CITY|SERVER"))
		}
		err = app.SystemSet(nil, arg(0))
	case "system status":
		err = app.SystemStatus()
	case "restore":
		err = app.Restore()
	case "config":
		err = app.ConfigCmd(pos)
	case "tui":
		err = tui.Run()
	case "shortcut":
		err = app.Shortcut()
	case "run": // hidden: the background engine process
		err = app.Daemon()
	case "version", "--version", "-v":
		fmt.Println(version)
	case "help", "-h", "--help":
		fmt.Printf(usage, version)
	default:
		fmt.Printf(usage, version)
		os.Exit(2)
	}
	if err != nil {
		fail(err)
	}
}

// parse lets flags and positional arguments come in any order.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func fail(err error) {
	ui.Fail("%v", err)
	os.Exit(1)
}
