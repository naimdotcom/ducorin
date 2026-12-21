<p align="center"><img src="packaging/icons/ducorin.svg" width="96" alt="Ducorin logo"></p>

<h1 align="center">Ducorin</h1>

<p align="center">Made by <a href="https://github.com/naimdotcom">Naim AK (@naimdotcom)</a></p>

See and control your Claude Code sessions from your phone, and get notified when Claude finishes or needs permission.

Ducorin is a small menu bar / system tray app that runs on your computer and serves a mobile web app (PWA) over your own Tailscale network.

## Install

<p align="center">
  <a href="https://github.com/naimdotcom/ducorin/releases/latest/download/Ducorin-macos.zip"><img src="https://img.shields.io/badge/Download_for-macOS-1f1f1f?style=for-the-badge" alt="Download for macOS"></a>
  <a href="https://github.com/naimdotcom/ducorin/releases/latest/download/Ducorin-windows-amd64.zip"><img src="https://img.shields.io/badge/Download_for-Windows-1f1f1f?style=for-the-badge" alt="Download for Windows"></a>
  <a href="https://github.com/naimdotcom/ducorin/releases/latest/download/Ducorin-linux-amd64.tar.gz"><img src="https://img.shields.io/badge/Download_for-Linux-1f1f1f?style=for-the-badge" alt="Download for Linux"></a>
</p>

The buttons always download the latest version. Every file is also on the [Releases](https://github.com/naimdotcom/ducorin/releases/latest) page:

| Computer | File |
| --- | --- |
| Mac (Apple silicon or Intel, macOS 12 Monterey or later) | [`Ducorin-macos.zip`](https://github.com/naimdotcom/ducorin/releases/latest/download/Ducorin-macos.zip) |
| Windows (64-bit) | [`Ducorin-windows-amd64.zip`](https://github.com/naimdotcom/ducorin/releases/latest/download/Ducorin-windows-amd64.zip) |
| Linux (64-bit Intel/AMD) | [`Ducorin-linux-amd64.tar.gz`](https://github.com/naimdotcom/ducorin/releases/latest/download/Ducorin-linux-amd64.tar.gz) |
| Linux (64-bit ARM, such as a Raspberry Pi) | [`Ducorin-linux-arm64.tar.gz`](https://github.com/naimdotcom/ducorin/releases/latest/download/Ducorin-linux-arm64.tar.gz) |

`SHA256SUMS.txt` on the Releases page lets you check that a download is complete and unchanged.

### macOS

1. Unzip the file and drag **Ducorin.app** into **Applications**.
2. Open it. macOS says it **could not verify** the app. Click **Done** (not Move to Trash).
3. Open **System Settings → Privacy & Security**, scroll down to the message about Ducorin, and click **Open Anyway**. Confirm with your password or Touch ID. You only do this once.

If you prefer the Terminal, this does the same as step 3:

```sh
xattr -dr com.apple.quarantine /Applications/Ducorin.app
```

On first run Ducorin opens `http://127.0.0.1:7878/setup` in your browser so you can set a password and pair an authenticator app.

> [!WARNING]
> **What you may run into on macOS**
> - **"Could not verify" or "unidentified developer":** Ducorin is not signed with a paid Apple Developer certificate, so macOS blocks it the first time. Steps 2 and 3 above allow it once.
> - **"You can't use this version of the application with this version of macOS":** Ducorin needs macOS 12 Monterey or later. Version 1.0.0 wrongly needed macOS 26; download the latest version instead.
> - **No window and no Dock icon:** this is normal. Ducorin lives in the **menu bar** at the top right of the screen.
> - **No notifications on the Mac:** allow them when macOS asks, or later in **System Settings → Notifications → Ducorin**.

### Windows

Unzip the file and run `ducorin.exe`. Ducorin appears in the system tray (bottom right, maybe behind the **^** arrow) and opens the setup page in your browser.

> [!WARNING]
> **What you may run into on Windows**
> - **"Windows protected your PC" (SmartScreen):** Ducorin is not signed with a paid code-signing certificate. Click **More info → Run anyway**.
> - **A firewall prompt:** Ducorin listens on your Tailscale address so your phone can reach it. Allow it on **private networks** only.
> - **Not tested on real Windows machines yet.** It builds and passes the automated checks. If something does not work, please [open an issue](https://github.com/naimdotcom/ducorin/issues).

### Linux

```sh
tar -xzf Ducorin-linux-amd64.tar.gz
./ducorin
```

> [!WARNING]
> **What you may run into on Linux**
> - **No tray icon:** the tray needs a desktop with system tray (StatusNotifier) support and D-Bus. Without it Ducorin still runs; the log says `systray error` and you open `http://127.0.0.1:7878` yourself.
> - **No browser opens on first run:** open `http://127.0.0.1:7878/setup` yourself.
> - **Lightly tested:** the release files run on Debian 12 (amd64 and arm64) in a container, without a desktop. Desktop use is not tested yet; please [open an issue](https://github.com/naimdotcom/ducorin/issues) if something breaks.

### Try it without setting anything up

Demo mode shows sample projects, chats and a permission request, without Claude Code or Tailscale:

```sh
./ducorin --demo                                          # Linux
ducorin.exe --demo                                        # Windows
/Applications/Ducorin.app/Contents/MacOS/ducorin --demo   # macOS
```

Then open [http://127.0.0.1:7879](http://127.0.0.1:7879). Use `--port` for a different port.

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

- **Claude Code** (or another supported coding agent): installed and working on your computer
- **Tailscale:** optional for local testing, required to connect from your phone

To build from source you also need **Go** 1.26+ (see [go.mod](go.mod)) and **Node.js** 22+ (see [web/package.json](web/package.json)).

## Build from source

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
| `previewPort` | integer | `port + 1` | Tailscale HTTPS port where your phone opens a dev server you type the port of in Preview. |
| `allowedRoots` | string[] | `["~/Developer"]` | Folders (and subfolders) where Ducorin may run Claude Code or read/commit git repositories. Symlinks are resolved before checking. |
| `hiddenFolders` | string[] | `[]` | Folder paths (`~/...` or absolute) or plain folder names to hide from the project list and usage analytics. |

## Platform support

| Platform | Status | Notes |
| --- | --- | --- |
| macOS | Tested | Menu bar app, Keep Awake (`caffeinate`), Launch at Login (`.app`), native notifications. |
| Linux | Builds, untested | Release files for amd64 and arm64 (`make linux` builds one locally). Not yet tested on real machines. |
| Windows | Builds, untested | Release file for amd64 (`make windows` builds one locally). Not yet tested on real machines. |

## Security

- Binds only to `127.0.0.1` and your Tailscale IPv4 address (`100.64.0.0/10`).
- Blocks unknown `Host` headers to prevent DNS rebinding, and enforces same-origin checks on state-changing requests.
- Requires a login after setup, also on the computer itself: by default a password (10+ characters) **and** an authenticator code, or a passkey. You can allow the password or the code on its own in Security settings.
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

## Versions

Ducorin uses [Semantic Versioning](https://semver.org): a version such as `1.4.2` is `MAJOR.MINOR.PATCH`.

- **PATCH** (1.4.2 → 1.4.3): bug and security fixes. Nothing you rely on changes.
- **MINOR** (1.4.2 → 1.5.0): new features. Everything that worked before still works.
- **MAJOR** (1.4.2 → 2.0.0): a change that breaks something you relied on, such as a removed setting or a changed API. The release notes say what to do.

What changed in each version is in [CHANGELOG.md](CHANGELOG.md) and on the [Releases](https://github.com/naimdotcom/ducorin/releases) page. To update, download the new release and replace the old app; your settings and data are kept outside the app (see [Configuration](#configuration-configjson)).

## Built with AI coding agents

Ducorin was built with Claude Code, and you are welcome to change it with your own coding agent (Claude Code, Codex, Cursor, or any other).

- Point your agent at [CLAUDE.md](CLAUDE.md) first: it holds the project's rules, the boundaries between the Go and web code, and the checks to run before a change is done.
- [CONTRIBUTING.md](CONTRIBUTING.md) explains how to build, test, and send a pull request.
- You stay responsible for what your agent writes: read the change, run the checks, and try it in the app before opening a pull request.

## Repository layout

- `cmd/ducorin/`: Application entry point
- `internal/`: Go packages (`agent`, `auth`, `autostart`, `browser`, `config`, `demo`, `git`, `hooks`, `network`, `notify`, `power`, `preview`, `schedule`, `secrets`, `server`, `sessions`, `speech`, `store`, `theme`, `tray`)
- `web/`: React + TypeScript + Vite UI, embedded into the Go binary via `web/embed.go`
- `packaging/`: macOS `.app` bundle metadata and the app icons (SVG sources)
- `scripts/`: `make-icons.sh` renders every icon from the SVGs; `install-app.sh` installs a local build into `/Applications`
- `docs/`: Guides for add-ons and themes
- `config.example.json`: Example configuration file

## Contributors

Thanks to everyone who has helped build Ducorin. See [CONTRIBUTING.md](CONTRIBUTING.md) to join them.

<a href="https://github.com/naimdotcom/ducorin/graphs/contributors"><img src="https://contrib.rocks/image?repo=naimdotcom/ducorin" alt="Contributors to Ducorin"></a>

## License

Ducorin is open source under the [Apache License 2.0](LICENSE). You can use, modify and distribute it for any purpose, including commercial use.

Ducorin is not affiliated with or endorsed by Anthropic or any other AI provider. It never reads, stores or sends your provider credentials: you log in to your own agent CLI, and you are responsible for following that provider's terms.
