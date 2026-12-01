<p align="center">
  <img src="assets/logo.png" width="180" alt="mullsocks logo: an orange cat holding a knife">
</p>

<h1 align="center">mullsocks</h1>

<p align="center">
  <b>One program, one country.</b><br>
  Give every app on Windows its own Mullvad exit, on top of the VPN you already run.
</p>

<p align="center">
  <img alt="Windows 10/11" src="https://img.shields.io/badge/Windows-10%20%7C%2011-0078D4?logo=windows&logoColor=white">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white">
  <img alt="Needs Mullvad VPN" src="https://img.shields.io/badge/needs-Mullvad%20VPN-294D73">
  <img alt="No admin rights" src="https://img.shields.io/badge/admin%20rights-not%20needed-2ea44f">
  <a href="https://github.com/blockdev2/mullsocks/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/blockdev2/mullsocks/actions/workflows/ci.yml/badge.svg"></a>
  <a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/badge/license-MIT-blue"></a>
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="#the-interface">Interface</a> ·
  <a href="#how-it-works">How it works</a> ·
  <a href="#verification">Verification</a> ·
  <a href="#safety-and-recovery">Safety</a> ·
  <a href="docs/README.pt-BR.md">Português</a>
</p>

<p align="center">
  <img src="docs/images/overview.png" alt="mullsocks interface: a braille globe with a green beacon over Buenos Aires, the list of programs and the selected program's details">
</p>

---

Mullvad runs a SOCKS5 proxy on every WireGuard server, reachable only from inside the tunnel. **mullsocks** turns that into per-program exits: Brave leaves from Buenos Aires, Discord from Santiago, Firefox from Fortaleza, and the rest of Windows from Stockholm. All of it rides inside your normal Mullvad connection.

It never touches Mullvad's settings, its firewall or its kill switch, and it never disconnects the VPN. It only reads `mullvad status` and `mullvad relay list`, and it opens ports on `127.0.0.1`.

## Highlights

- 🌍 **An exit per program.** Pick a country, a city or one exact server for each app. Different apps in the same country land on different servers, so they get different IPs.
- 🔍 **It checks its own work.** `verify` reads Windows' socket tables to prove every connection of the program goes through its proxy. It also asks Mullvad which server you exit from and which resolver answered your DNS.
- 🧭 **Finds your programs.** Start menu, desktop, Microsoft Store apps and common CLI tools appear in a searchable list. You can also browse for any `.exe`.
- 🪟 **A whole-PC default too.** Optionally point the Windows proxy setting at its own exit. Your original settings are backed up and restored exactly.
- 🔒 **Fails closed.** Each port leads only to its own exit, and the connection is bound to the Mullvad interface. If the exit or the VPN drops, the app loses its connection instead of falling back to another route.
- 🐱 **A terminal UI with a globe.** A real orthographic Earth in braille dots turns to the server you select, and a green beacon marks the spot.

## The interface

| Pick a region per program | Add a program in two clicks |
|:---:|:---:|
| <img src="docs/images/region-picker.png" alt="Region picker: countries on the left, cities and servers on the right"> | <img src="docs/images/add-program.png" alt="Add program: detected programs filtered by a search"> |
| **Countries on the left, then any server in the country, a city or one exact server.** Type to search. | **Installed programs are detected for you.** Type to filter, or browse for an `.exe`. |

<p align="center">
  <img src="docs/images/verify.png" alt="Verification results in the activity log of one program">
  <br><sub>Every program has its own activity log. Here, discord passed its checks: exit server in Santiago, DNS at that exit, every socket through its proxy.</sub>
</p>

Everything works with the keyboard or the mouse. Each button shows its shortcut, and the footer lists the keys for whatever is selected.

| key | action |
|---|---|
| `↑` `↓` | select Windows, a program or *Add program* |
| `c` | **Change Region** of the selected item |
| `o` `v` | open the program through its proxy, verify it |
| `x` | **Close all**: close every running copy, so it can reopen through the proxy |
| `m` `u` | change how the proxy is applied, allow or block UDP |
| `a` `d` | add, remove a program |
| `w` | turn the Windows proxy on or off |
| `s` `r` `V` | start or stop the engine, restart it, verify everything |
| `?` `q` | help, quit (the engine keeps running) |

> [!TIP]
> mullsocks is designed for the **classic Windows console**. It switches that console to true colour and a font that draws clean borders, and shows the cat icon on the taskbar. Run `mullsocks shortcut` once to get desktop and Start menu shortcuts that open it there. It also works in Windows Terminal.

## Quick start

**You need** Windows 10 or 11, the [Mullvad VPN app](https://mullvad.net/download) connected, and [Go](https://go.dev/dl/) 1.26 or newer to build, or a ready-made `.exe` from [Releases](https://github.com/blockdev2/mullsocks/releases).

```powershell
git clone https://github.com/blockdev2/mullsocks
cd mullsocks
.\build.ps1          # vet, test and build mullsocks.exe
.\mullsocks.exe      # opens the interface
```

<details>
<summary><b>Verify a downloaded <code>mullsocks.exe</code></b></summary>

Every release is built by [GitHub Actions](.github/workflows/release.yml) from the tagged commit and ships with `mullsocks.exe.sha256`. Put both files in one folder and compare:

```powershell
(Get-FileHash .\mullsocks.exe -Algorithm SHA256).Hash.ToLower()
Get-Content .\mullsocks.exe.sha256
```

The two hashes must be identical. The exe is not code-signed, so Windows SmartScreen may warn the first time you run it (*More info → Run anyway*). If you prefer, build it yourself from source with the steps above.
</details>

Or install it with Go:

```powershell
go install -ldflags=-checklinkname=0 github.com/blockdev2/mullsocks@latest
```

> [!NOTE]
> `-ldflags=-checklinkname=0` is required. sing-box reaches into Go runtime internals with `//go:linkname`, which the Go linker blocks by default since Go 1.23; sing-box's own releases are built with this flag. A future Go or sing-box version may change this. `build.ps1` and the CI already pass the flag.

Then, in the interface:

1. Press `a`, type part of the program's name and press Enter.
2. Choose its region and press Save.
3. Press `s` to start the engine, then `o` to open the program. It is verified automatically a few seconds later.

### From the command line

Everything in the interface is also a command, so it can be scripted.

```powershell
mullsocks countries                     # every country and city you can exit from
mullsocks app add "C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe" --exit ar
mullsocks app add "%LOCALAPPDATA%\Discord\app-*\Discord.exe" --name discord --exit cl
mullsocks launch brave                  # start the engine if needed, open, verify
mullsocks verify                        # check every program
mullsocks system on --exit se           # optional: default exit for the rest of Windows
mullsocks stop                          # stop everything, restore Windows' proxy settings
```

`--exit` accepts a country (`de`), a city (`us-nyc`), one server (`de-fra-wg-socks5-001`), or nothing for the relay you are connected to. A `*` in the path follows apps that change folder on every update, like Discord.

## How it works

```
 Brave    ─► 127.0.0.1:2084 ─┐                                    ┌─► ar-bue-wg-socks5-002  🇦🇷
 Discord  ─► 127.0.0.1:2082 ─┤  mullsocks   ═══ Mullvad tunnel ═══ ├─► cl-scl-wg-socks5-002  🇨🇱
 Firefox  ─► 127.0.0.1:2081 ─┤  (sing-box)                         ├─► br-for-wg-socks5-001  🇧🇷
 Windows  ─► 127.0.0.1:2080 ─┘                                    └─► se-sto-wg-socks5-003  🇸🇪
```

A small background engine, built on [sing-box](https://github.com/SagerNet/sing-box), listens on one local port per program. Each port forwards only to that program's Mullvad SOCKS5 server, through the Mullvad network interface. Anything it does not recognise is rejected. There is no direct route to fall back to.

Programs are pointed at their port in the way each kind of program understands:

| method | used for | how |
|---|---|---|
| `firefox` | Firefox, Firefox Developer, LibreWolf, Waterfox | a dedicated profile: SOCKS5 with remote DNS, no DoH, no QUIC, WebRTC only through the proxy |
| `chromium` | Chrome, Edge, Brave, Vivaldi, Opera, and Electron apps like Discord, Slack or VS Code | `--proxy-server`, no local DNS lookups, no QUIC, WebRTC restricted, plus proxy variables for the Node.js side of Electron. Browsers get their own profile, so your everyday browser can stay open |
| `java` | JetBrains IDEs, Minecraft, anything on a JVM | `JAVA_TOOL_OPTIONS` SOCKS settings |
| `env` | curl, git, Python, Go, Node, .NET and other CLI tools | `ALL_PROXY` / `HTTPS_PROXY` variables |
| `none` | Telegram, qBittorrent, Docker, anything with its own proxy screen | only reserves the port; you enter `127.0.0.1:PORT` yourself |

The method is detected automatically from the executable. You can override it with `m` in the interface or `--method` on the command line.

<details>
<summary><b>Why not route the whole PC through a virtual network adapter?</b></summary>

The first version did exactly that, with a TUN adapter. Real tests showed that Mullvad's firewall drops all traffic entering a second interface, and getting around that means weakening Mullvad's own protections. Proxy settings work with Mullvad's firewall instead of against it. The trade-off is that a program must accept a proxy setting: see [coverage](#what-works).
</details>

## Verification

`mullsocks verify`, or `v` in the interface, runs three independent checks per program:

1. **Exit.** A request through the program's port must reach `am.i.mullvad.net` as *SOCKS through WireGuard*, from the expected server.
2. **DNS.** Lookups through the port must be answered by Mullvad's resolver on that exit server, using Mullvad's own leak test.
3. **Program.** Windows' TCP and UDP tables are read for every process of that exact executable. Every connection is then classified:
   - **through its proxy:** ✓ ok;
   - **outside the proxy:** ✗ failure. The program ignored the setting. It still uses the VPN, but not its own exit;
   - **through another program's port:** ✗ failure;
   - **through the Windows proxy:** a warning. It is still Mullvad, just the Windows exit. Electron updaters do this;
   - **UDP outside loopback:** a warning. This is usually local discovery or WebRTC.

`launch` runs the check by itself a few seconds after opening a program. If the program was already open without the proxy, mullsocks offers to close it and reopen it properly.

## What works

| kind of program | examples | coverage |
|---|---|---|
| Firefox-based browsers | Firefox, Developer Edition, LibreWolf | ✅ TCP and DNS, WebRTC only via proxy |
| Chromium browsers | Chrome, Edge, Brave, Vivaldi, Opera | ✅ TCP and DNS, separate profile |
| Electron / CEF apps | Discord, Slack, Signal, VS Code, Spotify | ✅ TCP and DNS, including the Node.js main process |
| Java | JetBrains IDEs, Minecraft Java, Burp | ✅ every JVM TCP socket |
| CLI tools and runtimes | curl, git, Python, Go, Node, .NET | ✅ when the library honours proxy variables |
| Apps with a proxy setting | Telegram, qBittorrent, Thunderbird, Docker | ✅ with method `none` and a manual setting |
| Native apps that ignore proxies | most games, many C/C++ apps | ❌ `verify` flags them. Their traffic still uses the VPN, not a SOCKS exit |
| UDP outside browsers | games, native VoIP | ❌ almost nothing supports SOCKS5 UDP |

<details>
<summary><b>Docker example</b></summary>

```powershell
mullsocks app add docker --method none --exit de-fra-wg-socks5-002
docker run --rm -e ALL_PROXY=socks5h://host.docker.internal:2083 curlimages/curl:8.11.1 https://am.i.mullvad.net/json
```
</details>

## The Windows proxy

```powershell
mullsocks system on --exit de    # Windows' proxy setting → its own exit in Germany
mullsocks system exit us-nyc     # change region; the engine restarts by itself
mullsocks system off             # your original settings come back
```

When it is on, programs that follow Windows' proxy setting leave through the Windows exit. These include Edge and Chrome in their normal profiles, Microsoft Store apps, .NET programs and many updaters. Local addresses (`192.168.*`, `10.*`, `<local>`) stay direct, so printers and your router keep working. Programs you added keep their own exits.

## Safety and recovery

- **Mullvad is never modified.** There are no `mullvad connect`, `disconnect` or setting changes, and the firewall and kill switch are not touched.
- **No admin rights, no drivers, no routes, no DNS changes.**
- **The only system setting changed is the Windows proxy, and only while it is on.** Your values are saved first to `%LOCALAPPDATA%\mullsocks\sysproxy-backup.json` and restored exactly on `system off` or `stop`. A value that did not exist is removed again.
- **If something crashes while the Windows proxy is on,** apps that follow it lose internet instead of leaking. Nothing is undone behind your back: the next time you open mullsocks, it asks whether to **start the engine** or **restore your Windows settings** (Esc leaves it blocked). `mullsocks start` also fixes it. From a script, or if the interface will not open:

  ```powershell
  mullsocks restore
  ```

  Or turn off *Settings → Network & internet → Proxy → Use a proxy server*.

## Privacy

The log (`%LOCALAPPDATA%\mullsocks\mullsocks.log`) records only the engine's lifecycle and Mullvad's state. **Destinations and traffic content are never logged** unless you explicitly set `log_level debug` for troubleshooting. Verification sends only random tags to Mullvad's own check service.

## Limitations

- A program that ignores proxy settings cannot be forced into one without changing Mullvad's firewall. mullsocks detects it and tells you instead of pretending.
- UDP (WebRTC, QUIC) is blocked for proxied browsers and Electron apps by default, which can break voice and video calls. `u` allows it, but that UDP goes through the plain VPN, not the SOCKS exit.
- Firefox and Chromium browsers use dedicated profiles, so bookmarks and logins from your normal profile are not there.
- The `relay` exit (`10.64.0.1`) follows whichever server Mullvad is connected to. Choose a country, city or server for a fixed exit.

## Development

```powershell
go test -ldflags=-checklinkname=0 ./...
```

The tests cover:

- the generated sing-box configuration, which is validated by sing-box itself, has one exit per app and no direct route;
- **fail-closed behaviour on the real engine**: against a fake SOCKS5 exit and a fake website, traffic goes only through the exit, and with the exit down or the VPN adapter missing, nothing reaches the site directly;
- the orphaned Windows proxy after a crash, in a throwaway registry key: detection, and exact restore of your settings;
- the launch methods;
- connection classification;
- the Mullvad CLI parsers;
- the land mask;
- the whole interface, headless: key sequences, mouse clicks on real coordinates, and layouts from 80×24 up.

| path | what lives there |
|---|---|
| `internal/engine` | sing-box configuration and runtime |
| `internal/app` | commands: start/stop, apps, verify, Windows proxy |
| `internal/launcher` | how each kind of program is pointed at its port |
| `internal/procnet`, `internal/probe` | socket inspection and Mullvad's checks |
| `internal/tui`, `internal/globe` | the interface and the braille Earth |
| `scripts/` | land-mask and icon generators, screenshot helper |

The globe is drawn from [Natural Earth](https://www.naturalearthdata.com/) 1:50m land polygons (public domain), rasterised at 0.25° by `scripts/gen_landmask.py`. Server coordinates come from `mullvad relay list`.

## Credits

- [sing-box](https://github.com/SagerNet/sing-box): the proxy engine
- [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lip Gloss](https://github.com/charmbracelet/lipgloss) and [bubblezone](https://github.com/lrstanley/bubblezone): the terminal interface
- [Natural Earth](https://www.naturalearthdata.com/): the map data

## License

[MIT](LICENSE) © blockdev2

---

<sub>mullsocks is an independent project. It is not affiliated with or endorsed by Mullvad VPN AB. "Mullvad" is a trademark of its owner.</sub>
