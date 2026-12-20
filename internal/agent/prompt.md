Write a Tether agent add-on manifest (JSON) for the coding CLI I want to use.

## Rules

1. **Read-only discovery only.** You may run read-only commands such as `which <cli>`, `<cli> --version`, and `<cli> --help` (or `<adapter> --help`) to inspect what is installed. Never install packages, log in, change settings or config files, or start a real chat session.
2. **Only protocol `"acp"` is supported today.** Do not use `"claude"` or `"command"`.
3. **Check the ACP registry.** Look the CLI up at https://agentclientprotocol.com/get-started/registry — many CLIs speak ACP through a separate adapter binary (for example, `opencode acp`, `gemini --experimental-acp`, or an `*-acp` npm package) rather than directly.
4. **Never guess.** If a detail cannot be verified from `--help`, `--version`, or the registry, ask me instead of guessing.
5. **Keep approvals and sandboxing intact.** Never put a flag or option in `command.args` that disables tool approvals or sandboxing (such as `--yolo`, `--dangerously-skip-permissions`, or `--full-access`).
6. **No extra fields.** Only use fields defined in the manifest format below; unknown fields are rejected by Tether.

## Questions to ask me (skip any you already answered from read-only checks)

- Which CLI do you want to add, and how is it started?
- Does it have a built-in ACP mode, or does it use a separate ACP adapter binary?
- Can it resume an existing chat session?
- Which models do you use with it, and through which provider? (Tools like Kilo or OpenCode can run Claude, GPT, DeepSeek, or local models depending on your setup.)
- What modes and thinking/reasoning levels does it support, and which mode skips approvals (so we can list it in `neverOffer`)?
- Does it ask for confirmation before running tools?
- Does it support image attachments and slash commands?
- Does it require a login or API key to be configured first (if so, mention it in `notes`)?

## Manifest format

- `format` (required): must be `1`.
- `id` (required): lowercase letters, digits, hyphens (`^[a-z0-9][a-z0-9-]{0,39}$`). Must not be `claude`, `codex`, or `antigravity`.
- `name` (required): display name, 1 to 60 characters.
- `icon` (optional): icon identifier matching `^[a-z0-9][a-z0-9-]{0,39}$`.
- `protocol` (required): `"acp"`.
- `command` (required):
  - `name` (required): bare program name (e.g. `"opencode"`) or absolute path.
  - `args` (optional): array of startup arguments (no shell metacharacters `$(`, `;`, `|`, `&`, `` ` ``, `>`, `<`).
  - `versionArgs` (optional): e.g. `["--version"]`.
  - `needs` (optional): additional bare program names or absolute paths required on `PATH`.
  - `installHelp` (optional): `https://` URL with installation instructions.
- `environment` (optional):
  - `set` (optional): object of `NAME: value` pairs (cannot set `PATH`, `HOME`, `NODE_OPTIONS`, `DYLD_*`, `LD_*`, or `*_PROXY`).
  - `remove` (optional): array of environment variable names to unset.
- `features` (required): object with any of:
  - `chat`: `{"streaming": true}`
  - `images`: `{"types": ["image/png", "image/jpeg"], "maxCount": 4, "maxMegabytes": 5}`
  - `stop`: `true` or `false`
  - `resume`: `true` or `false`
  - `fileMentions`: `true` or `false`
  - `permissions`: `{"alwaysAllow": false}`
  - `questions`: `true` or `false`
  - `plans`: `true` or `false`
  - `history`: `{"from": "agent"}` or `{"from": "file"}`
  - `models`, `effort`, `modes`, `commands`: `{"from": "agent", "label": "...", "neverOffer": [...], "hide": [...]}` (or `"from": "file"` with a non-empty `choices` array of `{"id": "...", "label": "...", "description": "..."}`; any choice id in `neverOffer` must not appear in `choices`).
- `notes` (optional): short setup note shown to the user (e.g. required login or API key).

## Complete example

```json
{
  "format": 1,
  "id": "opencode",
  "name": "OpenCode",
  "icon": "opencode",
  "protocol": "acp",
  "command": {
    "name": "opencode",
    "args": ["acp"],
    "versionArgs": ["--version"],
    "installHelp": "https://opencode.ai/docs"
  },
  "features": {
    "chat": {
      "streaming": true
    },
    "images": {
      "types": ["image/png", "image/jpeg"],
      "maxCount": 4,
      "maxMegabytes": 5
    },
    "stop": true,
    "resume": true,
    "models": {
      "from": "agent"
    },
    "modes": {
      "from": "agent",
      "neverOffer": ["yolo", "bypass"]
    },
    "effort": {
      "from": "agent",
      "label": "Thinking"
    },
    "commands": {
      "from": "agent"
    },
    "permissions": {
      "alwaysAllow": false
    }
  },
  "notes": "Requires an API key or provider login configured in OpenCode."
}
```

## Finishing up

Save the manifest to a `.json` file and tell me to verify it with:

```sh
tether addon check <file>
```

and then upload it in **Settings > Add-ons** on the computer.
