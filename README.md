<p align="center"><img src="packaging/icons/ducorin.svg" width="96" alt="Ducorin logo"></p>

<h1 align="center">Ducorin</h1>

<p align="center">Made by <a href="https://github.com/naimdotcom">Naim AK (@naimdotcom)</a></p>

See and control your Claude Code sessions from your phone, and get notified when Claude finishes or needs permission.

![Ducorin demo showing a permission request on the phone, tapping Yes, and Claude continuing](docs/images/demo.gif)

Ducorin is a small menu bar / system tray app that runs on your computer and serves a mobile web app (PWA) over your own Tailscale network.

## Try it in one minute

You can try Ducorin with sample data without Claude Code or Tailscale:

```sh
make build
./bin/ducorin --demo
```

Then open [http://127.0.0.1:7879](http://127.0.0.1:7879) in your browser. Use `--port` if you want a different port.

## Screenshots

| Projects | Permission request | Git changes | Usage |
| --- | --- | --- | --- |
| ![Projects list on phone](docs/images/phone-projects.png) | ![Permission approval on phone](docs/images/phone-approval.png) | ![Git changes on phone](docs/images/phone-changes.png) | ![Usage report on phone](docs/images/phone-usage.png) |

On a wide screen:

![Desktop view](docs/images/desktop.png)

## Features

- **Live sessions and transcripts:** Browse projects and read Claude Code transcripts in real time, including sessions started in VS Code or a terminal.
- **Remote approvals:** Approve or deny tool permission requests and `AskUserQuestion` prompts from your phone or from macOS notifications.
- **Full chat control:** Start new chats, send follow-up messages, queue messages while Claude is busy, attach images, use `@` file mentions and `/` commands, switch model/effort/permission mode, or stop a running session.
- **Voice dictation:** Dictate prompts directly in supported mobile and desktop browsers, or download the optional on-device Whistle WebAssembly model (by Cactus Compute, Apache-2.0) in Settings so audio never leaves your device.
- **Organize and search:** Pin or archive chats, save reusable prompt templates, and search across project names, titles, and messages.
- **Git changes:** Inspect branch status, view file diffs, and stage and commit selected files from your phone.
- **Usage tracking:** View token counts, daily API-price cost estimates (today, 7 days, 30 days), and plan limit usage.
- **Notifications:** Receive Web Push notifications on your phone (with quiet hours and per-project muting) and native notifications on macOS.
- **History and diagnostics:** Review past approval decisions and check Tailscale, HTTPS, notification, and Claude Code status in built-in diagnostics.
- **Menu bar / tray app:** Start or stop the server, open the local or phone URL, toggle Keep Awake (macOS), and toggle Launch at Login (macOS `.app`).
- **Themes:** Light, dark, and system themes.

## Why choose Ducorin

- **Self-hosted:** Runs as a single binary on your own computer.
- **Private:** Traffic stays inside your own Tailscale network (tailnet).
- **No relay server:** No third-party cloud service or account sits between your phone and your computer.
- **Works with existing workflows:** Connects via Claude Code hooks, so it works with sessions started in VS Code or a terminal as well as sessions started from your phone.

## Requirements

- **Go:** 1.26+ (see [go.mod](go.mod))
- **Node.js:** 22+ (only needed to build the web UI; see [web/package.json](web/package.json))
- **Claude Code:** Installed and working on your computer
- **Tailscale:** Optional for local testing, required to connect from your phone

## Install from source

Clone the repository and build the binary:

```sh
make build
./bin/ducorin
```

`make build` builds the React UI into `web/dist` and embeds it into `bin/ducorin`. On first run, Ducorin opens `http://127.0.0.1:7878/setup` in your browser so you can set a password and pair an authenticator app.

On macOS, you can also build a menu bar `.app` bundle (signed ad-hoc so macOS allows notifications):

```sh
make app
open bin/Ducorin.app
```

## Phone setup with Tailscale and HTTPS

1. Install [Tailscale](https://tailscale.com/) on both your computer and your phone, and sign in to the same Tailscale account.
2. In your Tailscale admin console, enable **MagicDNS** and **HTTPS Certificates**. This lets Ducorin serve `https://<machine>.<tailnet>.ts.net:7878`, which is required for Web Push notifications and secure cookies.
3. Click the Ducorin tray icon on your computer and choose **Open on phone…** (or open `/connect` locally) to view the QR code.
4. Scan the QR code with your phone and sign in with your password or an authenticator code.
5. On iOS, use Safari's **Share → Add to Home Screen** so Ducorin can send Web Push notifications as an installed PWA.
6. In **Settings → Claude Code**, connect Ducorin's hooks to `~/.claude/settings.json` (a backup is saved first).

## Configuration (`config.json`)

Ducorin stores its configuration and database outside the repository so secrets are never committed:

- **macOS:** `~/Library/Application Support/Ducorin/config.json`
- **Windows:** `%APPDATA%\Ducorin\config.json`
- **Linux:** `$XDG_CONFIG_HOME/Ducorin/config.json` (or `~/.config/Ducorin/config.json`)

See [config.example.json](config.example.json) for an example. All fields are optional:

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `port` | integer | `7878` | TCP port for both `127.0.0.1` and Tailscale (`1`–`65535`). Can also be set with `--port`. |
| `allowedRoots` | string[] | `["~/Developer"]` | Folders (and subfolders) where Ducorin may run Claude Code or read/commit git repositories. Symlinks are resolved before checking. |
| `hiddenFolders` | string[] | `[]` | Folder paths (`~/...` or absolute) or plain folder names to hide from the project list and usage analytics. |

## Platform support

| Platform | Status | Notes |
| --- | --- | --- |
| macOS | Tested | Menu bar app, Keep Awake (`caffeinate`), Launch at Login (`.app`), native notifications. |
| Linux | Compiles | Cross-compiles with `make linux`; not yet tested on real machines. |
| Windows | Compiles | Cross-compiles with `make windows`; not yet tested on real machines. |

## Security

- Binds only to `127.0.0.1` and your Tailscale IPv4 address (`100.64.0.0/10`).
- Blocks unknown `Host` headers to prevent DNS rebinding, and enforces same-origin checks on state-changing requests.
- Requires a login after setup, also on the computer itself: a password (10+ characters) **or** an authenticator code. Either one is enough.
- Enforces `allowedRoots` with symlink resolution for both Claude Code execution and git commands.

See [SECURITY.md](SECURITY.md) for the full threat model and vulnerability reporting instructions.

## Development

Run the Go backend and the Vite dev server (with hot reload on `http://localhost:5173`) in two terminals:

```sh
go run ./cmd/ducorin
```

```sh
make dev
```

Run checks before committing:

```sh
go vet ./...
go test ./...
npm --prefix web run lint
npm --prefix web run build
```

## Repository layout

- `cmd/ducorin/`: Application entry point
- `internal/`: Go packages (`auth`, `autostart`, `browser`, `config`, `demo`, `git`, `hooks`, `network`, `notify`, `power`, `runner`, `secrets`, `server`, `sessions`, `store`, `tray`)
- `web/`: React + TypeScript + Vite UI, embedded into the Go binary via `web/embed.go`
- `packaging/macos/`: macOS `.app` bundle metadata
- `docs/images/`: Screenshots and demo GIF
- `config.example.json`: Example configuration file

## Contributors

Thanks to everyone who has helped build Ducorin. See [CONTRIBUTING.md](CONTRIBUTING.md) to join them.

<a href="https://github.com/naimdotcom/ducorin/graphs/contributors"><img src="https://contrib.rocks/image?repo=naimdotcom/ducorin" alt="Contributors to Ducorin"></a>

## License

Ducorin is open source under the [Apache License 2.0](LICENSE). You can use, modify and distribute it for any purpose, including commercial use.

Ducorin is not affiliated with or endorsed by Anthropic or any other AI provider. It never reads, stores or sends your provider credentials: you log in to your own agent CLI, and you are responsible for following that provider's terms.
