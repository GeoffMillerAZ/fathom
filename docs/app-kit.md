# App-kit adoption: evidence workspace

## Stylesheet sources in the reduced mirror

The app-kit mirror keeps a Go test file only when an independent keep
reason names it. A stylesheet source glob supplies a keep reason for
production Go files. The current mirror retains production Go files for
the stylesheet scan and no Go test source. The resulting CSS drops
`!hidden`, `bg-black`, `bg-white`, `focus-visible:outline-none`, `m-auto`,
`max-w-4xl`, `outline-none`, `resize`, `shadow-md`, `text-3xl` and
`text-black`. The role tokens and explicit prose stylesheet remain
covered. The [LX-69f reading](bench/readings/library-excellence/lx-69f-stylesheet-source-globs.md)
records the comparison.

Offer the kit stylesheet guide this sentence for production mirrors.
A stylesheet source glob need not keep test files in a reduced mirror.

Contribution review (C-R14): no candidate. Go field ranking and symbol-page totals
are application search policy. Capability `interaction.command-palette` (catalog
`3ee2c1f`, query `search`, profile `go-web`) leaves grouping and ranking with the
app. Existing palette, pagination, renderers and CSS remain in use. JSON/HTML
handler tests traverse every advertised symbol page; no kit pin changes.

The LX-1 CLI contribution review returned no candidate. The `cli output` search for
profile `cli` at catalog `3ee2c1f` selected `cli.output`, which covers status
tables and NDJSON. The quality-work catalog had no applicable record. The
command uses the existing versioned JSON document so machine consumers
can use the same conventions as `dialects`. The contribution-loop return
check found application-specific evidence and delivery rules, so no kit
runtime or dependency is needed. `TestCapabilitiesDispatch` and
`TestCapabilitiesDispatchHelpAndMisuse` exercise the command boundary.

CLI contribution review for LX-4a used `cli.output` at catalog revision
`3ee2c1f`. Find keeps the standalone standard-library command, versioned
JSON Lines, explicit partial results and existing help and exit conventions.
The cookbook and closed schema prove the command output. The existing
closure budget governs dependencies.

CLI contribution review for LX-55a used `cli.output` at catalog revision
`3ee2c1f`. Occurrences uses the standalone versioned JSON Lines convention, a
closed advertised schema and explicit skip summaries. The cookbook runs the
compiled verb and validates its output. Lexical ranges and dialect evidence
belong to the library. Contribution disposition is no candidate.

CLI contribution review (T1-R4 links): the `cli.output` capability covers terminal
tables and NDJSON. This command follows the existing versioned JSON envelope and
standard-library flags for the standalone binary. The tree walk and its
disclosures are domain policy. No reusable kit change identified.

CLI contribution review (LX-27): `cli output` with profile `cli` selected
`cli.output` at catalog `3ee2c1f`. It supplies terminal tables and NDJSON. The
quality-work catalog had no applicable record. The inventory uses the standalone
versioned JSON envelope, usage exits and bounded tree read already exercised by
`links`. `TestInventoryCommandTracesStandaloneFacts` and
`TestInventorySchemaRequiresSourceAndConstraint` cover the consumer contract.
Contribution disposition is no candidate.

CLI contribution review (BX-20, BX-21, BX-36): no candidate. Offline control
identity and three-trial discrimination are benchmark domain policy. The
`cli flags help` capability search (profile `cli`, catalog `3ee2c1f`)
returned no items. Existing flag, text/JSON and diagnostic conventions remain
in use, with fixture tests for discovery, PASS/FAIL and invalid evidence.
No kit runtime, dependency or adoption pin changes.

CLI contribution review (LAB-16): no candidate. Observation-to-case pointers and
filing validation are fathom's domain policy. The `CLI flags validation errors`
capability search returned no items at catalog revision `3ee2c1f`; existing flag
help and plain diagnostics remain in use. Reader regressions cover linked entries,
malformed pointers and refusals before writes. No kit runtime or pin changes.

CLI contribution review (lang-retime): no candidate. Extraction identity, pooled CPU
throughput and median-run selection are fathom's measurement semantics. Catalog
`3ee2c1f`, query `cli output`, profile `cli`, returned `cli.output`; its status-table
renderer does not fit the existing language-bench summary. No kit runtime or pin
changes. `go test -race ./cmd/indexbench ./internal/langbench` covers the command's
summary, refusals, scope preservation and dry-run behavior.

CLI contribution review (BX-19): no candidate. The null harness and its
zero-turn dry-run handling belong to the benchmark's domain policy. The
`cli flags help` capability search (profile `cli`, catalog `3ee2c1f`) returned
no items. Existing flag help and exit conventions remain in use; fixture
tests prove help discovery and a graded failure without spend.

CLI contribution review (2026-10-24, WR-9): no candidate. Writer-version grouping is
fathom's evidence semantics and retains the gauge's existing text/JSON rendering.
`search_capabilities` query `cli output`, profile `cli`, returned `cli.output`
at catalog revision `3ee2c1f`; its diagnostic status rows do not fit era counts and
time ranges. No app-kit capability was selected: CLI text output only.
Command fixtures cover mixed writers, scoped totals and empty output; no kit
runtime, dependency or adoption pin changes.

CLI contribution review (2026-10-22, GDEV-41..43): no candidate. Skill ownership,
adaptation diagnostics and init user-write previews belong to fathom's application
policy; they use its existing CLI output vocabulary. `search_capabilities` query
`cli output flags configuration` returned no items at kit revision `3ee2c1f`.

Consumer [intent](intent/README.md), [product context](../PRODUCT.md) and the
[UI doctrine](../cmd/fathom/AGENTS.md) govern this selection. It executes existing
architecture; no metric model, daemon behavior or future has been promoted.

## Selected surface and design

- `go-web`, layers L1/L3b/L4, selecting `shell.layout` and experimental
  `recipe.styleguide.local`. Existing stat/viz
  integrations remain; this manifest is a bounded selection, not every kit import.
- Operational readers need to distinguish wired, used and paying off, then reach
  the evidence/remedy. Preserve current role-token identity in both light/dark themes.
- The shared MatDash-derived `dashboard.RenderShell` supplies the sidebar, top bar,
  mobile disclosure and landmarks. App-owned routes, leads, explainers and evidence
  remain inside it. No paid source or browser runtime was copied; the guide's
  reviewed module changes are disclosed below.
- Missing/unreadable is not zero; instruments, denominators and time windows remain
  explicit. Navigation composition must not change metrics, narratives or write policy.
- Existing kit callouts name unavailable configuration and absent comparable exploration;
  the latter links to session evidence without implying zero cost or savings. The service
  share uses existing `vizframe` for wrapping prose, denominator and snapshot provenance,
  not a long SVG caption or another nested widget. Measured derivations are unchanged.
- Fleet/impact/story/home use one app-owned observation projection: none known is absent,
  partial coverage is a named lower bound, complete coverage permits measured zero.
  Registry failures cannot turn a listed subtotal into a fleet total. Story separates
  the current backlog snapshot from weekly session metrics; home preserves unavailable
  call-log and verify-catch evidence. No observation reader or wire model changed.
- Compose the fleet as three indexing metrics plus two evidence-status metrics; the story's
  snapshot has its own band. Keep the lower-bound sign with its number and give service
  detail links a keyboard outline and 44px target. Do not patch the mirror in place.

## Mirror d34067a: AGENTS.md alone satisfies the router check (2026-09-29)

The mirror moves from `9fa58e6` to app-kit main `d34067a7937732230e111f9d403012b7559508f3`
(`APP_KIT_SIBLING=<clone of GitHub main> scripts/sync-vendor.sh app-kit`; the 11 changed kit
files match `git diff --name-status 9fa58e6 d34067a` one for one). The one kit commit in between
records app-kit's ADR-0088: `appkit adoption check` with `agents` selected requires the router
block in `AGENTS.md` once, and an absent `CLAUDE.md` reads not-applicable (a present one passes
when it links to or imports `AGENTS.md`, or still carries the block). Only
`internal/adoption`, the `draft --agents` help text and the kit's docs change; no UI package,
token, CSS source or capability record moves, so `guide-baseline.cue`, `theme.css` and
`app.css` are untouched and the five capability pins stand.

The `router:CLAUDE.md` divergence recorded under mirror `9fa58e6` below is cleared: the row
now reads `N/A` ("No CLAUDE.md; AGENTS.md is the one instruction file") and the `AGENTS.md`
router passes. `observatoryGuideRevision` names the new mirror, and `appkit.adoption.json`
re-pins the two artifacts that moved with it, `third_party/app-kit/.vendor-commit` and
`cmd/fathom/appkit_styleguide.go`. `(cd third_party/app-kit && go run ./cmd/appkit adoption
check -root ../..)` passes with no FAIL row. Plan row AG-OP3 stays open: app-kit itself
still keeps its root `CLAUDE.md`, so the kit is not yet converted by its own record.

## Mirror 9fa58e6: the stage-0 and F0 kit returns land (2026-09-29)

The mirror moves from `d9dd789` to app-kit main `9fa58e64958079f02c7bb4a0333a49b70b479471`
(`APP_KIT_SIBLING=<clone of GitHub main> scripts/sync-vendor.sh app-kit`; the 35 changed
kit files match `git diff --name-status d9dd789 9fa58e6` one for one). Five kit commits
sit in between: `d4512ca` licenses app-kit under FSL-1.1-ALv2 (the mirror carries
`LICENSE.md` for the first time; ADR-052), and four are fathom's own returns, each landed
with a test that failed first:

| Record | Kit commit | What the kit does now |
|---|---|---|
| FATHOM-S0-KIT-02 | `1dc9d08` | an optional `scrim` token role (`kit.cue`: `oklch(0.30 0.015 260)` light, `oklch(0.10 0.010 260)` dark; `tokens.Load` fills an omitted one by measured surface polarity); the overlay dialog and drawer backdrop is `backdrop:bg-scrim/50` |
| FATHOM-S0-KIT-01 | `3a4f185` | `dashboard.Shell.PageHeading` (the content owns the `h1`; the top bar writes `Title` as plain text, or nothing) and `Shell.MobileBrand` (the brand at the top bar's start below `md`); both off by default, the default top bar byte-identical |
| FATHOM-F0-KIT-05 | `c2dd183` | `chrome.RenderPagination` page links, Prev and Next are 44 px targets with the focus outline, and the row wraps |
| FATHOM-F0-KIT-06 | `9fa58e6` | a callout's `DetailsLabel` affordance is `text-ink-muted` (4.76–6.43:1 on the five soft grounds; `text-ink-faint` measured 2.62–3.41:1) |

The mirror's `go.mod`/`go.sum` are unchanged. `cue/tokens/kit.cue` gains the `scrim`
line, so `guide-baseline.cue` is re-copied from it and `task ui:css` regenerates
`theme.css` (byte-identical to the kit's `appkit/ui/tokens/theme.css` again) and `app.css`
(`--ak-color-scrim` in both schemes, `backdrop:bg-scrim/50`). `app.css` also gains two
utilities the audited closure scans from non-rendering text: `.bg-black`, from a string
in the kit's updated `overlay_test.go`, and `.blur`, from a comment `console_fleet.go` gained
on 2026-09-28 without a CSS rebuild; no rendered markup uses either.
`observatoryGuideRevision` names the new mirror.

`appkit.adoption.json`: `shell.layout` is re-pinned `34006292…` → `47cbf829…`. The
reviewed delta only names the two new options: its usage says to set `PageHeading` when the
content writes the page's own `h1` and `MobileBrand` to show the brand below `md`, its states
add "page-owned heading" and "mobile brand", and a gap says no Gallery specimen composes the
shell with `chrome.RenderPageHeading` and that `Brand` must carry no id (it is written
twice). The command-palette, live-freshness and styleguide records are unchanged. The
artifact pins move for `.vendor-commit`, `dashboard/shell.go`, `tokens/tokens.go`,
`kit.cue` with its baseline copy, both generated CSS files and `appkit_styleguide.go`.

**Host note (2026-09-29).** On this machine (macOS 27.0) the pinned Tailwind v4.3.0 binary
is killed at exec (`SIGKILL (Code Signature Invalid)`; its sha256 still matches the pin),
so `task ui:css` stops at `appkit: signal: killed` here. The CSS above was generated by the
script's own steps with one substitution, an ad-hoc re-signed copy of the same pinned
binary run with the exact arguments `appkit css` passes. That copy reproduces the
committed `app.css` of GitHub main `1056b588` byte for byte except `.blur`, the one real
source drift named above. Changing the pin is the kit's decision; until then the
generated files cannot be re-checked with `scripts/ui-css.sh --check` on macOS 27.

**Console adoption (same day).** All four are adopted; nothing from this set is left out.

- FATHOM-S0-KIT-01: every page's heading is `chrome.RenderPageHeading` (the trail, the
  page's one `h1`, the meta as the kit's wrapping list) inside `main`, and the shell sets
  `PageHeading` and `MobileBrand`. The top bar has no title: from `md` up it holds only the
  palette trigger, and below `md` it leads with the brand (`consoleBrand`, a 44 px link with
  the focus outline and no id, also the sidebar's brand). `consoleMobileBrand` is gone. The
  page's question stays fathom's own paragraph under the kit heading, and the verb chips and
  actions stay beside it (the kit heading's actions are form buttons only).
  `consolePageHeading` (`console_shell.go`) shapes each page's fields to the kit's bounds so
  a refusal can never cost a page its `h1`: control characters become spaces, a field past
  300 characters ends in "…", blank meta items and crumbs are dropped, meta past eight
  items folds into the eighth, and a crumb whose destination the kit refuses is written as
  plain text. `appkit.adoption.json` now selects `interaction.page-heading` (pin
  `daeca07e…`, experimental, L3b).
- FATHOM-F0-KIT-05: the seven local pager wrappers (`[&_a]`/`[&_span]:min-h-11` on
  `consolePager` and the claims, evidence, explain, fleet, home and layers pagers) are gone.
- FATHOM-S0-KIT-02: `assertRoleUtilitiesOnly` has no kit exception list; the ⌘K dialog and
  the plan drawer render `backdrop:bg-scrim/50`.
- FATHOM-F0-KIT-06: no fathom change; the wiring preview's "Show both versions" label is
  the kit callout's `text-ink-muted`.

Tests: `cmd/fathom/console_kit_s0_test.go`. `TestConsoleKitS0_PageHeadingOwnsTheOneH1`
(every registered page and two error pages: one `h1`, the kit heading's, inside `main`; one
trail, inside the heading; a top bar with no heading that leads with the kit's mobile-brand
slot), `TestConsoleKitS0_HeadingNeverRefusesAPage`, `TestConsoleKitS0_PagersAreTheKitsOwnTargets`
(no console file wraps a pager) and `TestConsoleKitS0_NoKitPaletteColorException` failed
on the 9fa58e6 mirror before this adoption; `TestConsoleKitS0_DetailsLabelIsInkMuted`
passed there already, because the fix is kit markup, and pins it. Browser check (headless
Chromium over fixture pages exported from the console fixture, 2026-09-29): one `h1` in
`main` and none in the top bar; at 390 px light the brand is visible in the top bar at
44 px and the document does not scroll sideways; a 20-page pager at 390 px dark wraps to
two rows of 44 × 44 px (or wider) targets with a 2 px focus outline; the dialog's
`::backdrop` computes to the scrim at 50% in both themes. This is not a full
accessibility pass.

**Adoption check (2026-09-29, after the merge).** `appkit adoption check` read two FAIL rows.
`artifact:7` was drift already on main: EW-4 (`6de8c2f7`, O124) rewrote
`scripts/lib/build-cache.sh` to trim by entry age and left its pin at the old bytes. The pin now
names the EW-4 bytes; the helper is still the CSS fixture's execution dependency and nothing
else. `router:CLAUDE.md` is a recorded divergence: ADR-059 makes AGENTS.md this repository's one
instruction file, and the kit's checker still requires a matching `CLAUDE.md` router whenever
`agents` is selected. The `AGENTS.md` router passes. The row stays FAIL until app-kit accepts an
AGENTS.md-only router under its own record (plan row AG-OP3); fathom does not re-add a CLAUDE.md
to satisfy it. Cleared at mirror `d34067a` (above): app-kit's ADR-0088 accepts AGENTS.md alone.

## Mirror d9dd789: the console's kit contributions land (2026-09-25)

The mirror moves from `dc77e66` to app-kit main `d9dd78919099fccc3e3b70b06eeefff8bff5b72e`
(`scripts/sync-vendor.sh app-kit` pointed at a clone of the kit at that commit; the 116
changed kit files match `git diff --name-status dc77e66 d9dd789` one for one). The 26 kit
commits in between are Fathom's own vision-35 contributions and wave F0's returns. The
mirror's `go.mod`/`go.sum`, `cue/tokens/kit.cue` (so `guide-baseline.cue` and
`theme.css` stay byte-identical) and the dashboard, stat, vizframe and styleguide files
the manifest pins are unchanged; `shell.layout` and `recipe.styleguide.local` keep their
metadata pins. Existing call sites are unaffected: every new viz option is opt-in and
the table and breadcrumb changes are additive markup.

**F0 stopgaps removed** now that the kit carries each fix:

- `renderKitTable` (`console_panel.go`) only renders the templ component; the kit writes
  `scope="col"` itself (FATHOM-F0-KIT-01).
- `/statusz` drops its `relative overflow-hidden` wrapper: the kit's scroll wrapper is
  positioned (FATHOM-F0-KIT-02).
- `renderConsoleHeading` drops its `[&_a]` breadcrumb wrapper: the kit's trail links are
  44 px with a focus-visible outline (FATHOM-F0-KIT-03).
- The fixed-width charts take the kit's opt-in `Fluid` drawing (FATHOM-F0-KIT-04): the
  fleet traffic sparkline (its `[&>svg]:max-w-full` scaling hack is gone) and each service
  tile's sparkline fill their cards. Fluid scales text with the drawing (the kit's stated
  limit), so the text-dense tool-load bars are drawn twice, 560 px from `md` up (capped at
  that native width) and 320 px below it, one displayed at a time; the 900 px session
  timeline is Fluid from `md` up and keeps its native width in its own scroll region below.
  `chrome.RenderPagination`'s ~28 px links and `hitl.DiffView`'s ink-faint toggle were not
  changed by the kit, so `/search`'s pagination wrapper stays (both returned and adopted
  at mirror `9fa58e6` as FATHOM-F0-KIT-05/06, above).

**Not adopted, with the reason:** `chrome.RenderPageHeading` (FATHOM-KIT-07) writes the
page's `h1`, and `dashboard.RenderShell`'s top bar already writes one, so composing both
would give every page two `h1`s. `renderConsoleHeading` stays app-local until the shell
can omit its top-bar title (returned as FATHOM-S0-KIT-01 below; adopted at mirror
`9fa58e6`, above). `analytics.graph`,
`viz.heatmap` truth states, `content.code-excerpt` and `work.unified-diff` wait for the
pages that need them (waves C–E); none is imported yet, so none is scanned.

## Console wave G: the Learn pages (2026-09-25)

OC-46..OC-48 (`cmd/fathom/console_learn*.go`, projections `internal/console/learn.go`,
`ask.go`, `guides.go`) adopt two more kit pieces at mirror `d9dd789`; no mirror file
changed:

- `viz.LayoutGraph` (FATHOM-KIT-02, `analytics.graph`) draws `/learn`'s pipeline: given
  ranks (one column per stage, the stage name as the column heading), the stage's live
  count and unit in its box, each box linking to the stage's page. The SVG sits in a
  keyboard-scrollable region (it is ~1,030 px wide; it fits at 1440 and scrolls at 390)
  and the kit's own `Table()` alternative sits behind `chrome.RenderDisclosure`, its
  links given 44 px targets by the wrapper, as the kit asks.
- `docs` (`content.docs`): the guides render as `doc-prose` with `docs.RenderToCRail` from
  `xl` up (placed first in the document so the outline precedes the prose for keyboard
  and screen-reader readers) and `docs.RenderToCPanel` below it. `cmd/fathom/ui/input.css`
  imports `appkit/ui/docs/prose.css` (L1) and scans `appkit/ui/docs/*.go`;
  `scripts/ui-css.sh`'s audited closure lists both, and `task ui:css` regenerated
  `app.css`.
- Also composed: `form.RenderSelect`/`RenderField`/`RenderButton` (the project picker, a
  GET form), `form.RenderInput` (the try-it input), `chrome.RenderDescriptionList`,
  `table.Table` and `renderPanel` throughout.

Returned: FATHOM-G-KIT-01 (graph node truth states) and FATHOM-G-KIT-02 (the ToC panel
always open) as candidates, and FATHOM-G-KIT-03 as the `docs` package's second-consumer
evidence (records below). The browser run is
`docs/bench/readings/console-g-proof-2026-09-25.md`.

The wave's fix pass (same day) found the rail never stuck and its entries were 20 px
targets: the dashboard shell's `<main>` is a scroll container that never scrolls. Fathom
works around it without touching the mirror — a page that positions something sticky
carries `data-console-sticky`, and the console's `<body>` frees `main` for it
(`overflow-x: clip; overflow-y: visible`); the guide wraps the related links and
`docs.RenderToCRail` in one bounded sticky block with 44 px entries — and returns it as
FATHOM-G-KIT-04. The pipeline's graph nodes now carry the stage's name with the count
(`Source: 2,093`), since the kit's `Table()` names each node and each hand-off by its
label alone.

## Console stage 0: the ⌘K palette and live freshness (2026-09-25)

OC-12 adopts `interaction.command-palette` (FATHOM-KIT-01) at mirror `d9dd789`, pinned in
`appkit.adoption.json` (layer L2 added for its script; `palette.go` and `palette.js`
pinned as artifacts). `cmd/fathom/console_palette.go` configures one palette
(`console-palette`, Action `/search`, ResultsURL `/search?format=fragment`, Mod+K):

- The shell's top bar carries `palette.RenderTrigger` in place of the F0 search field;
  every page (error pages included) renders `palette.RenderDialog` once and loads the
  kit script from `/assets/palette.js` (`palette.Handler`). The dialog's title is an
  `h2`, so each page keeps one `h1`.
- `GET /search` answers the palette's fragment for `?format=fragment` or the script's
  `X-AppKit-Palette` header with `palette.RenderResults` (`Vary: X-AppKit-Palette`): the
  same `console.SearchWith` groups and order as the page and the JSON; a capped group
  names its exact total and ends with a "Show all N" link to its group page; a result with
  no page of its own (a verb) opens its search page; index notes become the kit's partial
  notice; a query past the bounds gets the kit's error state naming the bound.
- Without JavaScript the trigger is a link to `/search`, whose page now leads with
  `palette.RenderSearchForm`. The full page keeps fathom's richer rendering (verb chips,
  group pages, pagination) over the same results.

OC-14 adopts `interaction.live-freshness` (FATHOM-KIT-06), pinned likewise (`live.go`,
`live.js`). `cmd/fathom/console_live.go` wires the kit's helper to `GET /events`:

- Every `renderPanel` panel names the sources it follows twice on one element:
  fathom's `data-console-source` and the kit's region attributes (`live.RegionAttrs`,
  `data-live-source`, focusable, with a focus-visible ring), plus the kit's reserved
  status line (`live.RenderStatus`), which now carries the panel's freshness instead of
  the footer. A page whose body is not yet built from panels (the pages F0 moved over
  unchanged) is one region, `page-live`, following the sources its model reads
  (`consolePage.Live`; the project page fills in its own service), status line first.
- A page with regions renders `live.RenderPageStatus` under its heading, with the
  stream position it was rendered at (`EventBus.Cursor`), and loads `/assets/live.js`
  (`live.Handler`). The kit script follows the five event kinds and `gap`.
- The bus side (OC-13, additive): each event also names a fleet-wide key (`index`,
  `layers`, `plans`), so a panel summarizing every service follows one key instead of one
  per service (18 services exceed the kit's 16-source bound); and a reconnect whose cursor
  the replay cannot cover (another process's id, or older than the 64-event ring) is sent
  a `gap` event naming `*` first, the kit's contract for a server that cannot replay.

`cmd/fathom/ui/input.css` and `scripts/ui-css.sh` add `overlay/*.go`, `palette/*.go` and
`live/*.go`. Tests: `TestConsolePalette_OverEveryPageWithFragmentAndNoJSFallback`,
`TestConsolePalette_ResultsNameTotalsAndRealDestinations`,
`TestConsoleLive_PanelsCarrySourcesAndMarkWithoutMoving` and
`TestEventBus_GapNamesEverySource`. The keyboard and connection contracts are the kit's
(its script tests and Gallery runs); fathom's browser run is in
`docs/bench/readings/console-stage0-proof-2026-09-25.md`.

## Observatory console wave F0 (2026-09-25)

Vision 35 / ADR-045 moves every Observatory page onto one console shell
(`cmd/fathom/console_*.go`, plan `docs/plans/observatory-console.md` section A) on the
same `dc77e66` mirror; no mirror file changed. Packages the console now uses, beyond the
existing dashboard/stat/viz/vizframe/callout/form/hitl set:

- `dashboard.RenderNav` with app-owned `NavGroup`s (Now, Fleet, Proof, Knowledge,
  Evidence, System, Learn — a group appears once a page registers in it; no placeholder
  destinations) inside `RenderShell` with `SkipLink` and one `ContentID`.
- `appearance`: `BootstrapScript({StorageKey: "fathom-theme"})` inline before the
  stylesheet, and `RenderControl` beneath the sidebar groups (also in the mobile
  disclosure; the control's wrapping label needs no unique IDs). Browser-checked:
  selecting Dark sets `data-theme="dark"`, saves `fathom-theme`, and the token ground
  switches.
- `chrome.Breadcrumbs` (the trail under the top bar) and `chrome.RenderDescriptionList`
  (the statusz daemon panel).
- `table.Table` (statusz services, row drill-down to `/projects/{svc}`), which makes
  `github.com/a-h/templ` a direct root requirement at the mirror's own pin, v0.3.1020.
- `form.RenderInput` for the top bar's `GET /search` field; `form.RenderButton` (ghost,
  link mode) for the brief's "Download markdown" action and `/search`'s "Show all"
  links; `chrome.RenderEmptyState` for `/search`'s no-query and no-result states;
  `chrome.RenderPagination` for a result group's own page.

`cmd/fathom/ui/input.css` scans `../console_*.go` by glob and adds the `appearance`,
`chrome` and `table` packages; `scripts/ui-css.sh`'s audited closure matches it and
`task ui:css` regenerated `app.css`.

**Built locally as the originating consumer (vision 35 §6), to return:**

- FATHOM-KIT-07 page heading: `renderConsoleHeading` composes the trail, the question,
  a meta line and verb chips/actions under the kit top bar's `h1` from role utilities.
  It stays app-local until the kit accepts a heading slot.
- The verb chip (`renderVerbChip`): selectable command text with a copy button that
  `cmd/fathom/ui/console.js` reveals only when the Clipboard API exists — the no-JS
  reading is the plain command.

**Kit defects observed (return with fixtures; local workarounds named).** Returned as FATHOM-F0-KIT-01..04 and fixed in the kit at `c2996cc`, `4b7182c` and `75c9d0b`; the workarounds are gone since mirror `d9dd789` (above), except pagination and the DiffView toggle, which the kit left for later:

- `table.Table` renders `<th>` without `scope="col"`, and its `sr-only` "Actions"
  header is absolutely positioned inside an `overflow-x-auto` wrapper that is not a
  containing block — at 390 px the hidden label sits at the table's right edge and
  widens the whole document (measured: 861 px scroll width on `/statusz`). Workarounds:
  `console_statusz.go` wraps the table in `relative overflow-hidden`, and every kit table
  renders through `renderKitTable` (`console_panel.go`), which adds `scope="col"` to the
  template's header cells (its only `<th>` elements, all in `<thead>`). The kit fix is a
  `relative` scroll wrapper plus `scope="col"`.
- `chrome.Breadcrumbs` links have no focus-visible treatment and no 44 px target
  (measured 17 px). Workaround: `renderConsoleHeading` wraps the trail in
  `[&_a]:inline-flex [&_a]:min-h-11` with a `focus-visible` outline.
- `chrome.RenderPagination` links are `px-2 py-1` (about 28 px). Workaround: `/search`'s
  group pages wrap it in `[&_a]:min-h-11 [&_span]:min-h-11`. Returned as FATHOM-F0-KIT-05;
  the wrappers are gone since mirror `9fa58e6`.
- `viz.Sparkline`/`viz.Bars`/`viz.Timeline` take a fixed pixel width. Scaling the SVG
  down (`[&>svg]:max-w-full`) keeps `main` from scrolling but shrinks text: the 560 px
  tool-load bars drew 11 px labels at ~6 px on a 390 px screen. The traffic sparkline
  (no text) keeps the scaling; the tool bars and the 900 px session timeline now scroll
  inside their own keyboard-reachable `overflow-x-auto` region, and the tool bars carry
  a `table.Table` alternative behind `chrome.RenderDisclosure`. The kit fix is a
  width-responsive chart or a built-in scroll region plus table alternative.
- `hitl.DiffView`'s "Show both versions" toggle is `text-ink-faint` (measured 3.15:1
  light, 2.88:1 dark; `docs/theming-hazards.md` H6 puts ink-faint below the text floor).
  No local workaround — the toggle is kit markup; return it as `text-ink-muted`. The
  markup is `callout.Render`'s `DetailsLabel` affordance (the DiffView sits inside a
  danger callout); returned as FATHOM-F0-KIT-06, `text-ink-muted` since mirror `9fa58e6`.
- Fathom's own absence notes had the same H6 defect (`metricCell`, session and timeline
  notes, the not-recorded column): they now use `text-ink-muted`, as `stat.Absent`
  does for its reason; only a bare decorative "—" stays ink-faint.

**Waiting on contributions (then):** the ⌘K palette dialog (OC-12, FATHOM-KIT-01 over
`overlay`) and the live "updated — refresh this panel" affordance (OC-14,
FATHOM-KIT-06). Their server sides shipped in F0; both landed in the kit and are
integrated in stage 0 (above).

**Proof (2026-09-25):** `go test -race` over `internal/console`, `cmd/fathom`,
`internal/mcp`, `internal/metrics`, `internal/scope`; `task ui:css`,
`scripts/ui-css_test.sh` 12/12 and `scripts/ui-css.sh --check`; a scratch `serve-http`
over a `.backup` copy of the fleet store (18 services) rendered every page — warm renders
0.3–34 ms, HTML 21–83 KB — with headless Chrome screenshots in both themes at 1440 px
and a 390 px frame, and an in-browser 390 px layout probe reporting no document-level
horizontal overflow on any page. This is not UX-M2's certification: keyboard paths and
contrast were spot-checked, not measured page by page.

## Observatory console wave B: Now and the fleet (2026-09-25)

Wave B (plan section B, OC-17..OC-20) rebuilds `/` and `/fleet` on the `d9dd789`
mirror; no mirror file changed. New kit package in the console: `topology.Render`
(the fleet's health rollup, groups collapsed, each group's name a filter link),
which joins `cmd/fathom/ui/input.css` and `scripts/ui-css.sh`'s audited closure.
Composed from what the console already used: `stat.RenderBand` (both pages' bands;
Now's keeps two columns below `md`, as the phone mockup does), `renderPanel`
(every panel names its verb and sources), `table.Table` for the pulse, the fleet
and every sparkline's per-day table alternative, `chrome.RenderDisclosure` (the
rest of the queue, earlier changes, the table alternatives, the machine surfaces),
`chrome.RenderEmptyState`, `chrome.RenderPagination`, `callout.Badge` (areas and
health), `form.RenderSelect`/`RenderInput`/`RenderField`/`RenderButton` (the fleet's
GET filter form).

**Built locally as the originating consumer, to return (candidates below):** the
shared-scale traffic sparkline (FATHOM-B-KIT-01), link-mode sortable table headers
(FATHOM-B-KIT-03) and the one-rendering card table (FATHOM-B-KIT-04). The rung
pips (the realization ladder as five labelled marks) and the attention list stay
fathom's own domain views (design §5).

## Observatory console wave C — the Proof pages (2026-09-25)

Wave C (`/plans`, `/plans/{svc}/{plan}`, `/plans/{svc}/{plan}/rows/{id}`,
`/certifications`, `/refactors`, the project overview's ladder; OC-21..OC-26) stays on
mirror `d9dd789`; no mirror file changed. Packages it adds to the console:

- `kanban.Board` (with `card`) for a plan's rows by state — read-only through
  `readOnlyBoard` (FATHOM-C-KIT-01 below); each lane shows its first 12 cards and the
  table beside it lists every row; an empty lane is named under the board rather than
  drawn (claimed-not-proven is always drawn).
- `overlay.RenderDrawer` for a row's evidence over the board: the card link fetches the
  row page's `?format=fragment` into the drawer (a small inline script, `showModal`,
  focus back to the card on close); without JavaScript the card is a link to the page.
- `code.RenderExcerpt` (FATHOM-KIT-04) for the line a lexical oracle matched
  (`LineHighlighted`, labelled "First match") and a partial function's unexecuted changed
  lines on `/refactors` (`LineNotExecuted`, labelled "Changed, never ran").
- `viz.Heatmap` truth states (FATHOM-KIT-03) for the certifications matrix: a zero count
  is `CellZero`, drawn as a zero, with the matrix as a `table.Table` behind
  `chrome.RenderDisclosure`. The same truth states draw the `/layers` coverage matrix
  (OC-28), which wave D built (`cmd/fathom/console_layers.go`; FATHOM-D-KIT-01 below).
- `viz.StackBar` (fluid) for proof bars and, one per row on a shared scale, for the
  burn-up and the ledger trends — the chart is its own table (FATHOM-C-KIT-02).
- `stat.Absent` for the trend until the verify ledger holds 14 days of rows (SD-3),
  `chrome.RenderPagination`, `chrome.RenderEmptyState`, `chrome.RenderDescriptionList`,
  and `form.RenderSelect`/`RenderInput`/`RenderButton` for `/refactors`' GET chooser.

`cmd/fathom/ui/input.css` and `scripts/ui-css.sh` add `card`, `code` and `kanban`.
The repository filter on `/plans` and `/certifications` is a wrapping list of links
composed from role utilities (44 px targets, `aria-current`) rather than `chrome.Tabs`,
which does not wrap (14 repositories overflow a 390 px screen) and marks links as
`role="tab"` without panels (FATHOM-C-KIT-03).

## Observatory console wave F (2026-09-26)

Wave F (`/impact`, `/sessions`, `/sessions/{id}`, `/operate`, `/decide`; OC-41..OC-45)
uses the `d9dd789` mirror unchanged and no new kit package, so `input.css` and
`scripts/ui-css.sh` are untouched. Newly adopted parts of packages already scanned:
`viz.RangeBars` (the counterfactual arms, a wide and a narrow drawing), `viz.Timeline`
swimlanes and its `ViewDensity` strip past 150 catches, `viz.Heatmap` with truth states
(`CellMissing` for a day with no call-log rows, `CellZero` for a silent surface),
`viz.StackBar` (a tool's calls by caller class), `viz.Bars` (the calibration buckets),
`chrome.RenderDisclosure`/`RenderPagination`/`RenderEmptyState`/`RenderDescriptionList`,
`form.RenderField`/`RenderSelect`/`RenderInput`/`RenderButton` (GET filter forms), and
`table.Table` with `HeaderHTML` sort links. Candidates to return:

- **FATHOM-F-KIT-01 (candidate):** the heatmap's truth-state legend is sized to the grid
  and truncates a reason with "…"; Fathom keeps reasons to a few words and puts the full
  reason in the table alternative. Expected: a legend that wraps, or its own width.
- **FATHOM-F-KIT-02 (candidate):** `table.Table`'s `Sortable` header is a Datastar
  button; a server-rendered table needs a link, and `aria-sort` belongs on the `<th>`,
  which `HeaderHTML` cannot reach. Fathom writes the direction as `sr-only` text.
- `chrome.RenderPagination` links are still about 28 px (F0's open item): wave F wraps
  them in `[&_a]:inline-flex [&_a]:min-h-11 [&_a]:items-center` (gone since mirror
  `9fa58e6`, FATHOM-F0-KIT-05).
- **FATHOM-F-KIT-03 (candidate, from the wave F fix round):** `table.Table` has no
  phone layout. At 390 px its scroll wrapper keeps the page from overflowing, but the
  columns that carry a table's answer (an outcome, p95, a ruling's choice) sit off-screen
  with no cue. Fathom restates each such table below `md` as a stacked list of
  `chrome.RenderDescriptionList` cards (`evTableOrStack`, `console_evidence.go`).
  Expected: an opt-in `table.Table` stacked mode that restates each row as terms and
  details below a breakpoint and keeps the real table from it up.
- A Tailwind class built at run time never reaches the stylesheet: wave F's chart
  wrapper wrote `min-w-[%dpx]` through `fmt.Sprintf`, Tailwind emitted that literal as an
  invalid rule, and the real class had none. The fix-round wrapper takes the class as a
  literal the caller writes (`evChart`), and `TestConsoleWaveF_OperatePanelsNameTheVerbsThatPrintThem`
  holds `app.css` to it. (Fathom-local; the kit's own classes are all literals.)

## Support page (2026-09-27)

`/support` (SM-20..SM-25, `docs/design/support-matrix.md` §5) uses the `d9dd789` mirror
unchanged and no new kit package: `table.Table`, `stat.RenderBand`, `viz.MeterRow` (the
embedded-grammar total against the 40 MiB cap), `viz.Sparkline` per run of measured days
(an absent day is a dashed chip, never a stroke), and `form.RenderField`/`RenderSelect`/
`RenderButton` for the URL-held filters. `task ui:css` regenerated `app.css` for the new
literal classes.

- **Support page heatmap — FATHOM-SM-KIT-01 (candidate, SM-26 open):** the kit was
  searched first (appkit MCP `search_capabilities "heatmap"`: none; `viz.Heatmap` in the
  mirror). `viz.Heatmap` is a numeric opacity ramp with value/zero/missing/unknown/error
  truth states; the support matrix is a closed categorical vocabulary of nine states that
  must each read as a shape and a label, never colour alone. Fathom therefore renders the
  matrix as a `table.Table` whose cells are a role-coloured glyph plus its word inside a
  native `<details>` (hover title and opened body name the reading and the plan row
  verdict), with a legend of all nine marks. Expected upstream: a categorical-state matrix
  (per-state glyph, label and role, a legend, a per-cell disclosure) in `viz` or `table`;
  until it is built and promoted (D13) SM-26 stays open. The heatmap tables inherit
  FATHOM-F-KIT-03 (no phone layout; the scroll wrapper keeps the page from overflowing).

## Rule effectiveness page (2026-09-28)

`/rules` (GL-18, U4, `docs/design/governance-learning.md` §5) uses the mirror unchanged
and no new kit package: `table.Table` for the proposals and the rule table,
`callout.Badge` for the class (the word is the channel, the role only tints it),
`stat.RenderBand` with `stat.Absent` for every tile when the rule-outcome log is
missing, `form.RenderField`/`RenderSelect`/`RenderButton` for the URL-held filters,
`chrome.RenderEmptyState` and `chrome.RenderPagination` (behind `consolePager`), and
`renderPanel` for the question, verb chip and source/denominator/freshness footer. The
kit was searched first (appkit MCP `search_components`, MatDash: a hover table and
status pills, nothing for a classified-rule table). No role colour is spelled by hand.

- **Divergence — `app.css` not regenerated (2026-09-28).** `task ui:css` could not run on
  the authoring machine: the pinned Tailwind binary in the user cache
  (`~/Library/Caches/app-kit/tailwindcss/v4.3.0/`) is killed on exec (exit 137; `codesign
  --verify`: invalid signature), a machine problem outside this repository. Every class
  `console_rules.go` writes was checked to exist in the committed `app.css` (the filter
  grid reuses `sm:grid-cols-[1fr_1fr_auto]` rather than a new arbitrary value), so the
  page renders with the committed file; run `bash scripts/ui-css.sh --check` where the
  binary runs before the next release.
- **Not proven in a browser (2026-09-28).** The page is proven through the console's
  HTML and JSON tests and the verb parity test; no both-theme screenshot was taken in
  this change.

## Current mirror and palette convergence (2026-09-25)

FATHOM-GUIDE-01 landed on main at mirror `f7ab0fbd`, then took one reviewed bump to
app-kit main `dc77e660e378727cb062fd76e2a8770fd8a4540c` (`task sync-kit` archive,
file list checked against the maintainer checkout). The 71 kit commits in between touch
analytics, form, table, `internal/webref`, the adoption CLI/catalog and maintainer-only
styleguide browser tooling. Dashboard, stat, viz, vizframe, callout, hitl, tokens and the
styleguide Go API are unchanged; the mirror's `go.mod` is unchanged and root tidy is a no-op.
Breaking kit corrections, checked against fathom's call sites:

- ADR-0079 turns a form button with an unsafe or disabled `Href` into an inert label.
  Fathom's two link buttons (`/observatory/story`, `/observatory/wiring/`) are
  root-relative and pass `webref.Allowed`, so they still render anchors; the scanned
  `form/*.go` adds only the inert state's `opacity-50`/`cursor-not-allowed` utilities.
- ADR-0083 select prompt, radio feedback and settings wrap: fathom renders none of them.
- Analytics `Row.DetailHref`, `WriteTableCSV`, diverging bars and the `Window.TimeZone:
  "Local"` refusal, plus table row hrefs/action column: fathom imports neither package.

The palette divergence is resolved by adoption. `cmd/fathom/ui/guide-baseline.cue` is a
byte copy of the mirror's `cue/tokens/kit.cue`: light `positive` moves from
`oklch(0.55 0.14 155)` to the kit's contrast-safe `oklch(0.51 0.14 155)` (dark is
unchanged), and the generated `cmd/fathom/ui/tokens/theme.css` is byte-identical to the
kit's `appkit/ui/tokens/theme.css`. After a later bump, copy the mirror's `kit.cue` over
the baseline (or record a divergence here), then run `task ui:css`. The manifest pins both
files, so silent drift fails the adoption check.

`recipe.styleguide.local` is re-pinned `565b6155…` → `820a6558…`. The reviewed catalog
delta (app-kit `95151b4`) only records this consumer's return: usage cites the Fathom
receipt, gaps restate the scoped Fathom/RAC evidence, and consumers become Resume as Code
and Fathom. Maturity (experimental), layers, profiles, dependencies, source symbols,
states, app ownership and proof are unchanged; `shell.layout` stays `34006292…`.
`artifacts` no longer pins high-churn consumer files (`main.go`, `verbs.go`,
`observatory_render.go`, `go.mod`, `go.sum`), which failed the check on every unrelated
edit. It keeps the CSS/input/theme outputs, baseline plus `kit.cue`, the CSS builder and
its test, the guide source/test and the mirror anchors. `observatoryGuideRevision` names
the new mirror; `TestThemeGuideKitRevisionMatchesVendoredMirror` refuses a bump that
forgets it.

## Local theme guide integration (2026-09-22)

The owner-authorized working-tree upgrade selected the exact app-kit mirror
`f7ab0fbd3496e9dc3da8c97b6c4290f09a71ec50` (bumped since; see above). Its reviewed metadata kept
`shell.layout` unchanged and adds the experimental local-guide contract, not an
application settings backend. The root module adds only indirect uniseg v0.4.7;
the mirror also selects MCP SDK 1.8.0 and x/time v0.15.0 in the module graph.
Agentic-kit's `beb53a4fb901` pin/mirror and service JSON stay unchanged.

Build with `GOWORK=off`; run the resulting private binary's
`theme-guide -addr 127.0.0.1:18767`, then open `/dev/theme` at that origin.
This separate command does not mount routes in the daemon or read the registry,
call log or session ledger. It renders fixed complete/partial/missing/error models
through the actual Observatory renderers. Preview links are disabled explicitly.
Preview, reset and export never rewrite source or preferences; review the exported
candidate before an explicit source change. At `f7ab0fbd` the authored baseline kept the
positive `oklch(0.55 0.14 155)` palette; it now tracks the kit (above). Eight selected contrast checks
are not whole-screen accessibility certification.

Registry coverage failure now renders absence or a named lower bound. Call-log and
ledger failures independently suppress their own dependent counts, while readable
zero and unrelated valid sources remain intact (I38/ADR-027). No reader, calculation,
service-JSON field, live data, daemon restart, consumer commit or deployment changed.

Verification and current limitations are recorded in app-kit's
`docs/assessments/2026-09-22-fathom-guide-only.md`. The exact private source passes
35 top-level / 96 test-and-subtest race checks, vet, standalone build, 12 CSS
builder regressions, actual CSS build/check and the selected static adoption checks.
The current CSS-bearing binary also passes the bounded fresh-Chrome light/wide and
dark/narrow journey: preview/refusal/repair/reset plus pointer/Enter ZIP exports with
identical reviewed bytes and clean owned-process shutdown. Large-number chart geometry,
zoom, full accessibility, memory/cancellation and human usability remain open; the guide
remains experimental. Earlier failed receipts remain intact.
The existing AGENTS.md router already routes here; no host settings
change is needed. **FATHOM-GUIDE-01:** adopt the shared guide, keep domain validity
repairs here, and return sanitized missingness/build-reliability tests and lessons to
app-kit. Revisit shared promotion only after independent consumer task evidence;
this integration does not close G3/G4, human usability or the memory/cancellation gates.

## Historical delivery identity and navigation handoff

Since ADR-070 (2026-10-16) `go.mod` does not declare app-kit at all: the mirror is
packages of fathom's own module by import-path rewrite (`github.com/geoffmilleraz/fathom/third_party/app-kit/...`),
its `go.mod`/`go.sum` kept as `go.mod.upstream`/`go.sum.upstream`, so `appkit.adoption.json` selects no
`module` requirement (the checker reads it not-applicable). Before that, `go.mod` declared app-kit `v0.0.0`
with an in-tree replacement. ADR-019 requires its exact stamped mirror, and the stamp is now the single pin:
`third_party/app-kit/.vendor-commit` is `d34067a7937732230e111f9d403012b7559508f3` (earlier `bcfeb8e`, `f7ab0fbd`,
`dc77e66`, `d9dd789`, then `9fa58e6`). A local `go.work` no longer resolves the sibling (ADR-070 decision 7);
a sibling change reaches fathom through `scripts/sync-vendor.sh app-kit`.
During sync, root discovery tolerates package errors from the full mirror.
The consumer roots and `cmd/appkit` then get strict readonly dependency
checks on the consumer module graph.
The adoption checker observes declarations/hashes, not effective Go resolution. The owner authorized this scoped mirror refresh on 2026-09-14
while the other Claude Code session was paused. Its unrelated edits, agentic-kit
pin/mirror and existing token identity remain unchanged. No release or deployment.

`obsNavigation` maps the same seven app-owned destinations and active keys into
the mirrored `dashboard.RenderNav`; unknown keys select none. `Shell.SkipLink`
now targets the sole focusable `observatory-main`, replacing the app-owned skip
link/nested focus workaround. Shared links and Menu supply 44px minimum targets
and explicit keyboard focus treatment; tokens, routes and data semantics do not change.

`appkit.adoption.json` binds reviewed `shell.layout` metadata, generated CSS and
selected source bytes (21 passing static checks plus the version2 whole-catalog
not-applicable result), not a released kit version, transitive source pin, runtime
proof or the entire dependency graph. `task ui:css` now builds the CLI
inside the exact mirror with `GOWORK=off`, reads its CUE tokens, and stages explicit
Tailwind sources with `source(none)`. It needs no sibling checkout or new dependency.
`bash scripts/ui-css.sh --check` regenerates and compares both committed CSS outputs;
it does not treat embedding an old stylesheet as freshness proof.

## Verification and isolated preview

```sh
task ui:css
bash scripts/ui-css_test.sh
bash scripts/ui-css.sh --check
CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=14.0 go test -race ./cmd/fathom -run 'TestObservatory' -count=1
GOWORK=off CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=14.0 go test -race ./cmd/fathom -run 'TestObservatory' -count=1
GOWORK=off CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=14.0 go test -race ./cmd/fathom -run 'ThemeGuide' -count=1
(cd third_party/app-kit && GOWORK=off go run ./cmd/appkit adoption check -root ../..)
```

`TestObservatoryUsesSharedAccessibleShell` pins one main/heading/skip link/focus
target, both navigation regions and preserved content/degraded text.
`TestObservatoryNavigationRoutesAndUnknownActive` pins exact destinations and an
unknown key's absence of current-page state. Existing fleet/service/impact tests
remain required. Source-level evidence does not establish keyboard behavior.
`observatory_empty_test.go` pins unknown/known configuration, absent/measured exploration,
escaped reasons, readable share provenance and suppression when the call log is unreadable.
`observatory_observation_coverage_test.go` pins exact, absent, partial and degraded totals
across readers, bounded to the correct metric/widget rather than neighboring digits.

`cmd/fathom/appkit_preview_test.go` exports only the fixed synthetic `alpha` model.
Set `APPKIT_PREVIEW_DIR` to an existing empty child of `workspace/tmp`, then run
`go test ./cmd/fathom -run '^TestExportAppkitPreview$' -count=1` with the CGO settings
above. It renders fleet/impact/service/story in both themes, strips scripts/forms and
adds restrictive CSP. It starts no server and reads no live daemon/provider data.
Its inert transformation is not a general-purpose hostile-HTML sanitizer.
The fixed story model makes the evidence-link task inspectable without reading a ledger.

For observation triage, set `APPKIT_OBSERVATION_PREVIEW_DIR` to a different existing empty
`workspace/tmp` child and run `TestExportAppkitObservationPreview`. Its ten fixed cases
cover unknown/partial/zero/positive observations, unavailable/partial registry,
unavailable call logs and measured zero/positive catches. It exports home/fleet/impact/story plus alpha/beta/gamma detail
only where rows exist. No missing service is replaced with a fabricated service page.
Use the app-kit fixture `docs/assessments/fixtures/fathom-observations/browser.mjs` with
the export path, a separate empty report path and an isolated Playwright module path.
The server exposes only these fixed GET/HEAD documents and CSS, never operational routes.

Browser and delivery receipt: app-kit
`docs/assessments/2026-09-13-fathom-observatory-uplift.md`. Do not infer live route,
mutation, accessibility certification or installed-daemon proof from those fixtures.
Observation-triage follow-up: `docs/assessments/2026-09-14-fathom-observation-triage.md`
in app-kit records the synthetic browser matrix, baselines, budgets and remaining gaps.

Evidence-journey follow-up: app-kit `docs/assessments/2026-09-14-fathom-evidence-journey.md`
records the ten-scenario matrix and INC-19's missing-cost repair. Home/evidence actions
compose the pinned `form.RenderButton` as native anchors; a direct-anchor 44px rule
belongs to this app's composition and is included by the existing CSS source globs.
Failed call-log reads invalidate dependent cost/outcome values, not independently
measured schema tax. The subsequent owner-authorized stat/emitter upgrade now uses
the exact `bcfeb8e` mirror, not a synthetic Go overlay. It preserves this app's
positive0.55 palette and runtime font/radius aliases while correcting metric reflow
and multi-row dividers. The independent positive0.51 kit change was not included then;
the 2026-09-25 bump adopts it.
Actual-mirror exports pass 6,467 metric-layout, 5,560 evidence-journey and 1,207
navigation browser checks; tablet-light and narrow-dark screenshots were inspected.
These are synthetic local Chrome tasks, not real data, full accessibility or deployment.
Kit assessment `docs/assessments/2026-09-14-stat-reflow.md` owns the upgrade receipt,
including source-build checks and known limitations. Catalog `2a98eb25…`, module
declarations and agentic-kit's mirror remain unchanged; the newer catalog needs its
own review. All paused non-UI work remains independently owned and uncommitted.

Navigation handoff: set `APPKIT_NAVIGATION_PREVIEW_DIR` to another empty
`workspace/tmp` child and run `TestExportAppkitNavigationPreview`. It exports the real
shell for all seven active keys in both themes with an inert synthetic body, not
operational route handlers. App-kit's `docs/assessments/2026-09-14-navigation-delivery.md`
records scoped mirror, standalone-build and browser evidence and their limits.
The earlier navigation handoff passed 1,207 synthetic browser checks, workspace and snapshot
race tests, scoped vet, both mirror checks and repeated identical standalone builds.
Local evidence and the pre-change backup are under `workspace/tmp/appkit-navigation.1DsKeZ/`.

Before a consumer commit, include the new mirrored `dashboard/nav.go` and its tests;
the tracked-files-only clean-clone gate currently excludes them and fails. Keep
unrelated paused work separately reviewed. The earlier navigation catalog selection was
reconciled against an exact pinned checker (`52185ef4…`): all 16 checks pass for
`2a98eb25…`. Only `catalog_revision` changed; profile, layers, capability, artifacts,
module and routers did not. The old `0b528f5b…` catalog bytes could not be recovered,
so this is a prospective review of the current `shell.layout` contract against the
actual integration and its evidence, not an asserted old-to-new catalog comparison.
The checker/schema remain strict and unchanged. App-kit retains the checker, catalog,
1,248 compile-input hashes and before/after results in
`data/design-assets/adoption-checker.DJ6MuD/`; its navigation receipt records identities.
The stat upgrade adds five selected stat/emitter/CUE/stamp/build artifacts while keeping
that catalog/profile/layer selection. Coverage and series test helpers now bind the
actual component DOM, preserving exact value/reason assertions and rejecting decoys;
the complete command-package race suite passes. No production metric code changed.
Two sibling-free working-tree snapshots also regenerate identical CSS, build all Go
packages and yield byte-identical CLI binaries; this is not a clean-Git release proof.
No gate was waived.

## Selected metadata and reusable contributions (2026-09-16)

The owner-authorized version2 migration replaces the whole-catalog revision with the
reviewed `shell.layout` metadata pin. The current record still fits `go-web`/L3b and
the real responsive shell integration; it preserves app ownership of routes, current
path, permitted destinations, identity, authorization and content. Profile, layers,
capability, artifacts, module, contract and routers are otherwise unchanged. The old
`2a98eb25…dc43c` selected record differs from the current record by the already-reviewed
task phrase “mobile application shell navigation with current route and grouped links”;
the migration is prospective acceptance of the current complete record, not a claim
that old and new metadata bytes match.

Keep Fathom measurements, readers, evidence semantics, routes and daemon policy here.
Send a shared renderer defect to app-kit immediately with a failing sanitized fixture
or minimal regression. Propose repeated workarounds and reusable lessons upstream with
the originating task and evidence; incubate a one-app component locally until actual
consumer use establishes a durable API boundary. Record a local or deferred disposition
with its reason and concrete revisit condition. Returning a fix/test/lesson to the kit
is separate from adopting it here: Fathom integration needs a reviewed versioned
upgrade and proof of the original task. Second-consumer proof is required for promotion
only where the layer contract requires it. Retrieve app-kit MCP
`get_kit_decision("contribution-loop")` or a reviewed documentation snapshot; the
`dc77e66` mirror carries `docs/design/contribution-loop.md`. If unavailable, retain
the local candidate and mark canonical review pending rather than inventing policy.

### Contribution records

**FATHOM-KIT-01..08 — the console's just-in-time kit pieces (vision 35 §6, ADR-045)**

Fathom is the originating consumer of each; each stays experimental in the kit until a
second consumer integrates it (ADR-0066). Delivery is the app-kit main commit, all
inside mirror `d9dd789`:

| ID | Kit capability | Delivered at | Fathom integration |
|---|---|---|---|
| FATHOM-KIT-01 | `interaction.command-palette` (`appkit/ui/palette`) | `d52acea`, fixes `843a669` `77b25b9`, merge `9dc6f5d` | OC-12, `cmd/fathom/console_palette.go` |
| FATHOM-KIT-02 | `analytics.graph` (`viz.LayoutGraph`, `viz.LayoutEgo`) | `dc8f035`, fix `209249f`, merge `6ed6ea5` | OC-37, the code neighborhood (`cmd/fathom/console_project_index.go`, `LayoutEgo` + `Table()`, wave E); OC-46, the Learn pipeline (`cmd/fathom/console_learn_pipeline.go`, `LayoutGraph`, wave G) |
| FATHOM-KIT-03 | `viz.heatmap` truth states | `0f45523`, fix `8f663ab`, merge `b861d49` | the certifications matrix (OC-24, `console_certify.go`, wave C); the `/layers` coverage matrix (OC-28, `cmd/fathom/console_layers.go`, wave D) |
| FATHOM-KIT-04 | `content.code-excerpt` (`code.RenderExcerpt`) | `94e6815`, fix `5bf90cd`, merge `fd47ef0` | the refactor page and a row's oracle match (OC-26, OC-23, wave C); the `/claims/{id}` citation (OC-30, `cmd/fathom/console_claim.go`, wave D) |
| FATHOM-KIT-05 | `work.unified-diff` (`hitl.RenderUnifiedDiff`) | `94e6815`, fix `5bf90cd`, merge `fd47ef0` | pending: review surfaces |
| FATHOM-KIT-06 | `interaction.live-freshness` (`appkit/ui/live`) | `e7d66c9`, fix `f965851`, merge `54f5fac` | OC-14, `cmd/fathom/console_live.go` |
| FATHOM-KIT-07 | `interaction.page-heading` (`chrome.RenderPageHeading`) | `e7d66c9`, fix `f965851`, merge `54f5fac` | every console page's heading (`consolePageHeading`, `console_shell.go`) with `Shell.PageHeading`, since mirror `9fa58e6` (FATHOM-S0-KIT-01) |
| FATHOM-KIT-08 | catalog records for shipped, uncatalogued packages | `a80d967`, merge `b861d49` | none needed (catalog metadata) |

- **Evidence:** the kit's receipts `docs/assessments/2026-09-25-command-palette.md`,
  `-layered-graph.md`, `-heatmap-truth-states.md`, `-code-review-renderers.md` and
  `-live-freshness-and-page-heading.md` in the mirror.
- **Disposition:** `delivered` in the kit; Fathom adoption per row above. Next action:
  Fathom maintainer integrates each piece with the wave whose page needs it.

**FATHOM-F0-KIT-01..04 — wave F0's four kit defects**

- **Origin / task:** console wave F0 (`/statusz` services table, the page heading's trail,
  the fleet and session charts at 390 px); observed in `docs/bench/readings/console-f0-proof-2026-09-25.md`.
- **Observed / expected:** 01 `table.Table` header cells without `scope`; 02 its sr-only
  "Actions" label widened the document at 390 px (861 px measured); 03 breadcrumb links
  17 px with no focus-visible treatment; 04 every viz chart fixed-width.
- **Evidence:** kit receipt `docs/assessments/2026-09-25-fathom-f0-kit-returns.md`
  (Gallery run before/after, `TestFathomF0KitReturnsAreServed`).
- **Disposition:** `returned`, fixed at `c2996cc` (01/02), `4b7182c` (03), `75c9d0b` (04,
  opt-in `Fluid`, which scales text rather than reflowing it).
- **Delivery / verification:** adopted at mirror `d9dd789`; the local stopgaps are
  removed and `TestConsoleA11y_ScopeTargetsChartsAndOverflow` refuses their return.

**FATHOM-F0-KIT-05/06 — wave F0's two defects the first kit fix left open**

- **Origin / task:** console wave F0 (the "Kit defects observed" list above): `/search`'s
  group pages at 390 px and the wiring preview's blocked-change card.
- **Observed / expected:** 05 `chrome.RenderPagination` links about 28 px high with the
  browser's focus ring only (also the pager half of FATHOM-C-KIT-05); 06 the "Show both
  versions" affordance `text-ink-faint`, 3.15:1 light and 2.88:1 dark (filed against
  `hitl.DiffView`; the markup is `callout.Render`'s `DetailsLabel`).
- **Disposition:** `returned`: on app-kit main at `c2dd183` (05: 44 px targets,
  focus outline, a wrapping row) and `9fa58e6` (06: `text-ink-muted`), each with a test
  that failed first (`TestPagination_ControlsHaveTargetSizeAndVisibleFocus`,
  `TestDetailsLabelClearsTheTextFloorOnEveryKind`).
- **Delivery / verification:** adopted at mirror `9fa58e6`; the seven pager wrappers are
  gone and `TestConsoleKitS0_PagersAreTheKitsOwnTargets` refuses their return;
  `TestConsoleKitS0_DetailsLabelIsInkMuted` pins the label.

**FATHOM-S0-KIT-01 — the shell and the page heading cannot compose (returned)**

- **Origin / task:** console stage 0 adopting FATHOM-KIT-07.
- **Observed / expected:** `dashboard.RenderShell` always writes its `Title` as the top
  bar's `h1`, and `chrome.RenderPageHeading` writes the page's `h1`; a page using both has
  two. Below `md` the top bar also shows no brand (the brand lives in the hidden sidebar),
  so Fathom adds a `md:hidden` brand link to its `Actions` slot.
- **Disposition:** `returned`: on app-kit main at `3a4f185`,
  `Shell.PageHeading` (the top bar writes `Title` as plain text, or nothing) and
  `Shell.MobileBrand` (the brand at the top bar's start below `md`), both off by default
  with the old bytes pinned (`TestShell_DefaultTopBarIsUnchanged`).
- **Delivery / verification:** adopted at mirror `9fa58e6` with `chrome.RenderPageHeading`
  on every page (`TestConsoleKitS0_PageHeadingOwnsTheOneH1`); the local mobile brand is
  gone. Promotion still needs a second consumer composing the heading in the shell (the
  kit's catalog gap says no Gallery specimen does yet).

**FATHOM-S0-KIT-02 — the overlay dialog's scrim is a palette color (returned)**

- **Origin / task:** console stage 0 composing `palette.RenderDialog` (over
  `overlay.RenderDialog`) on every page.
- **Observed / expected:** the dialog's class list carries `backdrop:bg-black/40`, the
  one palette-color utility in the console's rendered markup; Fathom's doctrine and its
  `assertRoleUtilitiesOnly` check expect role utilities only. Expected: a scrim role
  token (or a documented exception in the kit's theming hazards). The dialog's close
  button is also a 24 px target (already listed in the kit's palette record).
- **Disposition:** `returned`: on app-kit main at `1dc9d08`, an optional `scrim`
  role (`oklch(0.30 0.015 260)` light, `oklch(0.10 0.010 260)` dark in `kit.cue`;
  `tokens.Load` fills an omitted one by measured surface polarity) and
  `backdrop:bg-scrim/50`, which dims every shipped set's surface at least as much as
  black/40 did; the kit's `TestComponentsUseRoleColorsOnly` now holds every `appkit/ui`
  package to roles.
- **Delivery / verification:** adopted at mirror `9fa58e6`; the exception list is gone
  (`TestConsoleKitS0_NoKitPaletteColorException`). The dialog close button's 24 px target
  is still open (the kit's palette record).

**FATHOM-S0-KIT-03 — `table.Table`'s "Open →" action wraps its arrow (candidate)**

- **Origin / task:** `/statusz`'s services table at 1440 px (F0 proof, item 5).
- **Observed / expected:** in a squeezed action column the row link's text wraps, the
  arrow on its own line; expected `whitespace-nowrap` on the action. Fathom now makes the
  service name the row's drill-down link and renders no action column, which also frees a
  column's width at 390 px.
- **Disposition:** `candidate`. Next action: app-kit maintainer.

**FATHOM-B-KIT-01 — a sparkline on a shared scale that never draws across a gap (candidate)**

- **Origin / task:** console wave B, the fleet's calls per day (OC-20: sparklines across
  projects share one scale and never draw across an absent day).
- **Observed / expected:** `viz.Sparkline` scales every call to its own min and max and
  drops a `NaN` point by joining its neighbours, so rows cannot share a scale (13 calls
  looked like 22k, the survey's defect) and a day the instrument never observed is
  drawn through. Expected: `SparklineOptions` with an explicit value domain (`Min`,
  `Max`) and gap segments (a missing point splits the line and is drawn as a gap).
- **Local build:** `sharedSparkline` (`cmd/fathom/console_fleetviz.go`) keeps viz's L3a
  discipline — no class attribute, role colors as `var(--ak-color-*)`, `role="img"`
  with a title — and every chart has its per-day table.
- **Disposition:** `candidate`. Next action: app-kit maintainer.

**FATHOM-B-KIT-02 — `topology.Render`'s links and summaries are text-sized (candidate)**

- **Origin / task:** the fleet's health rollup.
- **Observed / expected:** drill-through links and group summaries have no 44 px target
  or focus-visible outline, the console's floor. Fathom's wrapper adds both with
  descendant variants (`[&_a]:min-h-11`, `[&_summary]:min-h-11`, focus outlines).
  Expected: the kit's own `min-h-11` and focus treatment, as `chrome.Breadcrumbs` got in
  FATHOM-F0-KIT-03.
- **Disposition:** `candidate`. Next action: app-kit maintainer.

**FATHOM-B-KIT-03 — `table.Table`'s sortable header is a script-driven button (candidate)**

- **Origin / task:** the fleet table's sort (design §2: filters and sort are URL state;
  pages work without JavaScript).
- **Observed / expected:** a `Sortable` column renders `<button data-table-sort>` for a
  Datastar handler, and the header cell carries no `aria-sort`. Fathom renders each
  sortable header through `HeaderHTML` as a link to the sorted route that names the
  current direction in words (`sortHeader`). Expected: a link mode (`SortHref`) and
  `aria-sort` on the active `<th>`.
- **Disposition:** `candidate`. Next action: app-kit maintainer.

**FATHOM-B-KIT-04 — a table that reads as cards below a breakpoint, from one rendering (candidate)**

- **Origin / task:** the fleet table and Now's pulse at 390 px; wave F0's `/statusz`
  rendered its rows twice (a table and a stacked list), which at the fleet's size
  pushed the page past half its 250 KB budget.
- **Observed / expected:** fathom wraps the kit table in descendant variants
  (`cardTableLG`/`cardTableXL`: `thead` hidden, rows and cells as blocks, a per-cell
  label shown only below the breakpoint). Expected: a kit option (`Cards: "lg"`) with the
  labels drawn from the column headers.
- **Disposition:** `candidate`. Next action: app-kit maintainer.

**FATHOM-C-KIT-01 — `kanban.Board` has no read-only mode (candidate)**

- **Origin / task:** console wave C, a plan's rows by state (`console_plan.go`).
- **Observed / expected:** every card is `draggable="true"` with a grab cursor, and its
  title link hovers to `text-neon-pink`, a token only the synthwave theme defines. A
  ledger the page cannot change must not look movable. Expected: a read-only option
  (no drag hooks or cursor) and a role-token hover. The lane also has no bound or "and N
  more" affordance; Fathom caps lanes itself.
- **Disposition:** `candidate`; local workaround `readOnlyBoard` strips the three
  affordances, pinned by `TestConsolePlanPage_BoardDrawerAndBurnup`. Next action:
  app-kit maintainer.
- **Also observed (browser proof):** lanes are a fixed `w-64`, so a six-lane board is
  wider than a 1440 px content column and its last lanes sit behind the board's own
  horizontal scroll. Fathom draws a lane only when it has rows (claimed-not-proven
  always) and names the empty ones under the board — which still left five lanes
  (1,344 px) in a 1,094 px column; the lane layout is now FATHOM-C-KIT-05.

**FATHOM-C-KIT-02 — no multi-series or time-axis chart (candidate)**

- **Origin / task:** the burn-up (scope and claimed per commit) and the ledger trends.
- **Observed / expected:** `viz` has single-series `Sparkline` (auto-scaled, no axis)
  and horizontal `StackBar`; a burn-up needs scope and done on one time axis. Fathom
  draws one `StackBar` per point on a shared scale inside a table row — honest and
  accessible, but long for a long history (bounded to 30 commits and 14 days).
- **Disposition:** `candidate` — a line/area chart with a shared scale, a time axis and
  a table alternative. Next action: app-kit maintainer; revisit when a second consumer
  needs a trend with more than one series.

**FATHOM-C-KIT-03 — a wrapping filter nav (candidate)**

- **Origin / task:** the repository filter on `/plans` and `/certifications`.
- **Observed / expected:** `chrome.Tabs` does not wrap and is a `tablist` of links with
  no tab panels; with 14 repositories it overflows 390 px. Fathom composes a wrapping
  link list with 44 px targets and `aria-current`.
- **Disposition:** `candidate`. Next action: app-kit maintainer.

**FATHOM-C-KIT-04 — `dashboard.Widget`'s header does not stack when narrow (candidate)**

- **Origin / task:** the wave C browser proof at 390 px.
- **Observed / expected:** the widget draws its title and its action side by side at
  every width, so a panel whose action is a long verb chip (`fathom plans next --service
  fathom --plan docs/plans/observatory-console.md --json`) squeezes its title to one
  word per line ("Rows / by / state"). Expected: title and action stack below `sm`.
  Nothing overflows; it reads badly.
- **Disposition:** `candidate`; no local workaround (the header is the kit's). Next
  action: app-kit maintainer.

**FATHOM-C-KIT-05 — controls under 44 px, and fixed-width kanban lanes (candidate)**

- **Origin / task:** console wave C's review (defects 14 and 15): the Proof pages'
  pagers, the `/refactors` chooser and a plan's board.
- **Observed / expected:** `chrome.RenderPagination`'s links are `px-2.5 py-1` (about
  30 px tall; the kit's F0 record already noted it for `/search`), `form.RenderSelect`
  and `RenderInput` are `py-2` with a border (38 px) and `RenderButton` 36 px, and a
  kanban card's title link is `text-sm` with no minimum height or focus ring — under
  the 44 px targets fathom's design requires. `kanban.Board`'s lanes are `min-w-[16rem]
  w-64 flex-shrink-0`, so lanes never share a row: five need 1,344 px, and at 1440 the
  fifth sat 6 px into view behind the board's own scroll. Expected: 44 px targets (or a
  size option) on the pager, the form controls and the card link, and a lane layout
  that fits the container (lanes that share the row, or wrap).
- **Disposition:** `candidate`; local workarounds, each pinned by a test:
  `consolePager` wrapped every console pager with `[&_a]:min-h-11` (the pager part was
  delivered as FATHOM-F0-KIT-05 and the wrapper removed at mirror `9fa58e6`;
  `TestConsolePager_FortyFourPixelTargets` now pins the kit's own targets), the refactor form lifts its controls with
  `[&_select|input|button]:min-h-11`, and `readOnlyBoard` makes the card link a 44 px
  target with a focus ring and, from `md` up, turns the board into a grid of lanes at
  least 12rem wide that wraps instead of scrolling (`TestConsolePlanBoard_LanesAreBounded`
  fails if the kit renames the classes it rewrites). Next action: app-kit maintainer.

**FATHOM-D-KIT-01 — the heatmap's row-label gutter is fixed at 70 px (candidate)**

- **Origin / task:** console wave D's coverage matrix (OC-28): projects × layers with
  truth states, rows labeled by project name.
- **Observed / expected:** `viz.Heatmap` reserves a 70 px left gutter whenever `YLabels`
  is set, so a label longer than about eleven characters at the 10 px label size is
  clipped by the SVG viewport, and each cell's `<title>` names the row by that same
  label. Expected: an option to size the gutter to its labels (or a separate full name
  for the title). Fathom shortens a label past eleven characters with an ellipsis and
  carries every name whole in the table alternative beside the chart.
- **Disposition:** `candidate`, not patched locally beyond the shortened label. Next
  action: app-kit maintainer; revisit when a second consumer labels heatmap rows with
  identifiers longer than the gutter.

**FATHOM-E-KIT-01 — `chrome.Tabs` on a phone and at 44 px (candidate)**

- **Origin / task:** console wave E, the project workspace's nine link tabs (OC-35).
- **Observed / expected:** the tab bar is one `flex` row with no overflow handling (nine
  tabs are ~700 px, a 390 px screen would pan the page) and each tab is ~36 px high;
  its `role="tablist"`/`role="tab"` links carry `aria-current` but no tab panels, so a
  screen reader announces tabs that behave as links. A scrolling row also leaves the
  current tab past the strip's edge at 390 px (the survey measured Wiring at x 623–689
  in a strip ending at 359). Expected: an opt-in scrolling row that opens on the
  current tab, 44 px targets with a focus-visible outline, and either link semantics
  (`nav` + `aria-current`) or full tab semantics.
- **Local workaround:** `renderProjectTabs` wraps the bar in its own `overflow-x-auto`
  region and gives each link `min-h-11`, `whitespace-nowrap` and a focus outline through
  arbitrary variants on the wrapper; `ui/console.js` scrolls that region (never the
  page) so the `aria-current` tab is in view on load; the kit markup is untouched.
- **Disposition:** `candidate`. Next action: app-kit maintainer.

**FATHOM-E-KIT-02 — `dashboard.RenderWidget`'s header row never wraps (candidate)**

- **Origin / task:** console wave E; a panel's verb chip naming a `--store` or `--root`
  path (the index and wiring tabs).
- **Observed / expected:** the widget header is `flex items-center justify-between`
  with no wrap, so a long action squeezes the `h2` to a word per line (at 390 px and in
  a half-width column at 1440). Expected: the row wraps, the action dropping under the
  title.
- **Local workaround:** the workspace tabs render their panels inside a wrapper with
  `[&_section>div:first-child]:flex-wrap` (`projectBody`); shared `renderPanel` is
  unchanged.
- **Disposition:** `candidate`. Next action: app-kit maintainer.

**FATHOM-G-KIT-01 — graph nodes have no truth state (candidate)**

- **Origin / task:** console wave G, `/learn`'s pipeline (`viz.LayoutGraph`, one node per
  stage with its live count).
- **Observed / expected:** a stage whose instrument did not answer can only be drawn as a
  normal box labelled "—"; the absence reads the same as a measured value in the
  picture, and only the table alternative and the stage panel say why. Expected: the
  heatmap's truth states (FATHOM-KIT-03) for nodes — missing/unknown/error drawn
  distinctly (dashed or hatched box, a legend entry, the reason in the node's title).
- **Disposition:** `candidate`; Fathom keeps "—" and names the reason on the stage panel.
  Next action: app-kit maintainer.

**FATHOM-G-KIT-02 — the narrow ToC panel is always open (candidate)**

- **Origin / task:** console wave G, `/learn/guides/{slug}` at 390 px
  (`docs.RenderToCPanel`).
- **Observed / expected:** the disclosure renders `open`, and each entry is a 44 px row,
  so a guide with 22 outline entries (`getting-started`) spends its first 1,155 px on the
  outline before any prose. Expected: an `Options` field to render it closed (or closed
  above a heading count).
- **Disposition:** `candidate`; not patched (the panel is kit markup). Next action:
  app-kit maintainer.

**FATHOM-G-KIT-03 — `docs` has its second consumer (evidence)**

- **Origin / task:** console wave G renders the use-case guides, the glossary and the laws
  with `docs.RenderToCRail`, `docs.RenderToCPanel` and `prose.css` (`doc-prose`, the
  `doc-link--unresolved` treatment for a link with no page).
- **Observed:** `docs` shipped with one consumer (a sibling platform's portal) under a
  named D17 exception; Fathom is the second. Heading ids stay the caller's (goldmark's
  auto ids, or `{#law-N}`/`{#term-N}` given explicitly), as the package requires.
- **Disposition:** `evidence` for the kit's D17 two-consumer bar. Next action: app-kit
  maintainer records the second consumer.

**FATHOM-G-KIT-04 — the shell's main pins sticky content; the ToC rail's entries are 20 px (candidate)**

- **Origin / task:** console wave G fix pass, `/learn/guides/{slug}` at 1440 px
  (`dashboard.RenderShell` with `docs.RenderToCRail`).
- **Observed / expected:** the shell writes `<main class="flex-1 overflow-y-auto …">`
  inside a `min-h-screen` flex column with no height bound, so `main` grows with its
  content and never scrolls — yet as a scroll container it is the sticky reference for
  every descendant: the rail's `sticky top-6` scrolled away with the 14,000 px guide (top
  417 px, then −2,583 px after `scrollTo(0, 3000)`; with `main` not a scroll container it
  stays at 24 px). The rail's links are `block` text rows, 243 × 20 px, below 44 px
  targets and with no focus-visible ring. Expected: a shell whose `main` is not a scroll
  container unless the shell bounds it to the viewport, and rail entries that meet the
  kit's own 44 px floor (as `RenderToCPanel`'s do).
- **Disposition:** `candidate`; worked around in fathom (`data-console-sticky` and the
  body's `:has()` classes in `console_shell.go`; the guide's own bounded sticky block with
  `[&_nav_a]:min-h-11` in `console_learn.go`), the mirror untouched. Next action: app-kit
  maintainer.

**FATHOM-ADOPT-01 — selected metadata migration**

- **Origin / task:** Fathom; retain the reviewed responsive shell selection without
  invalidation from unrelated catalog records.
- **Observed / expected:** v1 failed only its whole-catalog revision; v2 should bind the
  reviewed current `shell.layout` record and preserve every other requirement.
- **Evidence:** app-kit ADR-0065 and
  `docs/assessments/2026-09-16-fathom-display-adoption.md#consumer-v2-metadata-migration`;
  the retained v2 checker reports 21 pass, one catalog not-applicable and zero failures.
- **Ownership:** app-kit owns the pin contract/checker; Fathom owns selected IDs,
  artifacts, module/mirror declarations, delivery evidence and runtime acceptance.
- **Disposition:** `no-candidate` — this adopts the existing ADR-0065 contract and does
  not propose another API, schema or automation layer.
- **Next action / owner / revisit:** Fathom maintainer reviews and updates the pin only
  when selected metadata changes; revisit on pin failure or an exact released-module
  upgrade, not on unrelated catalog changes.
- **Delivery / verification:** version2 manifest applied; non-migration fields compare
  identically with the retained v1 report. This is static proof, not effective module
  resolution or runtime acceptance.

**FATHOM-UI-01 — freshness and diagnostic display lesson**

- **Origin / task:** Fathom Observatory; represent incomplete freshness truthfully and
  keep diagnostics/grade geometry usable at the intrinsic narrow width.
- **Observed / expected:** positive language required complete known coverage; partial
  values required a lower bound and reason; long diagnostics needed left-aligned wrap;
  grade bars needed intrinsic 256px geometry.
- **Evidence:** app-kit
  `docs/assessments/2026-09-16-fathom-display-adoption.md`, including 13 freshness
  states, long/escaped diagnostics and the real-handler synthetic probe.
- **Ownership:** Fathom owns registry semantics and the app-local composition repair;
  app-kit owns the sanitized reusable lesson/test fixture.
- **Disposition:** `returned` lesson/test with an app-owned repair; no universal
  freshness API or stamped-mirror change.
- **Next action / owner / revisit:** app-kit maintainer retains the fixture and
  coverage-before-conclusion lesson. Revisit when a second analytical consumer needs
  the same missingness or containment cases; its verification is currently unperformed.
- **Delivery / verification:** repaired Fathom source plus durable regression passes the
  scoped race suite, 88 HTTP/412 browser checks, 9/9 CSS checks and CSS freshness.
  Second-consumer propagation remains unverified.

**FATHOM-GUIDE-01 — local theme guide and honest-absence repairs**

- **Origin / task:** Fathom Observatory; review theme and contrast changes against the
  real renderers without live data, and keep failed reads from rendering as zero.
- **Observed / expected:** the guide needs an app-owned CUE source, one synthetic model per
  coverage state and disabled operational links. Guide-only race runs exposed three
  "Absent is never 0" violations (fleet service count, obligation serves, ledger sessions)
  that must render an absence or a named lower bound.
- **Evidence:** app-kit `docs/assessments/2026-09-22-fathom-guide-only.md` and its fixture
  packet; `cmd/fathom/appkit_styleguide_test.go`,
  `observatory_observation_coverage_test.go` and the 12 regressions in
  `scripts/ui-css_test.sh`.
- **Ownership:** app-kit owns `apps/styleguide` (`recipe.styleguide.local`) and the
  returned lessons; Fathom owns the synthetic models, baseline selection, display repairs
  and CSS builder.
- **Disposition:** `returned`. The kit records Fathom as a consumer of the experimental
  recipe (catalog `95151b4`, `docs/design/contribution-loop.md`) without promoting it;
  the display repairs stay app-owned.
- **Next action / owner / revisit:** Fathom maintainer. Revisit on the next reviewed mirror
  bump, on a `recipe.styleguide.local` pin failure, or when the kit's zoom,
  memory/cancellation or G3/G4 evidence lands.
- **Delivery / verification:** landed on Fathom main 2026-09-25 at `f7ab0fbd`, then bumped
  to `dc77e66`. No fork: the mirror is unmodified and the guide consumes the kit package.
  Verified in the originating app with build, race suite, CSS builder/check, adoption
  check and real-store screenshots of home, fleet, service and impact in both themes at
  1440px and 390px. The second consumer's (RAC) evidence is the kit's; it was not replayed here.

### Project-local host configuration review

Reviewed on 2026-09-16: `.claude/settings.json` parses as a hooks-only object with
`ConfigChange`, `CwdChanged`, `DirectoryAdded`, `FileChanged`, `InstructionsLoaded`,
`PostToolUseFailure`, `PreToolUse`, `Setup` and `SubagentStart` event groups. A single
app-kit/MCP text match is only the `PostToolUseFailure` matcher, not server registration.
`.claude/settings.local.json` parses as a permissions object with an `allow` key; its
values were not recorded or changed. `.codex/hooks.json`, `.mcp.json` and
`.codex/config.toml` are absent; `.claude/commands/verify.md` was inventoried as a
project command, not host registration. No global configuration was inspected.
No change is warranted: this handoff does not require registration, the existing hooks
and local permissions are independently owned, and installing configuration without a
fresh-host test would not prove invocation. Fresh Claude/Codex retrieval remains
unverified.

## Observatory display handoff (2026-09-16)

The owner-authorized current-source candidate improves display only: thirteen freshness
states reserve positive success language for complete evidence, render partial evidence
as a lower bound with its reason, keep long diagnostics left-aligned and wrapping, and
grade the intrinsic 256px panel instead of only wide layouts. Existing I38 and ADR-027
already govern those semantics, so no new Fathom decision is needed. The real-handler
synthetic probe passed 88 HTTP and 412 browser checks against this checkout. This is
fixture evidence, not live-daemon, production-data or full accessibility proof. A
scoped race suite plus the 9/9 CSS harness and exact CSS freshness check pass; the
display implementation changed no dependency, generated CSS, theme or app-kit mirror.
The durable `TestAppkitGradeDistributionGeometry` additionally refuses the retained
420px original and passes the256px current source under `-race`; geometry no longer
depends only on the optional browser probe. Evidence and limitations live in app-kit
`docs/assessments/2026-09-16-fathom-display-adoption.md`.

## CSS fixture and artifact handoff (2026-09-16)

Owner-authorized repair: the synthetic CSS fixture now copies the existing
`scripts/lib/build-cache.sh` execution dependency. The adoption manifest selects that
helper and reconciles only the reviewed `scripts/ui-css.sh` hash; ADR-039/I39 cache
policy, helper/builder behavior, UI/CSS, dependencies and the kit mirror are unchanged.

The ordinary isolated replay passes all nine unchanged CSS assertions, separate shell
syntax checks, the active checkout's read-only `--check-sources`, and the retained
adoption checker (22 pass, one not applicable). Copied-fixture checks reject a modified
or missing helper by its exact path; restoring it passes again. Fresh private caches
were used with cleanup disabled, without accessing or pruning real caches.

Evidence is retained under `workspace/tmp/appkit-css-pin-repair.KvsMu3K7/`, including
the original missing-helper failure and an unexpected first post-repair synthetic
source-read failure. Subsequent traced and ordinary runs passed unchanged; the latter
failure's cause is not established. App-kit's
`docs/assessments/2026-09-16-propagation-reconciliation.md` records exact receipts.
This is not a new Tailwind/CSS freshness run, full Fathom gate, browser proof or release;
no daemon restart, commit, deployment or paused-work integration was performed.

## Next acceptance and return

Next: analytical hierarchy, meaningful populated/absent/stale/partial/error cases,
drill-down/context retention, synthetic task completion, contrast/focus/target sizes
and measured responsiveness. Avoid decorative charts or invented success metrics.
Return observed generic failures to app-kit with adversarial fixtures; retain app
domain calculations here. The mirror mismatch demonstrates why adoption needs
standalone runtime proof, not just a passing workspace or static manifest check.

## Context-bill hooks (CB-, 2026-10-22)

Contribution-loop disposition: **no-candidate**. Scope: post-edit obligations and
cwd-changed primer dedupe, measured in
[the context-bill reading](bench/readings/context-bill/2026-10-22.md).
Ownership stays with fathom's hook lifecycle, config and byte accounting; no
kit rendering API, theme, adoption selection or dependency pin changed.
Synthetic hook tests cover the originating app; no second-app propagation is claimed.

## Wrapper provenance correction (2026-10-22)

`cli.config` was checked for the appended-wrapper explanation task. Its CUE
unification contract differs from the existing additive user/project wrapper list,
so the correction stays in the existing loader and text/JSON renderers; no runtime
or dependency changes apply. Disposition: local-divergence, app-owned merge policy.
`TestShellWrapperProvenanceKeepsEachContributor` and
`TestConfigExplainAttributesAppendedWrappers` cover both contributing layers and an
empty project list. No shared kit defect or reusable component was found in this
scope; no upstream change or second-consumer propagation is claimed.

AD-6 and AD-14 retain this **no-candidate** disposition: per-context rule delivery
and working-tree claim freshness belong to fathom's harness JSON codecs and
hook state. Regression evidence: `TestRuleContextDeliveryAcrossFilesAndChannels`
and `TestStopDeliveryUncommittedIsUnknown`; the terminal rendering contract and
kit adoption selections are unchanged.

AD-READY contribution disposition: **no-candidate**. Hook readiness and the capped
SessionStart flag are app-owned protocol text, so they retain the existing hook
envelopes. Discovery used `cli diagnostic output` / `cli`, selecting `cli.output`
at catalog revision `3ee2c1f02a6199c2e59361171c7f1fdb957a7a70f64e875a73969608314d7318`;
its terminal status table does not apply to injected context. No kit pin or runtime
changes. Proof: the readiness, health and unchanged whole-primer cap tests.

## Doctor CLI diagnostics (AD-3, AD-4, GQ4)

FATHOM-DOCTOR-01: **local-divergence** for the added channel table. The existing
plain doctor table and JSON contract stay in place; the channel projection needs
numeric cost columns and shared-group/coverage labels beyond cli-kit's StatusRow.
Ownership is app-local hook evidence, configuration and gate inspection; no kit API,
dependency, palette or selection changed. Discovery: `search_capabilities` for
`cli table status output` returned no matching capability; cli-kit and contribution-loop
guidance were consulted. Evidence: `TestDoctorChannelsStatesAndCosts`,
`TestDoctorChannelsMissingLogIsNotZero`, `TestDoctorChannelsRenderInTextAndJSON`.
Next owner: the app maintainer; revisit if cli-kit gains a suitable multi-metric
status projection. This is synthetic CLI proof; no second-consumer delivery is claimed.

Round-two evidence: `TestDoctorChannelsRetainedSpan` covers rotated logs and the
covered-span denominator; `TestDoctorChannelBindingsAndSkipPhases` covers rich
readouts and phase-specific absence. The fixes own app evidence semantics, so
FATHOM-DOCTOR-01 remains a local divergence with no reusable kit change identified.

## Landing-evidence CLI divergence (2026-10-22)

LE-1/LE-2/LE-6 retain the existing flag-based verb registry for `gate` and its nested
commands. Discovery: `search_capabilities(query="command", profile="cli")`,
`cli.command`, catalog `3ee2c1f02a6199c2e59361171c7f1fdb957a7a70f64e875a73969608314d7318`,
quality-work revision `7c2842f733cc32984cce29ceb707aa0c82b72e87b073bc0125e318a60cd0cc7b`
(`untracked`; no quality item to retrieve). Adopting Cobra/Fang here would require a
CLI-wide migration outside these rows. Plain receipt ids and refusal diagnostics
preserve script output without a new terminal runtime or styling. The reusable
contract is the existing help/exit behavior; gate identity, local evidence integrity
and record-family policy remain application-owned. No upstream kit edit is needed.
Consumer proof: `TestGateReceiptCommandRoundTrip`,
`TestGateReceiptLefthookFallsBackUnlessOptedInAndAccepted`, the verb-help proofs and
`TestGateRecordIDsCommand` in `cmd/fathom`; package race checks at handoff.

## Landing evidence CLI corrections (2026-10-22)

No candidate: receipt identity, two-key consent, pushed-ref checks and record-id
policy belong to this app. Reviewed `cli.output` and the contribution-loop contract;
these verbs retain plain scalar output and the existing doctor row renderer. No kit
renderer, runtime, dependency or selected capability changed.

## PLT-5 concern-delta file

Contribution disposition: **no-candidate**. Discovery used `output`, profile `cli`,
selecting `cli.output` at catalog revision
`3ee2c1f02a6199c2e59361171c7f1fdb957a7a70f64e875a73969608314d7318`.
Quality-work revision `7c2842f733cc32984cce29ceb707aa0c82b72e87b073bc0125e318a60cd0cc7b`
has no authored item for this capability. The contribution-loop contract was
reviewed. The flag writes an app-owned versioned JSON document, with the existing
0/1/2 exit convention and plain diagnostics. Kubernetes comparison, basis and
schema semantics stay local. No terminal renderer, runtime, dependency or kit pin
changes. `TestCmdConserveConcernDeltas` covers the file, strict exit, decoding
skips, basis and write failures. This is fixture proof, with no second-consumer
propagation claimed.

## fathom-lang CLI review (LL-26, 2026-11-04)

Contribution disposition: **reasoned divergence**. `fathom-lang extract|dialects|resources|contract` uses the
standard `flag` package and prints JSON, not Cobra chrome. Discovery: `search_capabilities(query="command",
profile="cli")` returned `cli.command` (Cobra help, versions, completion, signal-aware exit) and
`cli.config`, catalog revision `1e5ce694e0cbbb1826dcc8f3513b045ec2ec97a0433b2e57f637efd107f47811`.
The binary's package closure is the point of the library (ADR-092): at most 80 non-standard
packages with no CUE, and a stripped binary under 30 MiB. Cobra, its completion and `cli.config`'s CUE
layers would add packages the closure test (`TestLangClosure`) refuses, and CUE is what `pkg/lang/cue`
exists to keep out. The contract kept: `-h` and `help` print usage to stdout and exit 0, a misuse exits 2,
an error, or a file that cannot be read, exits 1 with the reason on standard error (the JSON still holds
every file), and stdout is JSON with a `schema_version` whose shape is pinned by
`TestFathomLangJSONGolden`. No upstream kit change is needed; a stdlib-only variant of the command
chrome would be the reusable contribution if a second tool wants the same closure bar.
Consumer proof: `TestUsageAndErrors`, `TestExtractAbsolutePathsAndPerFileErrors`, `TestFathomLangJSONGolden`, `TestResourcesJSONGolden`, `TestContractJSONGolden` and `TestResourcesMisuse` in `cmd/fathom-lang`. `resources` and `contract` (LL-35, IF-C5) keep the same contract: a file whose child was killed has an error and a null result (a resource read has no `Incomplete` form), so the run exits 1.

CLI contribution review (LX-46). The existing `cli.output` capability
guides the versioned standalone JSON and explicit partial-read exit. The
facts composition and policy proof are specific to fathom's reader
contracts. The app-kit MCP surface was unavailable, so this read used the
pinned local adoption guidance and existing JSON commands.

The `annotate` stream follows the `cli.output` contract at revision `3ee2c1f`.
Redirected stdout stays JSON Lines and the command owns its exit codes and
evidence states. The acquired-root witness, error reasons and schema belong
to fathom. The executed annotation recipe and schema fixtures check the
consumer behavior. No reusable kit candidate was identified in this row.
