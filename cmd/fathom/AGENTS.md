# cmd/fathom — the observatory UI is an app-kit app

The web surfaces — the Observatory console (vision 35, ADR-045: `/`, `/fleet`,
`/projects/{svc}`, `/impact`, `/sessions`, `/brief`, `/wiring`, `/statusz`,
`/search`, `/plans`, `/certifications`, `/refactors`, `/support`, `/rules`, served by serve-http;
the legacy `/observatory*` routes redirect) —
are rendered by Go files here on **app-kit** (Go server-rendered).
**Every console page and component lives in its own `console_<name>.go` and
registers in `init()` (`declarePage` → `registerPage`, `console_registry.go`):
the one table drives routing, the grouped sidebar, search and the JSON parity
test.** Page projections that a CLI verb also shows live in `internal/console`
(no UI imports; values carry a truth state). A panel is `renderPanel`: the
question, the verb that reproduces it and a source, denominator and freshness
footer. Use the kit's shell, heading, theme (key `fathom-theme`), ⌘K palette
(`console_palette.go`) and `live` "updated — refresh this panel" over `/events`
(`console_live.go`: every panel names its sources). The rules, binding:

1. **Declare before composing.** If a kit declaration (records, overview,
   settings, actions, checks) covers the whole page and its command, use it
   (`docs/app-kit.md` says which pages and what blocks them). Otherwise use a
   kit part; otherwise build it here. No hand-rolled look-alike of a kit part.
2. **Role utilities only** (`bg-surface-raised`, `text-ink-muted`,
   `text-caution`…): never a palette color, never an inline color, never
   `dark:` color variants — the kit tokens carry light/dark.
3. **CSS via `task ui:css`** — the checksum-pinned Tailwind binary; no
   Node, no package.json, ever (the Taskfile passes `-terminal ""` to
   `appkit gen` to skip the kit's CLI palette). The build reads
   `cmd/fathom/ui/input.css` whose **@source globs are load-bearing**: any
   new file that renders kit utilities must be listed there or its classes
   silently never render. `console_*.go` is scanned by glob, so a new
   console page file needs no edit there — a new kit package or a renderer
   outside that glob does (and `scripts/ui-css.sh`'s audited closure with it).
4. **A 200 is not a rendering.** Open the pages in a browser (or
   Playwright-screenshot both themes) before claiming UI work done.
5. **Say what the kit lacks.** Name the gap in your summary and, if it
   lasts, in `docs/app-kit.md`.
6. **Absent is never 0.** No call-log rows for a day, or an unreadable
   store/log, renders `stat.Absent` with a reason; sparklines never draw
   across an absent day (`observatory_series.go`); JSON carries no zero for it.
7. **Mutations stay local.** `/observatory/wiring/*` (`observatory_apply.go`)
   writes only via `internal/wiring` behind `requireLocalMutation` — loopback
   Host, same-origin, registered roots, the digest the previous step returned.
