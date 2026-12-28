# app-kit in fathom

What should move to a kit declaration, in order of value. The mirror is pinned at `d34067a`, 430 commits behind app-kit (2026-12-23).

| # | Move | To | What blocks it |
|---|---|---|---|
| 1 | `fathom plans lines` (collection and terminal view), then `/sessions`, `/claims`, `/rules` and `fathom metrics sessions` and `catches` | records | The lines pilot copies the standard-library collection packages under `internal/kit`. A paged log still needs a source that takes the query. Truth states and the pages' JSON shape must hold. |
| 2 | `/plans`, one plan and its rows, with `fathom plans status` and `next` | records (table, board) | The remaining-rows list now uses a separate collection declaration with row links. The whole page still needs the service, plan and row addresses, gate evidence on a row, weighted totals and live updates. |
| 3 | `/` and `/fleet`, and the planned `fleet health` | overview | No truth state, panel footer or live update; the loader takes no time range or project. |
| 4 | Latency and traffic on `/operate`, `fathom metrics spend`, parts of `/impact` | measurement | `appkit/measure` is a spec (app-kit U13), not code. |

Not worth moving now: `fathom doctor` to checks (its JSON, `--brief` and exit codes are a contract); settings (configuration
is tracked files); actions (wiring apply and undo are the only mutation); investigation and approval desk (no page is one);
the session replay, live feed, layer and Learn explainers, code graph and burn-up, which are fathom's own. Commands keep the
standard `flag` package and their JSON, and `cmd/fathom-lang` adds no packages (`TestLangClosure`).

## What the kit lacks here

- A truth state on every value (present, zero, absent, stale, partial, error), alike on web, terminal and JSON.
- A panel footer: the question, the command that reproduces it, source, denominator and as-of time.
- Updates in place without reordering (FLT-7), time range and project in the URL, and one overview per project or plan.
- Trends with several series, a budget meter, and a matrix of named states for `/support` (FATHOM-SM-KIT-01).
- Small gaps, last checked at the pin: FATHOM-S0-KIT-03, B-KIT-01..04, C-KIT-01..05, D-KIT-01, E-KIT-01..02, F-KIT-01..03, G-KIT-01..04.

## How kit code arrives

- `third_party/app-kit` is a mirror reduced to what fathom builds (ADR-070), never edited. `task sync-kit` refreshes it and
  `task ui:css` rebuilds the CSS. The sync is held: the newer tree needs modules that `go.mod` lacks (O1101).
- The plan page and `plans lines` use the standard-library packages in `internal/kit`. Slipstock copies the
  approved public packages separately from the mirror (ADR-070). Run `go test ./internal/kitcheck` to verify
  the copies against `slipstock.lock` offline. Return fixes with `slipstock back app-kit`.
  The command classifies Git branches, worktrees and stashes. The page groups plan rows by proof state.
  Each uses a declaration for its own record type.

## Theme guide

`fathom theme-guide` serves `/dev/theme` on loopback over synthetic models. It is experimental, the daemon does not mount it,
and preview, reset and export write nothing. `cmd/fathom/ui/guide-baseline.cue` is a copy of the mirror's
`third_party/app-kit/cue/tokens/kit.cue`: after a sync, copy it again (nothing checks this) and run `task ui:css`.

## Stylesheet sources in the reduced mirror

The mirror keeps no Go test files for the stylesheet scan, so utilities that only those tests name are not in the CSS.

Earlier records, including the FATHOM-KIT-01 to 08 pieces now in the mirror: `git show 5c5c57c0b:docs/app-kit.md`.
