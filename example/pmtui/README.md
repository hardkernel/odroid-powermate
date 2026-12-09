# PMTUI

![pmtui.png](../../img/pmtui.png)

`pmtui` is a terminal client for the PowerMate HTTP and WebSocket APIs.

The TUI provides:

- Live VIN, MAIN, and USB voltage/current/power
- Bounded Braille-rendered voltage, current, and power line graphs
- MAIN and USB output control
- Confirmed Power and Reset actions
- PowerMate event viewing with a fixed 500-line history
- Runtime diagnostics, including Wi-Fi reconnect details, refreshed only while
  the Debug tab is active
- CSV recording with immediate flush and exclusive file creation
- A raw host-terminal UART session with keyboard and paste input
- UART screen clearing, bounded raw log saving, and baud-rate selection
- Automatic status/UART WebSocket reconnect and HTTP reauthentication
- WebSocket heartbeat detection for silent or half-open server connections
- A keyboard-oriented Settings page for Wi-Fi provisioning, DHCP/static
  addressing, AP/STA mode, current limits, API credentials, UART baud rate,
  sensor period, output-state restoration, and reboot

## Requirements

- Go 1.26 or later
- Network access to the PowerMate HTTP server

## Run

From this directory:

```sh
go run . -host 192.168.4.1
```

The repository CMake project also provides a standalone `pmtui` target:

```sh
cmake --build build --target pmtui
```

Run this command from the repository root after configuring the normal
ESP-IDF build directory. The resulting host binary is written to
`build/pmtui`.

The program always starts with a TUI login screen. `-host` and `-id` set the
initial values shown on that screen:

```sh
go run . -host 192.168.4.1 -id admin
```

The login screen also lists the PowerMates that answer an mDNS query on the local
network (`_powermate._tcp`, same subnet only) with their address, host name
(`odroid-pm-<last two MAC bytes>`) and firmware. Press `Ctrl+N`/`Ctrl+P` to copy one
into the Host field and `F5` to search again. Nothing is filled in until you pick one.

The password is accepted only by the masked field on the login screen. It
cannot be supplied as a command-line argument or environment variable.

Use `-uart` to open the raw UART terminal immediately after a successful
login:

```sh
go run . -host 192.168.4.1 -id admin -uart
```

## Keys

| Key | Action                          |
|-----|---------------------------------|
| `1` | Dashboard                       |
| `2` | Events                          |
| `3` | Runtime diagnostics             |
| `4` | UART stream                     |
| `5` | Settings                        |
| `m` | Toggle MAIN output              |
| `u` | Toggle USB output               |
| `p` | Power action, with confirmation |
| `x` | Reset action, with confirmation |
| `c` | Start or stop CSV recording     |
| `l` | Toggle graph layout              |
| `r` | Refresh the current page        |
| `q` | Quit                            |

On the Settings page, use `Tab`/`Shift+Tab` to move between Wi-Fi, Network,
AP Mode, Limits, User, and Device groups. Use `Up`/`Down` to select a row,
`Left`/`Right` to change choices, and `Enter` to edit. Press `a` to apply the
current group (`Connect` in the Wi-Fi group), `s` in the Wi-Fi group to scan
for access points, and `r` to reload settings from the device. Password fields
are masked and are never accepted through command-line arguments.

Selecting `UART baud rate` with `Enter` opens a submenu containing every
supported baud rate. Select one with `Up`/`Down` and `Enter`, then press `a`
on the Device group to apply it.

Wi-Fi credentials, address mode, AP/STA mode, API credentials, and reboot use
a confirmation screen because they can interrupt the current connection.
The firmware API does not return stored Wi-Fi or AP passwords, so those fields
start empty. It also does not return the configured AP SSID; enter the intended
SSID before applying APSTA mode.

The UART WebSocket is connected while the UART terminal or its `Ctrl+T` menu is
active.
Bubble Tea temporarily releases the terminal and the UART WebSocket is then
connected directly to the host terminal's raw stdin/stdout. UART data does not
pass through the Bubble Tea update or rendering loop.

Normal characters, control keys, cursor/function-key sequences, bracketed
paste, ANSI/VT output, target mouse reporting, native host scrollback, and
native drag/copy therefore behave as they do in a normal serial terminal.
Target applications such as `htop`, `vim`, and `vttest` control the outer
terminal directly.

Press `Ctrl+T` to leave the raw session and open the Bubble Tea UART menu for
output control, Power/Reset actions, changing the baud rate, clearing/saving
the local UART buffer, leaving the terminal, or quitting the program. Press
`t` (or `Ctrl+T` again) from the menu to reconnect and send a literal `Ctrl+T`
(`0x14`) to the target. Press `g` or `Esc` to reconnect without sending it.
Press `m` or `u` to toggle the corresponding output and immediately resume the
raw UART terminal.

The UART menu's `c` action clears both the visible terminal and the host
terminal's scrollback. A `clear` command executed on the target only clears
scrollback when the target emits the corresponding ANSI `CSI 3 J` sequence.

While the menu is visible, incoming UART data is kept in a bounded pending
buffer and parsed by `github.com/charmbracelet/x/vt` as shadow state. Resuming
the raw session restores alternate-screen, cursor, mouse, and bracketed-paste
state before direct streaming continues. `x/vt` is not on the active UART
rendering path.

The raw UART transport still has no PTY `SIGWINCH` channel, so resizing the
local window cannot asynchronously tell the target its new terminal size. The
local raw receive log retains at most 256 KiB, and at most 1 MiB of raw output
is held while the UART menu is visible.

On the Events page, press `e` to clear the events held by this TUI. This does
not modify event state on the PowerMate.

The Dashboard has separate voltage, current, and power graphs. Each graph
retains the latest 600 samples for VIN, MAIN, and USB and uses its own shared
step-wise scale. VIN, MAIN, and USB use separate Braille line plots within each
metric panel, avoiding color and visibility conflicts while preserving direct
value comparison. Unicode Braille cells provide a 2x4 logical pixel grid per
terminal cell. Each channel plot has a left Y-axis using the metric's shared
scale. All layouts use compact axis marks and show the shared numeric range once
in the panel title. Channel colors follow the WebUI light and dark palettes
based on the terminal background. Press `l` to switch between horizontal and
vertically stacked metric panels. Vertically stacked panels stretch the
available history across the terminal width. Horizontal panels show the current
VIN, MAIN, and USB values in a one-line legend below the plots. Plot height
grows in three-row steps so all three channels always receive equal space.

CSV files are created in the current directory with names such as
`powermate_20260728_143000.csv`. Existing files are never overwritten.

## Protocol note

The status WebSocket uses the wire format defined by
`../../proto/status.proto`. This client decodes only the fields used by the
current TUI and safely skips unknown fields. When the firmware protocol changes,
update `protocol.go` together with the `.proto` definition.

## License

[Apache-2.0](LICENSE)

## HTTPS

pmtui finds out by itself whether the PowerMate serves HTTP or HTTPS: before logging in it
asks the device without credentials, and uses `https://`/`wss://` when the device redirects
there. You can also type `https://` in the Host field; PowerMates found on the network with
HTTPS on are marked `https` and picked with their `https://` address.

The PowerMate's certificate (usually self-signed) is accepted as it is: the traffic is
encrypted, but which device answers is not checked. To check it, start pmtui with
`-fingerprint AB:CD:...` (the SHA-256 in Settings > TLS of the PowerMate web UI). A
different certificate is then refused at login with a `Pin this certificate instead? [y/N]`
prompt; a certificate pinned there is saved in `~/.config/pmtui/known_certs.json`.
A pinned PowerMate that answers over plain HTTP (HTTPS turned off, settings reset, or
another machine at its address) is refused before the password is sent, with a
`Forget the pin and log in over plain HTTP? [y/N]` prompt; the pin is removed only after
that login succeeds.
