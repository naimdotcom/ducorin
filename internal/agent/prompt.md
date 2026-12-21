Write a Ducorin agent add-on manifest (JSON) for the coding CLI I want to use.

## Rules

1. **Read-only discovery only.** You may run read-only commands such as `which <cli>`, `<cli> --version`, and `<cli> --help` (or `<adapter> --help`) to inspect what is installed. Never install packages, log in, change settings or config files, or start a real chat session.
2. **Prefer protocol `"acp"`.** Use `"command"` only when the CLI has no ACP mode and no adapter: it cannot ask me before running tools, show tool calls or take pictures. Never use `"claude"`.
3. **Check the ACP registry.** Look the CLI up at https://agentclientprotocol.com/get-started/registry — many CLIs speak ACP through a separate adapter binary (for example, `opencode acp`, `gemini --acp`, or an `*-acp` npm package) rather than directly.
4. **Never guess.** If a detail cannot be verified from `--help`, `--version`, or the registry, ask me instead of guessing.
5. **Keep approvals and sandboxing intact.** Never put a flag or option in `command.args` that disables tool approvals or sandboxing (such as `--yolo`, `--dangerously-skip-permissions`, or `--full-access`).
6. **No extra fields.** Only use fields defined in the manifest format below; unknown fields are rejected by Ducorin.

## Questions to ask me (skip any you already answered from read-only checks)

- Which CLI do you want to add, and how is it started?
- Does it have a built-in ACP mode, or does it use a separate ACP adapter binary?
- Can it resume an existing chat session?
- Which models do you use with it, and through which provider? (Tools like Kilo or OpenCode can run Claude, GPT, DeepSeek, or local models depending on your setup.)
- What modes and thinking/reasoning levels does it support, and which mode skips approvals (so we can list it in `neverOffer`)?
- Does it ask for confirmation before running tools?
- Without ACP: how do I run one message without the interactive screen, is the answer printed as it arrives, and can a later run continue the same chat with an ID that I choose?
- Does it support image attachments and slash commands?
- Does it require a login or API key to be configured first (if so, mention it in `notes`)?

## Manifest format

- `format` (required): must be `1`.
- `id` (required): lowercase letters, digits, hyphens (`^[a-z0-9][a-z0-9-]{0,39}$`). Must not be `claude`, `codex`, or `antigravity`.
- `name` (required): display name, 1 to 60 characters.
- `icon` (optional): icon identifier matching `^[a-z0-9][a-z0-9-]{0,39}$`.
- `protocol` (required): `"acp"` or `"command"`.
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

## Protocol `"command"`

Ducorin runs `command` once for each message, in the project folder, and shows what it prints on standard output as plain text.

- Placeholders in `args`, each filled by Ducorin: `{prompt}`, `{session}`, `{model}`, `{mode}`, `{effort}`, `{folder}`. They work only with this protocol.
- Without `{prompt}`, the message is sent on standard input. Prefer that when the CLI reads it.
- `{session}` is a UUID that Ducorin makes for the chat and passes on every run. Set `"resume": true` only if the same arguments both start a chat with that ID and continue it. A flag that only continues "the last chat" does not count. Without `resume`, each chat takes one message.
- `{model}`, `{mode}` and `{effort}` need `models`, `modes` or `effort` with `"from": "file"` and `choices`. The first choice is the default. Choice ids are passed to the CLI as they are (letters, digits and `. _ - : @ / [ ]`). `from: "agent"` is refused.
- A mode that skips approvals or the sandbox must not be a choice.
- Fill `choices` with the real ids: run the CLI's list command (such as `mytool models`) or ask me. Never leave `choices` empty; leave the whole feature and its placeholder out instead.
- Set `"stop": true`: Ducorin stops a reply by ending the process, so every command agent can be stopped.
- `images`, `permissions`, `questions` and `plans` are not possible. `stop`, `chat` and slash `commands` (from file) are.

```json
{
  "format": 1,
  "id": "mytool",
  "name": "My Tool",
  "protocol": "command",
  "command": {
    "name": "mytool",
    "args": ["run", "--model", "{model}", "--session", "{session}"],
    "versionArgs": ["--version"]
  },
  "features": {
    "chat": { "streaming": true },
    "stop": true,
    "resume": true,
    "models": {
      "from": "file",
      "choices": [{ "id": "openai/gpt-5", "label": "GPT-5" }]
    }
  },
  "notes": "Log in once with `mytool login`."
}
```

## Complete `"acp"` example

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
ducorin addon check <file>
```

and then upload it in **Settings > Add-ons** on the computer.
