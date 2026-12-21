# Contributing to Ducorin

Thank you for your interest in contributing to Ducorin.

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
go run ./cmd/ducorin
```

```sh
make dev
```

Or run the self-contained demo mode without Claude Code or Tailscale:

```sh
make build
./bin/ducorin --demo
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

## Using a coding agent

Ducorin was built with Claude Code, and pull requests written with a coding agent are welcome. Have your agent read [CLAUDE.md](CLAUDE.md) before it starts. You are still the author: read every line it changed, run the checks above, and try the change in the app (`make build`, then `./bin/ducorin` or `./bin/ducorin --demo`). Say in the pull request which parts you tested by hand.

## Versions and releases

Ducorin follows [Semantic Versioning](https://semver.org). A version is `MAJOR.MINOR.PATCH`, and its git tag adds a `v`: version `1.4.2` is tag `v1.4.2`.

| Your change | Version part that goes up | Example |
| --- | --- | --- |
| Bug fix or security fix that changes nothing users rely on | PATCH | 1.4.2 → 1.4.3 |
| New feature; everything that worked before still works | MINOR | 1.4.2 → 1.5.0 |
| Breaks something users rely on (a removed setting, a changed API or config field) | MAJOR | 1.4.2 → 2.0.0 |

**As a contributor**, you do not pick the version number and you do not edit any version in the code. Add one line describing your change under `## [Unreleased]` in [CHANGELOG.md](CHANGELOG.md), in the group that fits (`### Added`, `### Changed`, `### Fixed`, `### Removed`, or `### Security`). Write it for users: what they can now do or what no longer goes wrong. If your change breaks something, say so and say what users must do.

**To release** (maintainers):

1. In CHANGELOG.md, rename `## [Unreleased]` to `## [X.Y.Z] - YYYY-MM-DD` and add a new empty `## [Unreleased]` above it. Commit this on `main`.
2. Tag that commit and push the tag:

   ```sh
   git tag vX.Y.Z
   git push origin vX.Y.Z
   ```

3. The [Release workflow](.github/workflows/release.yml) checks that CHANGELOG.md has the version's section, runs the tests, builds the macOS, Windows, and Linux files, and publishes the GitHub release with that section as its notes. It fails without publishing if the section is missing.

The version is written in one place, the tag: `make` reads it from git and puts it in the app and the macOS bundle.

## Pull request expectations

- Keep pull requests focused on a single change.
- Explain what changed and why.
- Include screenshots or a short recording for UI changes.
- Verify that all checks above pass.
- Note that Ducorin is open source under the [Apache License 2.0](LICENSE), and contributions are licensed under the same terms.
