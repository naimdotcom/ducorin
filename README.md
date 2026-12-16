# Tether

> Working name; it will change before release.

See and control your Claude Code sessions from your phone, and get notified when Claude finishes or needs permission. It's a small menu bar / system tray app that serves a mobile web app (PWA) over Tailscale.

**Status:** early skeleton. Not usable yet.

## Build

Needs Go 1.23+ and Node 22+ (Node only to build; the result is a single binary).

```sh
make build      # builds the UI, then bin/tether with the UI embedded
./bin/tether    # http://127.0.0.1:7878
```

Development with hot reload: run `go run ./cmd/tether` in one terminal and `make dev` in another, then open http://localhost:5173.

## Layout

- `cmd/tether/`: entry point
- `internal/`: Go packages (`server/` for now)
- `web/`: React + TypeScript + Vite UI, embedded into the binary via `web/embed.go`
- `config.example.json`: example settings. Real config and secrets live outside the repo, in `~/Library/Application Support/Tether/` (macOS) or `%APPDATA%\Tether\` (Windows).

## License

[PolyForm Noncommercial 1.0.0](LICENSE): free to use and modify for any noncommercial purpose; no commercial use or resale.

Required Notice: Copyright (c) 2026 the Tether contributors
