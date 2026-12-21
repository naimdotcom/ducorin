# CLAUDE.md

Project-specific instructions for Claude Code in this repo. Keep this file short: a rule that a tool can check belongs in a lint rule, a type or a test, not here.

## Code gets copied

Existing code is the pattern new code copies. Don't add a hack "just this once": it will spread. If the right fix is bigger than the task, say so instead of working around it.

Never write a comment to justify a workaround or to warn others off fragile code. Fix the cause, or raise it in chat.

## Boundaries

- Go lives in `cmd/` and `internal/`; the UI lives in `web/`. The UI talks to the Go side only over HTTP under `/api/` (`internal/server/server.go`). Nothing else crosses that line.
- Don't paper over timing or sync bugs with `setTimeout`, `requestAnimationFrame`, `time.Sleep` or retry loops. Find why the state is out of step and fix the data flow. Polling is fine only when it is the design (say why), not as a patch.
- Prefer one vetted helper over repeating a tricky primitive. In React, a data fetch goes through one shared hook, not a new `useEffect` per component. That hook is `useApi` in `web/src/api.ts` (changes go through `apiPost`/`apiDelete`); live data uses `useLiveChanges`, `useTranscript` and `useAttention` in `web/src/live.ts`.

## Turning corrections into checks

When the same mistake is corrected twice, propose a check that catches it (an oxlint rule in `web/.oxlintrc.json`, a Go test, a type) rather than another line in this file. Write the rule's message so it says why the pattern is banned and what to use instead.

## Before saying a task is done

Run what applies and report the result (say which you skipped and why):

- `go vet ./...` and `go test ./...`
- `npm --prefix web run lint` and `npm --prefix web run build` (type-checks with `tsc -b`)
- `make build`, then run `./bin/ducorin` and check the change works at http://127.0.0.1:7878 (open it in the browser for UI changes, `curl` for API changes).
