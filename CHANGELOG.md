# Changelog

All notable changes to Ducorin are written here. Versions follow [Semantic Versioning](https://semver.org): see [CONTRIBUTING.md](CONTRIBUTING.md#versions-and-releases).

## [Unreleased]

## [1.0.1] - 2026-12-21

### Fixed

- **The Mac app opens on macOS 12 Monterey and later again.** The 1.0.0 download was built on macOS 26 and refused to open on any older macOS, such as Sequoia 15.

### Changed

- Release files no longer have the version in their names (for example `Ducorin-macos.zip`), so download links always fetch the newest version.
- The Mac app now says it needs macOS 12 Monterey or later (it said 11, but the Go version it is built with needs 12).

## [1.0.0] - 2026-12-21

The first public release.

### Added

- **Menu bar / system tray app** with server start/stop, local and phone URL shortcuts, Keep Awake (macOS), and Launch at Login (macOS `.app`).
- **Demo mode (`--demo`)** with sample projects, sessions, git changes, usage data, and an interactive permission request.
- **Authentication & security:** First-run local setup, login with a password or an authenticator code, login lockout, active session management, QR code pairing, host-header check, and same-origin protection.
- **Tailscale & HTTPS:** Automatic Tailscale IPv4 binding, Tailscale `*.ts.net` HTTPS certificate support, and HTTP-to-HTTPS redirect on Tailscale.
- **Live sessions & transcripts:** Project and session lists, real-time transcript streaming, and detection of sessions running in VS Code or a terminal via Claude Code hooks.
- **Remote permissions:** Approve or deny tool permission requests and `AskUserQuestion` prompts from your phone or from macOS notifications.
- **Chat composer & controls:** Start new chats, send and queue messages, attach images, use `@` file mentions and `/` commands, switch model/effort/permission mode, interrupt running sessions, and dictate with voice (Browser Web Speech API or optional on-device Whistle WebAssembly model).
- **Side drawer:** On a phone, a menu button opens a drawer with plan limits, links to the main pages, and every project with its chats, git changes, and new chat.
- **Organization & search:** Pin and archive chats, manage saved prompt templates, and search across all projects or inside one. Each chat shows and continues with the last model, permission mode, and effort it used, whether chosen in Ducorin, VS Code, or a terminal.
- **Git changes:** Every repository inside a project (up to three folders deep) with its branch status and file diffs; commit selected files per repository within `allowedRoots`, with an optional message written by Claude Haiku.
- **Usage & cost estimates:** Track token usage, daily API-price estimates (today, 7 days, 30 days), and plan limits.
- **Notifications:** Web Push notifications (with quiet hours and per-project muting) and native macOS notifications.
- **Approval history & diagnostics:** View past permission decisions and run built-in checks for Tailscale, HTTPS, notifications, Claude Code hooks, and redacted logs.
- **Themes:** Light, dark, and system themes, plus colorblind, ANSI, Catppuccin (Mocha, Macchiato, Latte), and Tokyo Night variants.
- **Several coding agents (add-ons):** Claude Code, Codex, and Antigravity come built in. Any other coding CLI can be added with one JSON manifest that uses the `acp` or `command` protocol. Agents that speak ACP can ask your phone before running tools.
- **Add-ons settings:** Add an agent from a manifest file, turn agents on or off, remove and restore them, and copy a ready-made prompt that has your own AI write the manifest. See [docs/addons/make-an-agent-addon.md](docs/addons/make-an-agent-addon.md).
- **`ducorin addon check <file>`** validates an add-on manifest from the command line.
- **Chats per agent:** Each chat stays with the agent that started it and is labelled with it. New chat lets you pick the agent, and the model, effort, and permission-mode controls show only what that agent supports. Agents that are off or not installed, and having no agent at all, each get a clear message.
- **Projects from Ducorin:** Add a project folder from Ducorin itself, and copy in Codex and Antigravity chats that were started outside Ducorin.
- **Message queue and Stop all:** Messages sent while an agent is busy wait in a queue: send the next one now, remove one, or clear them all. One button stops every running agent.
- **Plan review:** Plans an agent submits for approval (`ExitPlanMode`) open as a readable plan that you can approve or reject.
- **Claude Code hooks from Settings:** Connect or disconnect the hooks that tell Ducorin when Claude needs you, and follow a setup checklist.
- **Git branches and history:** List and switch branches; fetch, pull, and push; browse the commit graph and commit details; stage, unstage, and discard files; and stash or pop changes.
- **Waiting page and navigation:** A Waiting page lists every request across projects. Phones get a bottom tab bar (Projects, Waiting, Changes, Usage, More), and wide screens get a sidebar with a chat list.
- **Security settings:** See signed-in devices and sign out one or all of the others. Change your password, and reset the authenticator from the computer that runs Ducorin.
- **API additions for the redesign:** Projects list the agents with chats in them, pending requests carry their agent and chat title, diagnostics include the computer's name, approval history includes the agent, and `PUT /api/permissions/{id}/draft` keeps unfinished answers to a question set.
- **Windows and Linux builds** (`make windows`, `make linux`), a `--port` flag, and one-time login links for the local computer.
- **Phone preview of dev servers:** Type the port of a dev server running on your computer and open it on your phone over Tailscale HTTPS, behind your Ducorin login. Ducorin does not list the computer's open ports.
- **Login options and passkeys:** Choose which login factors are required, and sign in with a passkey.
- **Scheduled runs:** Run prompts on a schedule, with daily usage limits.
- **Permission auto-rules:** Rules that answer some permission requests for you (off by default).
- **Custom themes:** Ocean theme, and your own themes loaded from a themes folder.
- **Updates without cutting off a reply:** A newly installed version waits until no chat is busy, then restarts.
- **Release builds** for macOS (one app for Apple silicon and Intel), Windows and Linux, published by GitHub Actions when a version tag is pushed.

### Changed

- **New name:** Tether is now Ducorin, with a new logo and app icons.
- **Redesign v2:** Four tabs on the phone (Home, Waiting, Changes, You), a colour tile for each agent, and one look for needs you, working, and idle everywhere. The chat composer is a single row, with model, effort, and mode in one Chat settings sheet. Questions from agents are answered one at a time with a progress bar and a review screen, and can be saved for later. Changes, Usage, Settings (now split into pages), Agents, Search, Approval history, Diagnostics, Setup, Login, and Connect are all rebuilt.
- **Ember themes:** New warm Ember Dark and Ember Light themes are the default; Auto picks between them. Claude Code's own colours are still under More themes as Claude Dark and Claude Light.
- **License:** Ducorin is now open source under the Apache License 2.0.
- **New look:** New palette, fonts, header, drawer, and empty and loading states across projects, chats, new chat, git, usage, search, history, Waiting, and Settings.
- **Chat composer:** The input stays wide, `@` files and saved prompts sit on the chips row, and the mic is inside the input.
- Live updates now follow the chat folders of every agent, not only Claude Code's.

### Fixed

- The chat page no longer scrolls sideways: long tool titles are cut short with an ellipsis.
- Chat timestamps in the session list read the correct field.
- Stopping the server no longer holds a lock while waiting for open requests.
