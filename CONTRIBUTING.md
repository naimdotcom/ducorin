# Contributing to Tether

Thank you for your interest in contributing to Tether.

## Setup

You need:

- **Go 1.26+** (see [go.mod](go.mod))
- **Node.js 22+** (see [web/package.json](web/package.json))

Install frontend dependencies and build once to make sure everything works:

```sh
npm --prefix web ci
make build
```

For local development with UI hot reload, run the Go server and Vite in two terminals:

```sh
go run ./cmd/tether
```

```sh
make dev
```

Or run the self-contained demo mode without Claude Code or Tailscale:

```sh
make build
./bin/tether --demo
```

## Checks to run

Before opening a pull request, run all applicable checks and confirm they pass:

```sh
go vet ./...
go test ./...
npm --prefix web run lint
npm --prefix web run build
make build
```

## Code rules

Please follow the project rules in [CLAUDE.md](CLAUDE.md):

- **Respect boundaries:** Go code lives in `cmd/` and `internal/`; UI code lives in `web/`. The UI talks to Go only over HTTP under `/api/`.
- **Follow existing patterns:** Do not add one-off workarounds or comments justifying fragile code. Fix the root cause instead.
- **No timing hacks:** Do not paper over timing or sync bugs with `setTimeout`, `requestAnimationFrame`, `time.Sleep`, or retry loops.
- **Use shared frontend helpers:** Fetch data with `useApi` (`web/src/api.ts`), mutate with `apiPost`/`apiPut`/`apiDelete`, and subscribe to live updates with `useLiveChanges`, `useTranscript`, and `useAttention` (`web/src/live.ts`).
- **Mobile and theme support:** New UI must work at phone width (~375px) and in every theme using existing CSS variables.
- **Tests:** Add Go tests for new backend logic.

## Pull request expectations

- Keep pull requests focused on a single change.
- Explain what changed and why.
- Include screenshots or a short recording for UI changes.
- Verify that all checks above pass.
- Note that Tether is **source-available** under the [PolyForm Noncommercial License 1.0.0](LICENSE), and contributions are licensed under the same terms.
