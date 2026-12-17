# Changelog

All notable changes to Tether will be documented in this file.

## [Unreleased]

### Added

- **Menu bar / system tray app** with server start/stop, local and phone URL shortcuts, Keep Awake (macOS), and Launch at Login (macOS `.app`).
- **Demo mode (`--demo`)** with sample projects, sessions, git changes, usage data, and an interactive permission request.
- **Authentication & security:** First-run local setup, login with a password or an authenticator code, login lockout, active session management, QR code pairing, host-header check, and same-origin protection.
- **Tailscale & HTTPS:** Automatic Tailscale IPv4 binding, Tailscale `*.ts.net` HTTPS certificate support, and HTTP-to-HTTPS redirect on Tailscale.
- **Live sessions & transcripts:** Project and session lists, real-time transcript streaming, and detection of sessions running in VS Code or a terminal via Claude Code hooks.
- **Remote permissions:** Approve or deny tool permission requests and `AskUserQuestion` prompts from your phone or from macOS notifications.
- **Chat composer & controls:** Start new chats, send and queue messages, attach images, use `@` file mentions and `/` commands, switch model/effort/permission mode, interrupt running sessions, and dictate with voice (Browser Web Speech API or optional on-device Whistle WebAssembly model).
- **Side drawer:** On a phone, a menu button opens a drawer with plan limits, links to the main pages, and every project with its chats, git changes, and new chat.
- **Organization & search:** Pin and archive chats, manage saved prompt templates, and search across all projects or inside one. Each chat shows and continues with the last model, permission mode, and effort it used, whether chosen in Tether, VS Code, or a terminal.
- **Git changes:** Every repository inside a project (up to three folders deep) with its branch status and file diffs; commit selected files per repository within `allowedRoots`, with an optional message written by Claude Haiku.
- **Usage & cost estimates:** Track token usage, daily API-price estimates (today, 7 days, 30 days), and plan limits.
- **Notifications:** Web Push notifications (with quiet hours and per-project muting) and native macOS notifications.
- **Approval history & diagnostics:** View past permission decisions and run built-in checks for Tailscale, HTTPS, notifications, Claude Code hooks, and redacted logs.
- **Themes:** Light, dark, and system themes.
