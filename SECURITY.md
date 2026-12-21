# Security Policy

## Reporting a vulnerability

If you find a security issue in Ducorin, please report it privately using **GitHub Private Vulnerability Reporting**:

1. Go to the repository's **Security** tab on GitHub.
2. Click **Report a vulnerability**.
3. Describe what you found and how to reproduce it.

Please do not open a public GitHub issue for security vulnerabilities.

## Threat model

Ducorin runs on your own computer and gives your phone control over Claude Code and git repositories in your configured `allowedRoots`. Here is what Ducorin protects against and what it does not.

### What Ducorin protects against

- **Public internet exposure:** Ducorin listens only on `127.0.0.1` and your Tailscale IPv4 address (`100.64.0.0/10`). It never binds to `0.0.0.0` or public network interfaces.
- **DNS rebinding:** Every request is checked against known hosts (`127.0.0.1`, `localhost`, the Tailscale IP, or the Tailscale `*.ts.net` domain). Requests with other `Host` headers are rejected with `421 Misdirected Request`.
- **Cross-site request forgery (CSRF):** State-changing requests (`POST`, `PUT`, `DELETE`, etc.) are rejected if they carry a cross-site `Origin` header. Session cookies use `HttpOnly` and `SameSite=Lax` (and `Secure` over HTTPS).
- **Unauthorized remote access:** After initial local setup, API routes require an authenticated session. By default login takes both a password (minimum 10 characters) **and** a TOTP code from an authenticator app. In Security settings you can allow either one on its own instead. A passkey registered in Security settings signs in on its own, because it is bound to this site and held by your device. Five failed login attempts trigger a 15-minute lockout. Session tokens are 32 random bytes, stored as SHA-256 hashes in SQLite, and expire after 30 days of inactivity.
- **Transport eavesdropping on Tailscale:** Traffic between your phone and computer travels over Tailscale. When Tailscale HTTPS certificates are enabled, HTTP requests on the Tailscale interface are permanently redirected to HTTPS.
- **Directory traversal and symlink escapes:** Runner and git operations verify that the target folder is inside `allowedRoots` after resolving symlinks (`filepath.EvalSymlinks`).

### What Ducorin does not protect against

- **Other processes on the same computer:**
  - `POST /api/hook` is unauthenticated so Claude Code hooks can report events locally.
  - Before initial setup is complete, direct loopback requests (`127.0.0.1` without proxy headers) can access `/setup`.
  - One-time local login links (`/api/auth/local`) are used when opening Ducorin from the tray menu or desktop notifications.
  - Any local process running as your user (or able to reach `127.0.0.1:7878`) can interact with these local endpoints.
- **Secrets at rest on disk:** Your password hash, TOTP secret, and session token hashes are stored in `ducorin.db` (`0600` permissions) inside Ducorin's config directory (`0700` permissions), rather than an OS keychain or hardware-backed enclave. Anyone who can read that file as your user can read the TOTP secret.
- **Compromised devices on your tailnet:** Other devices on your Tailscale network can reach the login page, though they still need your password or a current TOTP code to sign in.
- **Malicious prompts or tool approvals:** Once you approve a tool request from your phone, Claude Code executes that action on your computer with your user permissions.

## What leaves your computer

- **Write message** on the Changes screen sends the diff of the selected files (at most 30 KB) to Claude through your own Claude Code login. Files that look like secrets (`.env*`, key and certificate files, `credentials.json`, `secrets.json`) are named but their contents are not sent. This check goes by file name only.
- **Download Whistle** fetches the speech engine and model from Hugging Face, pinned by checksum. Whistle then transcribes on your phone. The **Browser** voice engine may send audio to your browser vendor.

## Security advice

- **Complete setup right away:** Finish `/setup` on your computer immediately after launching Ducorin for the first time.
- **Keep `allowedRoots` narrow:** Only list folders where you want Claude Code and git commits to be allowed.
- **Enable Tailscale HTTPS:** Turn on MagicDNS and HTTPS Certificates in Tailscale so session cookies are marked `Secure` and Web Push works.
- **Review active sessions:** Periodically check **Settings → Security & devices** and sign out any device you no longer use.
