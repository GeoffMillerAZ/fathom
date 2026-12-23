# Scope: non-goals

Part of the scope router, `../scope.md` (the goal index, the compatibility surface and every section's member).

## Non-goals

- **No domain connectors** (PDF, Confluence, portals). Why: liability-shaped error
  costs and "the unwinnable Glean game" (`docs/design/product-vision.md` §3). Revisit
  when: an external party ships a conforming module on the published spec with zero
  connectors from us.
  - Note (2026-09-29, ADR-058): incident maps respect this non-goal. Their outward reach is a rendered link and a
    typed parameter only (a deployed SHA, a tag window); fathom never fetches, polls or stores an ops system's data,
    and the attach and connector forms are refused (`docs/design/incident-maps.md` section 6).
- **No web-scale code search, IDE language services, or embeddings-first chat.** Why:
  lanes owned by others; the harness supplies chat better and free
  (`docs/vision/01-thesis.md` §2–3). Revisit when: never.
  - Note (2026-12-23, ADR-121): the standalone library's `fathom-lang serve` (JSON-RPC over stdio, one base tree and its
    in-memory overlays per session, no persistence) is not an IDE language service. It has no document sync, push
    diagnostics, completion or language-server protocol. An overlay is an immutable tree the caller names by digest.
- **No hosted multi-tenant expert backend.** Why: store rewrite, tenancy, SLA, data
  governance on a bus factor of one (`docs/vision/07` R1). Revisit when: an external
  party runs local fathom four weeks and asks in writing for a hosted view, and law 9
  hardening is proven.
- **No first-party chat or incident command center.** Why: competes with the best
  distribution channel (`07` R2). Revisit when: ≥15–20 resolved findings exist and a
  consumer asks.
  - Note (2026-09-29, ADR-058): incident maps respect this non-goal. An incident map is a committed declaration served
    read-only; drills, drill receipts, a timeline, incident status and an incident-tool export are refused
    (`docs/plans/incident-maps.md` IM-X4), and fathom never mitigates.
- **No dispatch loop.** Fathom never watches, schedules, retries, spawns, or kicks off;
  no task tracker, no workflow engine (`docs/vision/24` dispatch boundary, `09`). Progress
  views (weighted tables, a derived kanban, burn-up) are not a tracker: they read verify's
  verdicts and write nothing; no status is set by a drag, a click or an assignment (ADR-049
  decision 4). Revisit when: never.
  - Note (2026-10-16, ADR-071): readouts respect this non-goal. No readout rule, map or pack runs a command at any
    scope; a rule renders a recovery or a next step as text only (decision 7).
  - Note (2026-10-17, F82 to F85): machine coordination stays out. Fathom is not a port allocator (portless owns
    that), a process supervisor or reaper, a session manager or multiplexer (herdr and the agent clients own those), or
    a container isolator. It reads what code declares and, on request, binds a running listener back to its checkout.
    It never acts on the machine (`docs/assessments/2026-10-17-machine-situation.md`).
  - Note (2026-12-23, ADR-121): the standalone library's supervised read child and its batch shards belong to one
    invocation the caller started. `fathom-lang` never retries, schedules or resumes on its own. A resume is the
    caller's rerun over its resumable output.
- **No productivity score for people.** Fathom measures work, code and agents, never ranks
  people: every per-author figure is an agent identity (model, harness, effort), and no view
  keys a row by a human (I58, ADR-051). Predictive estimates without a calibrated reading and
  auto-applied remedies are refused with it. Revisit when: never.
- **No generic token-usage dashboard.** Why: the clients and their usage tools own raw
  tokens, sessions and spend; a copy is commodity. Fathom shows cost only joined to what was
  proven (cost per proven row, ADR-049 decision 5). Revisit when: a client stops exposing its
  own usage and an adopter asks in writing.
- **No transformation or migration engine.** Why: the Moderne trap (`01` §3). Revisit when: never.
  - Note (2026-10-16, ADR-071): read as covering code and commands. A readout changes only what the agent is shown of
    a command's output; it never writes code, a file, the command or its input (Q-RO-3 answered yes 2026-10-16 by the
    owner-architect under the owner's delegation: a view of displayed output, not the code or migration engine).
  - Note (2026-12-23, ADR-121): read as rule-driven rewriting. The standalone library's rename and move plans, edit
    receipts and three-way splice are pure functions that return bytes or plans, never write a file and never assert
    behavior preservation (ADR-119 LU-D9). A splice committed wrong by a caller and traced to the library reopens this
    reading.
- **No tool joins a surface without call-log justification; no net tool growth** (law
  4; product-vision standing non-goals). Revisit when: never.
  - Note (2026-12-23, ADR-121): this governs the product's MCP, hook and CLI surfaces. `fathom-lang` verbs and its
    stdio MCP mode are the standalone library's channel, admitted by ADR-121's reading rule, and add no tool to the
    product's surfaces.
- **No grep-blocking.** Why: friction at the agent's most reflexive action is trust-fatal
  (`docs/design/coding-agent-excellence.md` §5.3). Revisit when: post-injection telemetry
  shows ≥30% of greps in indexed repos were index-answerable, and then only as a hint.
  - Note (2026-10-16, ADR-071): not fired. Bare-identifier greps were 13.5% of 29,643 greps over 30 days of local
    transcripts, an upper bound on the index-answerable share. A grep readout always shows the hits, grouped losslessly
    and capped only with labelled counts and a repeat recovery (RO-10); an index hint beside a grep stays F75.
  - Note (2026-10-16, ADR-072): the Claude Code mods program's read-routing hint (M10) is this hint; it ships only
    as the recorded firing of the condition above (F75), and no mod answers, rewrites or blocks a grep.
- **CUE is never an authoring surface for plans or prose records, and never an execution engine** (ADR-018, `09`;
  narrowed 2026-10-17 by ADR-074). Hand-authored CUE data is in scope: `.fathom/guard.cue`, `.fathom/concerns.cue` and a
  repository's risk.cue are written by hand, and fathom's schemas declare and gate the parsed form of markdown records.
  Revisit when: a record kind becomes mostly fields (over half its bytes structured), or its unparsed-status count in
  `intent audit --json` exceeds five a month for two months (ADR-087 d4); that kind then becomes CUE-authored.
- **No separate SDD binary or repo.** Why: no consumer without the index (ADR-018). Revisit when: never.
- **No Node toolchain.** Why: the artifact is a Go binary; CSS via the pinned Tailwind
  binary (`.fathom/guard.cue`). Carve-out (2026-10-16, ADR-072): `fathom plugin render` may write one
  dependency-free TypeScript hooks module, with its `claude plugin test` cases, embedded in the binary as text and
  executed only by Claude Code; it imports only Claude Code's type-only declarations, has no package manifest and
  stays within 150 lines, and fathom's build, gate and CI install, run and compile no Node, npm or TypeScript (the
  guard's `npm`, `npx`, `yarn`, `pnpm` and `bun` refusal stands). Carve-out (2026-12-23, ADR-121 LV-D11): a Go release tool may assemble npm and Python wrapper
  packages around the static `fathom-lang` binaries (a manifest, a launcher of at most 50 lines a test holds, and
  TypeScript and Python type declarations generated as text), and fathom's build, gate and CI still install, run and
  compile no Node, npm, TypeScript or pip. The first publication to a package registry is a release step the owner
  approves. Publication uses the registry's HTTP API from the Go release tool, or a manual owner step outside CI.
  Neither runs `npm`, `npx` or `pip`. Revisit when: never; the carve-out widens only
  by a decision record.
