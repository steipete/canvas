# Changelog

## Unreleased

## 0.2.3 - 2026-12-22

**Highlights:** Previews now show the latest edit after two quick saves. An empty `--selector` now returns an error instead of capturing the whole viewport.

- Refresh changed pages and assets even when two saves occur within the same second.
- Reject blank screenshot, browser, session, navigation and DOM targets before accessing the session. Omit `--selector` for a viewport capture.
- Reject negative `dom all --limit` values instead of returning all matches.
- Update the Chromium protocol bindings to cdproto 0.162.5.

## 0.2.2 - 2026-12-21

**Highlights:** Keep `canvas status` responsive during long page actions, preserve sessions when shutdown fails, and fix security vulnerabilities in WebSocket handling and the Go standard library.

- Keep status responsive during long page actions and stop the newly launched daemon and browser process group after startup times out. Thanks @SebTardif.
- Keep the saved session if shutdown fails or another daemon replaces it during stop. A failed restart now reports the error before launching a replacement.
- Honor `--app=false` and `--stealth=false` when starting Canvas in the background.
- Update WebSocket and system dependencies and build with Go 1.27.5 to fix reachable WebSocket and standard-library vulnerabilities; retain the Go 1.26 minimum.

## 0.2.1 - 2026-11-15

**Highlights:** Preserve live browser sessions, honor long DOM waits, and build with patched Go standard-library security fixes.

- Preserve live or unresponsive sessions, recover dead control sockets, and honor DOM waits over 30 seconds. Thanks @SebTardif.
- Refuse foreground replacement of a live session and keep its control socket on port-bind failure. Thanks @SebTardif.
- Build with Go 1.27.4 for patched standard-library security fixes and update WebSocket and system dependencies.

## 0.2.0 - 2026-10-23

**Highlights:** Fix reachable GO-2026-6809 in certificate verification with Go 1.27.3, stop blocked browser calls promptly, and require macOS 13 or later.

- Use Go 1.27.3 for CI and releases to fix reachable GO-2026-6809 in certificate verification; retain the Go 1.26 source minimum. New builds require macOS 13 or later. Add safe release dry runs through the updated shared workflow.
- Stop blocked browser calls promptly and keep replacement sessions and Unix sockets intact during restart. Thanks @SebTardif.
- Move macOS CI to Xcode 27 runners and verify release binaries on both Apple Silicon and Intel under Rosetta.

## 0.1.0 - 2026-09-13

**Highlights:** DOM commands now accept `--mode`, and `dom type --clear` correctly clears inputs and textareas.

- Fixed `dom type --clear` writing `undefined` instead of clearing inputs and textareas with current browser dependencies.
- Fixed documented `dom` subcommands rejecting the `--mode` flag.
- Updated the preferred/release Go toolchain to 1.26.8 and CI to 1.27.1, retaining Go 1.26 source compatibility and macOS 12 release support.
- Updated browser automation, file watching, Go 1.26 toolchain, and GitHub Actions dependencies.
