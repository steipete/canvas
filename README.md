# canvas

Canvas serves a local directory in a dedicated Chromium tab. Use the CLI to navigate, run JavaScript, inspect or edit the DOM, and capture screenshots. The tab reloads when files change.

## Install / Build

Install the signed release on macOS or Linux with Homebrew (macOS 13 or later is required as of 0.2.0):

```sh
brew install steipete/tap/canvas
canvas --version
```

Prebuilt archives for macOS and Linux (arm64 and amd64) and `checksums.txt` are available on the [GitHub Releases page](https://github.com/steipete/canvas/releases). macOS binaries are Developer ID signed and notarized. Building from source requires the Go toolchain described below.

The source minimum remains Go 1.26, with automatic toolchain downloads enabled. Builds and CI use Go 1.27.5 or newer to include the latest standard-library security fixes. The toolchain is selected by `go.mod`; new macOS binaries require macOS 13 or later.

Build:

```sh
go build ./cmd/canvas
```

To build with the exact release toolchain:

```sh
GOTOOLCHAIN=go1.27.5 go build ./cmd/canvas
```

Version stamping (optional):

```sh
go build -ldflags "-X github.com/steipete/canvas/internal/cmd.version=$(git rev-parse --short HEAD)" ./cmd/canvas
```

For the release procedure, see [RELEASING.md](RELEASING.md).

Run the unit tests with `go test ./...`. On macOS with Chrome or Chromium installed, run `go test -race -tags=integration ./internal/browser` for the browser integration tests. CI runs both using Go 1.27.5 on `xcode-27`; release builds use the same patched toolchain from `go.mod`. CI also checks the macOS 13 minimum and runs Intel release binaries under Rosetta.

On Linux, install Chromium (on Omarchy: `omarchy pkg add chromium`). Canvas detects Chromium, Chrome, Brave, and Edge executables on `PATH`; use `--browser-bin` to select another installation. `canvas focus` supports Hyprland 0.55+ through its Lua dispatch API. Other Linux compositors can use headless mode or their window manager to focus the browser.

## Quickstart

Start a background session with a browser window. To use a regular browser window without app mode, run `canvas start --app=false`.

```sh
canvas start
```

Restart after updating Canvas. If the daemon does not confirm shutdown and its socket is still reachable, Canvas preserves the session and reports the error. Wait for the current operation to finish and retry.

```sh
canvas start --restart
```

If you prefer a short “build + start” shortcut (requires `pnpm`):

```sh
pnpm canvas
```

Show status (use `--json` for agent-friendly output):

```sh
canvas status --json
```

Get the DevTools websocket URL (useful for external CDP clients):

```sh
canvas devtools
```

Write files into the session directory (`dir` from `canvas status --json`), then navigate:

```sh
canvas goto /
canvas goto /yolo
```

DOM + JS:

```sh
# Backward-compatible shorthand (equivalent to `canvas dom query ...`)
canvas dom "#app" --mode outer_html
canvas dom "#title" --mode text

# Explicit form
canvas dom query "#app" --mode outer_html
canvas eval "document.title"
```

DOM interactions:

```sh
canvas dom all "li" --mode text
canvas dom attr "#btn" "aria-label"
canvas dom click "#btn"
canvas dom type "#search" "hello" --clear
canvas dom wait "#result" --state visible --timeout 10s
```

Screenshots:

```sh
canvas screenshot --out canvas.png
canvas screenshot --selector "#app" --out app.png
```

Stop the session (in-flight browser commands are canceled so shutdown can complete):

```sh
canvas stop
```

Omit `--selector` to capture the viewport or `--out` to generate a filename. An explicitly blank value for either flag is an error. The same rule applies to browser paths, directories, DOM selectors, modes, wait states and navigation targets. Use `--out=-capture.png` or prefix an option-like path with `./`. For `dom all`, `--limit 0` returns every match and negative limits are invalid.

## Routing model

The served directory is mapped directly to URL paths:

- `/` serves `<dir>/index.html` (or `index.htm`) if present
- `/yolo` serves `<dir>/yolo/index.html` (or `index.htm`) if present
- other paths serve files directly (e.g. `/assets/app.css` -> `<dir>/assets/app.css`)

Canvas serves local files without browser caching so reloads pick up edits made within the same second. Directory listings are not enabled.

When neither index file exists at the root, Canvas serves its built-in welcome page.

## Commands

- `canvas start`: daemonizes (writes session info under the state dir)
- `canvas serve`: foreground mode (useful for debugging); stop any existing session first
- `canvas status`: shows whether a session is running
- `canvas stop` (alias: `close`): stops server + closes controlled browser
- `canvas focus`: brings the controlled browser window to the front (macOS or Hyprland, no-op in headless)
- `canvas devtools`: prints DevTools websocket URL (or just the port)
- `canvas goto`: navigate to a path (e.g. `/yolo`) or full URL
- `canvas eval`: evaluate JavaScript
- `canvas dom`: DOM utilities (`query`, `all`, `attr`, `click`, `type`, `wait`)
- `canvas screenshot`: capture a PNG screenshot (viewport or selector)
- `canvas reload`: reload the page

## DevTools (remote debugging)

Canvas launches Chromium with remote debugging bound to `127.0.0.1` and a dedicated port (random by default; override with `--devtools-port` on `canvas start`/`canvas serve`).

- `canvas status --json` includes `devtools_port` and `devtools_ws_url`
- `canvas devtools` prints the websocket URL (preferred) or the port

## State / configuration

State is stored under the platform config dir:

- macOS: `~/Library/Application Support/canvas/`
- Linux: `$XDG_CONFIG_HOME/canvas/`, defaulting to `~/.config/canvas/`

You can override this with:

- `CANVAS_STATE_DIR=/path/to/state`

Unset the variable to use the platform default. A blank value stops the command before it reads or changes a session.

Debug logging for the browser controller:

- `CANVAS_DEBUG=1`

## Platform

Primary target is macOS (headed mode is the default).

By default, the headed browser is launched in app mode (chromeless) — disable with `--app=false`.

Canvas also applies a best-effort “stealth” configuration to reduce automation detection signals — disable with `--stealth=false`.

## Session behavior

Long DOM waits honor `--timeout` beyond 30 seconds, while status queries remain responsive. A startup timeout stops the daemon and browser process group started by that command. If `start` cannot query a saved session, it preserves it; let the current browser operation finish and retry. A missing socket is recovered automatically.
