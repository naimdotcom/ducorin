# Add your own coding agent

Any coding CLI can be added to Ducorin with one JSON file, without changing Ducorin.

1. On the computer that runs Ducorin, open **Settings > Add-ons** and press **Copy prompt for your AI**.
2. Paste it into the AI coding agent you already use, and answer its questions.
3. Optionally check the file it saves with `ducorin addon check <file>`; adding it checks it too.
4. In **Settings > Add-ons**, press **Add an agent**, choose the file, read the command it will run, and confirm.

The prompt, which also describes the whole file format, is [internal/agent/prompt.md](../../internal/agent/prompt.md).

Add only files you trust: an add-on names a program that runs on your computer. Agents that speak
[ACP](https://agentclientprotocol.com) can ask your phone before running tools. Agents added with the
`command` protocol cannot.
