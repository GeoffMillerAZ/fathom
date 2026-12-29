# Architecture Decision Records — fathom

Fathom is a code-intelligence + evidence engine: it ingests source across one or
many repos, extracts symbols/edges/facts, stores them as **evidence
observations**, and answers concern-scoped queries (for AI coding assistants,
cross-repo blast-radius, investigations, fleet health). It exposes a Go client,
a CLI, and an MCP server.

This file records the decisions that shape the implementation, each with the
"why" rooted in a design lesson or constraint. Status: `accepted` unless noted.

---

## ADR-001 — Three-layer architecture

**Status.** Accepted.

**Decision.** Strictly separate three layers:

1. **Connector SPI** — abstract source (`Discover`/`Fetch`); produces `SourceRef`s.
2. **Source Fusion Pipeline** — `SourceRef → bytes → extractors → Observation` records in the store; hash-gating, parallel extraction, lazy mode.
3. **Knowledge Query Layer** — `store → typed results` per query/tool; concern-scoped filtering, staleness assessment, optional hybrid semantic search.

**Why.** Each layer is independently testable and replaceable. The query layer
never touches a network; the pipeline never knows where bytes came from.

## ADR-002 — Connector SPI with a deterministic Faux connector

**Status.** Accepted.

**Decision.** `Connector{ Discover(ctx, ServiceRef) ([]SourceRef, error); Fetch(ctx, SourceRef) ([]byte, error) }` with three impls: `LocalConnector` (disk, no network), `GitHubConnector` (gh CLI), `FauxConnector` (wraps `testdata/fauxtown/`).

**Why.** Tying ingest to a live VCS API created dev friction and non-deterministic
tests. With Faux, the entire fusion + query stack is tested against fixed fixture
data — no network, no credentials, golden-file stable. **Faux is the backbone of
the TDD strategy.**

## ADR-003 — Storage: DuckDB (supersedes the original SQLite choice)

**Status.** Superseded by ADR-020 (SQLite default, 2026-07-22) and ADR-025 (DuckDB
deleted outright, 2026-07-23). Kept as written.

**Decision.** Persist observations and derived tables in **DuckDB** (`github.com/marcboeker/go-duckdb/v2`).

**Context / change.** The original design used `modernc.org/sqlite` (pure-Go,
CGO-free) specifically because the project had a no-CGO constraint. **That
constraint has been lifted.** DuckDB is a columnar analytical engine that fits
fathom's workload far better: large `observations` scans, group-bys for
hotspots/metrics/fleet rollups, and (future) Parquet export for the analytical
substrate. CGO build cost is accepted.

**Consequences.** Tests and CI run with `CGO_ENABLED=1`. The store package hides
DuckDB behind an interface (`Store`) so the engine is swappable and unit-testable
with an in-memory fake. Schema tables: `observations` (main evidence),
`knowledge_cards`, `cross_ref_index`, `doc_summaries`, `runbooks`; fingerprints
in a separate store (cheap to update / clear independently).

## ADR-004 — CGO-free tree-sitter via wazero/WASM; Go via native `go/parser`

**Status.** Superseded in mechanism by ADR-013 (CGO bindings); revived in part by
ADR-021 §4 (the wazero engine for Python/JS/TS/Ruby). Kept as written.

**Decision.** Multi-language extraction runs tree-sitter grammars compiled to
**WASM, executed in the pure-Go `wazero` runtime** (no CGO, no Docker, golden
testable). **Go** uses the stdlib `go/parser`/`go/ast` directly (fastest, most
complete). HCL, k8s YAML, and CUE use their native Go parsers.

**Why.** Even with CGO available for DuckDB, the WASM tree-sitter path keeps the
extractor layer deterministic and free of native grammar build chains. Go AST is
strictly better than tree-sitter for Go, so we don't pay WASM cost there.

## ADR-005 — Hash-gated, deterministic 3-pass fusion pipeline

**Status.** Accepted.

**Decision.** Pipeline runs: **Pass 1 Filter** (sequential, ignore vendor/
testdata/generated), **Pass 2 Fetch** (N parallel workers into pre-allocated
slots, first error via atomic CAS, no mid-flight cancel), **Pass 3 post-fetch**
(sequential, in input order: SHA-256 fingerprint → hash-gate → purge stale →
budget gate → pending). Then bucket pending by language and extract.

**Why.** Re-ingesting a 15k-file repo where 14.9k files are unchanged must be
near-free (hash compares only). Determinism (same repo → same result) requires
the post-fetch pass to re-impose input order even though fetch was parallel.
Budget gating prevents runaway cost on unexpectedly large repos.

## ADR-006 — Mandatory concern-scoped queries

**Status.** Accepted, amended 2026-08-26.

**Decision.** Every query carries a `concern_id`; the engine filters observations
to that concern, then scores by keyword/semantic overlap and truncates to TopN.

**Why.** Dumping all symbols for a service into an LLM context was expensive and
noisy (~measured 77% token reduction by scoping). Forcing a concern makes callers
specific and keeps results relevant and cheap.

**Amendment (2026-08-26, ADR-026 review).** Re-scoped to what the code enforces:
the concern is a required parameter of `Engine.Query` (`query_symbols`, `fathom
query`, `pkg/client.Query`) and becomes a keyword when the store is unscoped; tools
that never pass through the engine — 55 of 58 registered at the time, the whole
index-native navigation surface — are exempt. "Mandatory concern-scoped queries"
names the engine's contract, not a property of every tool.

**Revisit when.** A tool outside the engine returns result sets the call log shows
scoping would have cut by more than half; or a second concern-shaped filter is
proposed for the agent surface.

## ADR-007 — Evidence tiers reused from agentic-kit

**Status.** Accepted.

**Decision.** Observations carry an **evidence tier** from agentic-kit's
`foundations/review/scoring` foundation: `verified` (code, ceiling 5),
`pre-scan` (4), `doc-claimed` (2), `sme-stated` (2), `assumed` (1). The query
engine respects ceilings when scoring — a doc claim never outranks a code fact.

**Why.** fathom is a downstream consumer of the agentic-kit platform; evidence
governance is exactly what that platform provides. We import it rather than
reinvent. See ADR-009.

## ADR-008 — Staleness is always reported

**Status.** Accepted.

**Decision.** Every query result includes a staleness assessment (which sources,
when last ingested, whether re-ingest is recommended).

**Why.** Callers must distinguish "data is fresh" from "re-ingest before trusting
this." Silent staleness is a correctness trap for AI consumers.

## ADR-009 — Depend on agentic-kit as the platform substrate

**Status.** Accepted.

**Decision.** fathom imports `github.com/geoffmilleraz/agentic-kit` (resolved
locally via `go.work` + a `replace` directive during co-development). Reuse:
`review/scoring` (evidence tiers), `evidence/*` (observation/contradiction
shapes), `telemetry`, `llmclient` (knowledge-card enrichment), `security`
(token redaction / DLP posture), `contracts`.

**Why.** Avoids duplicating governed-evidence primitives; keeps the two projects
coherent. Changes to agentic-kit are made there when a shared primitive needs to
evolve.

## ADR-010 — MCP server: stdio + HTTP, tool groups, profiles

**Status.** Accepted, amended by ADR-014 and by its 2026-10-18 note (O1165).

**Decision.** Expose tools over MCP: `serve-mcp` (stdio JSON-RPC 2.0, zero ports,
for editor/agent clients) and `serve-http` (JSON-RPC + SSE, multi-client,
platform mode loads all stores at startup). Tools are grouped
(`coding`/`investigation`/`shared`/`platform`); clients select a profile via
`set_profile` to filter the surface. A `resultcache` memoizes expensive derived
graphs and is cleared on any ingest.

**Why.** Editors want a local stdio server with no ports; platforms want a shared
HTTP server. Tool groups keep the surface relevant to the task at hand.

**Amended by ADR-014:** `set_profile` is stdio-only; over HTTP the surface is
selected per request by the endpoint path.

**Amended 2026-10-18 (O1165).** No surface is selected by tool group any more:
ADR-014's 2026-07-16 amendment retired `set_profile`, and its amendment 2
(2026-08-26) deleted the four group surfaces (`coding`, `investigation`,
`shared`, `platform`). The groups survive only as the taxonomy that classifies
every registered tool (`mcp.GroupCoding` and its siblings); the surfaces are
`agent`, `extended` and its alias `companion` (ADR-053).

## ADR-014 — Path-scoped tool surfaces on the shared HTTP daemon

**Status.** Accepted, amended 2026-07-16, 2026-08-26 and 2026-09-27.

**Decision.** Over HTTP, the tool surface is an **immutable per-request
selection carried in the request context**, chosen by the endpoint path:
`POST /rpc` is the full registry; `POST /rpc/{surface}` serves `companion` (a
curated coding-agent allowlist) or one of the four ADR-010 groups (group +
shared tools). A named surface filters `tools/list` **and hard-gates**
`tools/call` (including `batch` sub-calls) and hides canned prompts whose
workflows it gates. `set_profile` is rejected on every HTTP request; it remains
valid on stdio (where one client owns the process, the profile stays advisory —
list-filtering only), gaining `companion` as a value. Deliberately **not**
chosen: one `mcp.Server` instance per surface (duplicates stats/prompt/resource
state and re-creates split-brain risk with any future per-server cache), a
second daemon per use case (single-writer DuckDB), and a meta-tool gateway
(destroys per-tool schemas, permissions, and ToolSearch discovery).

**Why.** The daemon is shared by many concurrent sessions, so the ADR-010
profile — a process-global mutable — let any client flip every other client's
`tools/list`, and `listChanged:false` meant nobody re-fetched; meanwhile
`tools/call` ignored the profile entirely, so "hidden" tools were still
callable. Per-request scoping fixes both without forking the registry. Scoped
endpoints also give schema-loading MCP clients a hard-bounded, ~80%-smaller
surface, while schema-deferring clients (Claude Code) stay on `/rpc` where
deferral already makes the full registry cheap. The `serve-http --call-log`
JSONL (per-call tool/surface/latency, `via:"batch"` for sub-calls) makes
surface curation measurable instead of argued.

**Trade-off / reversibility.** Surface membership is a contract (pinned by
tests and `docs/mcp-tools.md`); the `companion` allowlist is a second place a
new hot-loop tool must be added. Purely additive over ADR-010 — removing the
scoped endpoints restores the prior behavior, except `set_profile`-over-HTTP,
which was judged a defect, not a feature.

## ADR-011 — Generalized / org-agnostic, open-source-ready

**Status.** Accepted.

**Decision.** No organization-specific names, hosts, catalogs, or product
references anywhere in code, docs, tests, or fixtures. Anything org-specific is
configuration. Mechanically enforced (`cmd/fathom/orgnames_test.go`'s
`TestNoOrgSpecificNames`, invariant I19): a host under `*.corp`, `*.internal`,
`*.intranet`, or `*.lan`, a non-neutral email domain, a real cloud
account/ARN, or a non-neutral storage bucket URI all fail the gate. The
`testdata/fauxtown/` fixtures' invented, neutral names are what a name must
be instead of an org's own — not a description of what the gate checks, so
an otherwise-plausible invented host still fails if it lands under one of
those four TLDs (O57 item 7).

**Why.** The project is intended to be open-sourced and adopted by any org.

## ADR-012 — Test-driven development with golden fixtures

**Status.** Accepted.

**Decision.** Build TDD: write the failing test (often against `FauxConnector` /
`testdata/fauxtown/`) before the implementation; extractor and query outputs are
asserted with golden files; determinism is an explicit, tested property.

**Why.** A code-intelligence engine is only trustworthy if its outputs are exact
and reproducible. Tests encode that contract.

## ADR-013 — Tree-sitter via CGO bindings, superseding ADR-004's wazero mechanism

**Status.** Superseded by ADR-066 (2026-10-10): the last CGO binding left `go.mod` with LB-F19; see ADR-066.

**Decision.** General-language extraction (Python, JS/TS, Rust, C, C++, C#, Java,
Ruby, Kotlin, Scala, PHP, Swift, Lua, Bash, …) runs **tree-sitter via the official
CGO Go bindings** (`github.com/tree-sitter/go-tree-sitter` + per-grammar modules
like `tree-sitter-python`), not WASM/wazero. This supersedes the *mechanism* in
ADR-004 while keeping its intent. Go still uses `go/parser`; the Track A config/IaC
formats still use their native pure-Go parsers (HCL, yaml, proto, gqlparser, CUE,
goldmark, go-toml).

**Why.** ADR-004 chose wazero to avoid a native grammar build chain, but in
practice (a) there is no production-grade pure-Go tree-sitter-via-wazero runtime —
grammar `.wasm` blobs target the Emscripten/web-tree-sitter ABI, not bare wazero;
(b) the binary **already requires CGO** for DuckDB (ADR-003), so "CGO-free" is not a
real property of the build; and (c) the CGO grammar modules vendor their C source
and compile automatically under `go build` — there is no separate emscripten/Docker
step, so ADR-004's "free of native grammar build chains" goal is actually met, and
parsing stays deterministic and golden-testable. The cost is slower CGO builds and a
C toolchain at build time, both of which the DuckDB dependency already imposes. The
WASM path remains a viable future option if a pure-Go runtime matures.

**Trade-off / reversibility.** This adds one CGO-compiled dependency per language.
It was implemented incrementally (one language per commit) so any subset can be
reverted without affecting Track A or the Go extractor.

**Revisit when.** "The WASM path remains a viable future option if a pure-Go runtime
matures" — ADR-021 §4 adopted that path for Python/JS/TS/Ruby
(`internal/extractor/tsengine`); the nine languages still on the CGO bindings are
XT-6b (ADR-066; was `docs/intent/futures.md` F1).

## ADR-015 — Rename to fathom; two strata: deterministic index + semantic layers

**Status.** Accepted.

**Decision.** The project is renamed **fathom**. Its knowledge model is explicitly
two strata: the **deterministic index** (scraped: symbols, call edges, specs,
routes — cheap, incremental, provable) and **semantic layers** (reasoned:
LLM-compiled governed claims — purpose, obligations, precedent — with citations,
tiers, and staleness). The old name survives only in historical records
(CHANGELOG entries, USAGE_JOURNAL.md, dogfood-observations.md) and in field
back-compat (`.sextantignore` fallback, legacy telemetry prefixes, service-name
aliasing in session-hook and reingest tooling; see `docs/rename-migration.md`).

**Why.** A sextant navigates by surface sightings; a fathom measures depth. The
product's differentiation is no longer only navigation (where is the symbol) but
governed depth (what governs this file, why, and how sure are we). The rename
landed with the semantic-layers founding design so the brand and the architecture
say the same thing.

**Trade-off / reversibility.** One-time operator migration (daemon label, MCP
registration, fleet re-ingest); GitHub redirects the old repo URL. Back-compat
shims are removable once the fleet has migrated.

**Revisit when.** "Back-compat shims are removable once the fleet has migrated" —
the `.sextantignore` fallback, legacy telemetry prefixes, and service-name aliasing
go when no fleet repo carries the old name (`fathom fleet report`).
  - 2026-10-17, fired and already executed: no fleet repo carries the old name. Read-only grounding: `.sextantignore` exists in none of the 19 repos in the newest fleet report (2026-10-11) or anywhere under the owner's code root to depth 4; no repo's AGENTS.md or CLAUDE.md carries `.sextantignore` or `sextant mcp`; the service list has no `sextant` service (the owner checkout's directory is still named `sextant`, its service is `fathom`). The shims themselves were removed on 2026-07-17 (`docs/rename-migration.md` header). The only residue is `cmd/fathom/reconcile.go`'s pre-rename stanza detector and one test, filed as O1166 for removal.

## ADR-016 — Semantic layers: governed claims beside the index, tracer-bullet first

**Status.** Accepted, amended 2026-07-16.

**Decision.** Semantic layers are **LLM-compiled, governed claims** stored in
additive tables beside observations (`semantic_claims`, `claim_links`,
`compile_runs`, minimal `claim_events`) — never inside `observations` (re-ingest
purges destructively; contradiction scan is kind-blind). Claim identity is
content-addressed (layer, kind, subject, aiprovenance `repro_key`); superseded
claims are status-flipped, never deleted. V1 claims carry the existing
`doc-claimed` tier (citation-grounded doc restatements); a distinct `ai-derived`
tier waits for the first non-citable claim kind. Freshness is dual: a token-free
post-ingest citation sweep AND a query-time status check — stale claims are
served flagged, never silently. Compilation is incremental (per-section input
digests), DLP-gated, budget-gated (dry-run estimate mandatory; real usage
ledgered), and verified at compile time (claims with unresolvable citations or
scopes are rejected). The first layer is a **tracer bullet** — `obligations`
(governing docs → per-file rules, served ≤150 tokens on the companion surface,
zero-output-on-clean) — gated by eval fixtures (precision ≥0.90 with scope
traps) and a 3-week generalize-or-kill telemetry gate. The generic layer
runtime, lifecycle FSM/ledger, graph ontology, vectors, and new tiers are
deferred with named revival evidence. Full design: `docs/design/semantic-layers.md`.

**Why.** Judged synthesis of four competing architectures under three lenses.
The external record: deterministic spine first (embeddings-first engines got
retracted); freshness is the product-killer nobody solved for LLM artifacts;
coverage-first ontologies die before delivering; knowledge without a consuming
tool stalls; costs must scale with change size, not repo size. Fathom's edge is
governance — provenance, contradiction, staleness, costed compilation,
telemetry-gated existence — which no surveyed system exposes.

**Expert-module commitments (locked now so the north star needs no restart):**
corpus-agnostic core (open ref strings, never code-only types); the store is the
module (self-describing: claims, ledger, evals, watermarks travel inside it);
vectors are an additive in-store column (DuckDB VSS) when earned, never a second
store; determinism + tiers are the product; federation composes above the engine
(one module = one store), never inside it.

**Trade-off / reversibility.** If the tracer bullet fails its gate, the sunk cost
is three small tables and one compiler pass. Claim tables are additive; the
schema's stable IDs and repro keys make every deferred piece (ledger, tiers,
runtime) a non-destructive retrofit.

**Amendment (2026-07-16, M1).** `#Layer.tier` widens to admit `verified`
alongside `doc-claimed` and `sme-stated` (schema/semantic/schema.cue,
`internal/semantic/schema_test.go`): a claim kind whose truth is established
by a deterministic, Model-empty compile path — one of ADR-018's named
**oracle classes** (`index`, `cmd`, `lexical`; docs/design/sdd-reconciler.md
§5) rather than by LLM restatement (`doc-claimed`) or human corroboration
(`sme-stated`) — may declare a manifest layer without inventing a fourth tier
ad hoc. (Since 2026-07-23 the findings layer's deterministic review-verb
bridge — `internal/analysis/review`, docs/plans/review-verb.md C2-1 — is the
first `verified`-tier emitter; its `layer.cue` records the admission beside
the LLM-compiled corpus's own `sme-stated` tier.) `ai-derived` stays
deliberately unadmitted, still awaiting its own revival evidence (§4.2 above). This
amendment also retires, for the manifest LOADER specifically, the "generic
layer runtime … deferred with named revival evidence" clause above: M1
(`internal/semantic.LoadLayer`, docs/plans/m1-manifest.md) makes
`schema/semantic/schema.cue` a runtime artifact instead of documentation —
any layer definition the manifest declares is now loadable generically
(corpus globs, tier, budgets, serving caps decoded via `cuelang.org/go`, not
hand-mirrored Go constants), so the revival evidence for "the manifest
generalizes beyond one hand-coded layer" is satisfied by the loader
existing, independent of whether a second layer has shipped.

**Revisit when.** (1) "a distinct `ai-derived` tier waits for the first non-citable
claim kind" (`docs/intent/futures.md` F7). (2) The lifecycle FSM/ledger, graph
ontology, vectors, and new tiers are "deferred with named revival evidence" —
vectors were specified as "DuckDB VSS" and need a SQLite-era re-check before any
revival (F13). (3) "If the tracer bullet fails its gate" — the 3-week
generalize-or-kill telemetry gate on `obligations`.

**Amendment (2026-09-24, Q21): the measured obligation ceiling, ratified.**
*Status: accepted* (proposed 2026-09-02; the owner delegated the decision
2026-09-24). This ADR's 150-token serving ceiling was set before the
channel's cost was measured. HF-3 measured it
(`docs/measurements/2026-08-27-obligation-ceiling.md`, 2026-07-30 →
2026-08-26, one machine, one adopter, `tokens_estimate` = bytes/4, an
ESTIMATE): `post-edit` payloads n=1,918, p50 131, p90 315, p95 329, max 378
tokens — 897 (47%) over 150; `pre-edit-guard` n=370, p50 185, p90 198, p95
222, max 380 — 308 (83%) over 150. A second read of the same log
(2026-09-14 → 2026-09-24, mixed organic and A/B-bench traffic, a different
population) went the same way, milder: post-edit p90 241, p95 273, max 932
(25% over 150, 2% over 320); pre-edit-guard p90 204, p95 267, max 319 (36%
over 150, none over 320).
**Decision.** Raise the whole-payload serving ceiling from 150 to 320 tokens
(HF-3's post-edit p90) — `specLineTokenBudget` in `cmd/fathom/edithook.go`,
pinned to this paragraph by `TestSpecLineTokenBudget_MatchesADR016`. The
constant gates only what is appended after the rules (spec-line refs,
anchored memories, findings); the rules block stays bounded by
`MaxObligations` (6) and the ≤28-word compile budget. It costs nothing on
the median edit (p50 62–131 tokens in both windows) and nothing on payloads
already over 320; it only lets payloads in the 150–320 band carry content
that was silently skipped before, at most 170 tokens more. The tail over
320 (HF-3's pre-edit max 380; the second window's 72 post-edit payloads up
to 932) is named here, not absorbed: any future truncation must disclose
the dropped count (P3).
**Not resolved by this amendment.** The guards pilots and the
decision-port A/B (`docs/bench/readings/decision-port-ab-2026-09-23.md`)
show the task's governing rule missing from the served set regardless of
ranking or headroom. That is a selection problem, not a budget problem; it stays open
as `docs/plans/verbs.md` VB-40 (carried by honesty-fixes HF-4 until 2026-09-25), and
`rank_within_tier = false` (ADR-042 amendment, 2026-09-23) is a mitigation, not a fix.
**Revisit when** a single-adopter window of 14 days or more without bench
traffic moves post-edit p90 more than 15% from 320, or the selection work
(`docs/plans/verbs.md` VB-40) lands (a better selector may let the ceiling come back down).

## ADR-017 — Born-portable stores: repo-relative anchors, domain-neutral freshness

**Status.** Accepted.

**Context.** D-EM2 ("the store is the module") was prose, not code: the local
connector recorded absolute machine-local paths as observation anchors, so a
store could not leave its build machine with citations intact — and freshness
assumed git, so non-git corpora (docs folders, findings exports — the expert-
module shape) could never say whether they were stale. Both are cheap at schema
time and migrations forever after, so the tax is paid **before** the ADR-016
claims DDL lands.

**Decision.**
1. **Repo-relative anchors.** Every connector emits slash-separated,
   root-relative `SourceRef.Path`s; `LocalConnector.Fetch` resolves them
   against the root recorded at Discover (absolute refs from legacy stores are
   still read as-is). The store never records a machine-local absolute path.
2. **Root remap.** Moving a corpus (or shipping a store) is one metadata
   update: `fathom remap --store … --service … --path …` rewrites
   `service_meta.path`; queries, source fetching, watermarks, and re-ingest
   resolve through it immediately.
3. **Watermark SPI.** `Connector.Watermark(ctx, svc)` returns an opaque
   freshness token: bare git HEAD SHA when available, else a content-addressed
   `manifest:`-prefixed hash over (relative path, content hash) pairs — stable
   across moves, changed iff content changes. The fusion pipeline records it as
   `IndexedCommit`; auto-refresh falls back to it when git HEAD is absent, so
   non-git corpora auto-refresh too.
4. **Self-heal.** An ingest that discovers relative refs against a store
   holding absolute-anchored fingerprints purges that service's content
   wholesale (observations, fingerprints, doc summaries; identity rows kept)
   and rebuilds — one-shot, reported via `Report.PurgedLegacyAnchors`. No
   operator memory required; `scripts/reingest-fleet.sh` remains the clean
   rebuild.
5. **Tier profiles (data now, machinery later).** The ADR-016 claims schema
   carries a `tier_profile` reference column from birth so tier vocabularies
   can be reinterpreted per corpus domain when a non-engineering module first
   needs it (its named revival evidence).

**Contract.** `TestStorePortability_RoundTrip` (pkg/client): build a store on
corpus A, move the corpus, remap the root — symbols answer, citations resolve,
the watermark reads fresh (not falsely drifted), re-ingest is fully hash-gated.
That test is the publishable meaning of "portable store" until the H2 format
spec exists.

**Trade-off / reversibility.** Manifest watermarks read the whole corpus (fine
for small doc corpora; git corpora use HEAD). Legacy stores keep working
read-only via the absolute-ref fallback; the first write-path ingest converts
them. Reverting to absolute anchors would only require connectors to stop
relativizing — nothing downstream depends on absoluteness anymore.

**Revisit when.** (1) Tier profiles: "machinery later … when a non-engineering
module first needs it (its named revival evidence)". (2) "Manifest watermarks read
the whole corpus" — a non-git corpus large enough that the manifest hash dominates
ingest time.

## ADR-018 — Plan grammar v2 + reconciler verbs: SDD state is derived, never driven

**Status.** Accepted; pilot KEEP 2026-08-26; amended 2026-09-28 (done means proven AND wired); note 2026-09-29 (the 41 waivers re-audited; the pre-push gate reads the pushed range); amended 2026-10-28 (ADR-087: a status vocabulary for intent records).

**Context.** The 2026-07 excellence review (docs/vision/09) examined "should
SDD be a deterministically driven state machine in CUE?" against the July-2026
landscape (every shipped SDD tool self-reports "done"; no tool checks task
state against a code index), the Dagger CUE post-mortem (CUE-as-authoring-UX
and CUE-as-engine both failed with a funded team), and the fleet's own live
programs, which hand-invented machine-invisible states (`[~]`, "honestly
refused", "deferred pending trigger", prose wave-advance rules) that the
verify gate cannot see. Meanwhile H1 (the handoff program) fixed the gate's
recall (method-call edges — O6 — plus dedup, `package:`, index hygiene), so
the evidence layer can finally carry process weight.

**Decision.** Adopt the reconciler shape, not a state machine
(docs/design/sdd-reconciler.md is normative):
1. **Grammar v2 (additive):** `[~]` in-progress; author-owned stable `id:`;
   typed dispositions on `[-]` (`disposition: refused|deferred` + required
   `reason:`, optional recorded-not-evaluated `trigger:`); `skip:`
   justification for `skip_test`; double-quoted annotation values.
   Conventions enforced by `verify.LintPlan` as warnings.
2. **Wave gate:** `fathom verify --require-all` (`verify.GateRequireAll`) —
   a wave advances only when every task is claimed-and-verified or
   explicitly skipped. The recorded exit-0 run is the transition record.
3. **CUE shadow:** `fathom gen-plan-cue` emits a generated-only `#Plan`
   document and proves lossless round-trip. **Plan** CUE is output, never
   authored — this constrains generated `#Plan` documents only, NOT the
   hand-authored `schema/**` packages every schema in this repo is written
   as (see CLAUDE.md's "New CUE schemas" convention, which mandates
   hand-authoring them with valid/invalid testdata).
4. **Stop hook:** `fathom stop-hook` — newly-claimed-this-session tasks that
   fail verification surface at session end; advisory by default,
   `--block` opt-in; silent on any operational failure.

**Rejected:** authored transition tables and lifecycle enums (declared state
that can lie — checkbox theater one level up); CUE as authoring surface or
execution engine (`tools/flow`); a separate SDD binary/repo/family (no
consumer without the index); machine-evaluated triggers in v0 (speculative
engine); persisted process state (each run stays a pure re-derivation).

**Consequences.** v1 plans parse unchanged; `md-NNN` positional IDs remain
the default (stable IDs are a lint convention for gated plans). The pilot
(agentic-kit handoff program + this repo's own plans) runs 4 weeks against
the five metrics / four kill criteria in the design doc §6; a kill reverts
the hook and generator while keeping the harmless grammar extensions.

**Revisit when.** (1) "The pilot … runs 4 weeks against the five metrics / four
kill criteria in the design doc §6; a kill reverts the hook and generator" — due
about 2026-08-12; the 2026-08-21 audit measured the gate PROVEN (180 of 436 runs
caught claimed > verified, `docs/vision/24-work-frontier.md` §7) but no keep/kill
record exists (`docs/intent/questions.md` Q9). (2) "machine-evaluated triggers in
v0" were rejected as a speculative engine — a v1 reopens them only on the condition
in `docs/intent/futures.md` F9.
  - 2026-10-17, closed: (1) KEEP. `docs/intent/questions.md` Q9 was deleted 2026-08-25 (6c923358), so the citation dangles and this line is the keep/kill record. Evidence: the pre-push verify gate in `lefthook.yml` runs on every push; strict verify on main read 2117 of 2117 claimed rows verified on 2026-10-17; the 2026-08-21 audit found 180 of 436 runs caught claimed > verified (`docs/vision/24-work-frontier.md` §7). The hook and generator stay.

**Pilot verdict (2026-08-26): KEEP.** The 2026-08-21 audit measured 180 of 436 gate
runs in five days catching claimed > verified (`docs/vision/24-work-frontier.md` §7);
none of the four kill criteria in `docs/design/sdd-reconciler.md` §6 tripped. The
stop hook and the CUE shadow stay. Condition (2) has NOT fired: plan `trigger:`
values across the three consumer repos are all unique prose (the design panel of
2026-08-26 checked), so F9 stays a future and plan triggers stay free text.
ADR-026 opens annotated conditions on a different corpus (intent docs and ADR
trailers) on a different ground: the annotation itself is the demand signal, and
its runtime is not built until ≥3 exist across ≥2 repos.

**Amendment (2026-09-28): done means proven AND wired.** The verify gate is this record's
"done means proven", and it failed: it accepted claimed rows whose anchored function a named
test reached while no program ever ran it. A hand audit (`deadcode ./cmd/...`, commit
`0bcb04ac`) re-opened a first batch; the gate below found 105 more across 41 plans.
Decisions:
1. `fathom verify` (store and daemon alike) computes, over the same syntax+typed call graph
   `test_reaches` walks, whether a **product entry point** reaches a claimed row's function:
   every `func main` of a Go `package main` outside `testdata/` (bench binaries are products),
   and the `init` functions and package-level variable initializers of every package those
   link. Registered MCP tool handlers, CLI verbs, console routes and hook entries need no rule
   of their own: a handler registered by reference is a func-value edge (I23) from the binary
   that registers it. The typed pass keys a non-test `init()` and a non-test file's variable
   initializers to `<pkg>.init` (`TypedEdgeEpoch` 3), and `callgraph.AddTypedEdges` adds that
   one vertex when no `init()` was indexed — the only vertex it ever invents.
2. A function a test reaches and no entry point does is **`library-only`**: Unknown, so the
   default gate reports it and `--strict` (the pre-push gate) refuses it.
3. **`library: true`** waives it only with the row's `reason:` naming why the API itself is
   the deliverable — a split's library half naming its open wiring row, a foundation row whose
   open rows wire it, a gate harness whose consumer is a `go test` gate by design — and only
   when it predates the claim: O56's self-skip comparison applies to it, and `--since` reports
   it self-declared (I45).
4. Wiring is **n/a, named**, for a type, a non-Go symbol, test code, and a service with no
   binary at all (a library has no product to wire into). A row whose name resolves to several
   functions (one method on two implementations) is wired when any of them is.
5. The reach set is one O(V+E) walk per (store, service, watermark, graph kind), a memo group
   (`product_reach`, I51) dropped with the graph it was walked over.
**Rejected:** running `x/tools` deadcode (RTA) inside verify — it builds every binary, and it
never reports a package no binary links, which is where most of the 105 lived; treating a
signature (`http.ResponseWriter`, a cobra `RunE`) as an entry point — it wires a handler
nobody registers; a Fail in the default gate — library-only is a missing fact about the
product, the same strictness split `no-contract` already has. **Jev:** the decision port has
no role — wiring is a deterministic graph fact, and a model judging "is the API the
deliverable" would be the self-grading decision 3 refuses. **Consequences:** the 105 rows were
re-anchored on the function the product runs when the anchor was a test-only wrapper of it
(35), declared `library: true` (41: 11 split halves, 13 foundation rows with open wiring rows,
17 gate harnesses), or re-opened with a note (29).
**Revisit when.** (1) A claimed row reads `library-only` while the product demonstrably runs
its function (reflection, a build tag, cgo, a plugin) — fix the extractor's edges, never widen
the entry points. (2) `library: true` rows exceed a tenth of a plan's claimed symbol rows —
the waiver is becoming the default; require a wiring row per library row. (3) A non-Go service
with binaries adopts verify — its entry points need a rule of their own.

**Note (2026-09-29): the 41 waivers, re-audited; the pre-push gate reads the pushed range.** An
independent re-audit reviewed the 41 `library: true` waivers this amendment declared. Its check was
tip-only (does each waiver name why the API is the deliverable?), and it holds: they are gate-harness
test deliverables whose consumer is a `go test` gate by design, and split library halves, each naming
its open wiring row. The same audit showed the gap: `fathom verify --since 8a165059` reads all 41 as
self-declared, because each entered in the range that claimed its row, and the pre-push gate did not
read ranges, only O56's one-commit comparison. From push 79 the pre-push verify step runs
`--strict --since $(git merge-base HEAD origin/main)` (`lefthook.yml`, I17), so a waiver added
anywhere in the pushed range is self-declared and refused (I45), with or without a later commit
between it and the claim; with no merge-base the step verifies without `--since` and says so, and
exit 2 still fails open. It is not retroactive: the 41 are on main, so they predate every later
range. Plan rows: `docs/plans/efficiency-wave.md` EW-14 (this gate) and EW-15 (wired-check
hardening from the same audit). Amended by EW-16: `<base>` is the remote sha lefthook passes
on stdin (`use_stdin: true`), the ref the push replaces, so a stale local `origin/main` neither
blocks a legitimate push nor widens the range; a new branch or a sha this clone lacks falls back to
the merge-base and says so. Proof: `TestLefthook_PrePushVerifyReadsTheChangeRange` runs the
step's own body against a stub binary; `TestCmdVerify_StrictSince_LibraryWaiverInsideTheRangeFails`
shows a waiver committed before its claim, inside one range, passing without `--since` and failing
with it.

**Note (2026-10-17, ADR-074): decision 3's "lossless round-trip" is false today.** `gen-plan-cue` loses data on 49 of
75 active plans (keys `schema/plan` does not declare), and no gate checks the round trip. Plan CUE stays output, never
authored; `docs/plans/intent-v2.md` IV-6 completes `schema/plan` and gates a round trip over every active plan, which
restores the claim.

**Amended 2026-10-28 (ADR-087): a status vocabulary for intent records is not a lifecycle that drives process.** The rejected "authored transition tables and lifecycle enums" stands for tables that drive process. ADR-087 adds a closed CUE vocabulary that parses the statuses authors already write on decisions, incidents, futures and goals, and three conditions `fathom intent audit` checks at the current commit. It judges no edge between commits, writes no state and drives nothing: verify's contract applied to records. Edge judgment waits on ADR-087's backtest.

## Amendment to ADR-014 (2026-07-16, surfaces week-1)

The daemon's 8-day call log (docs/vision/05-surfaces.md) showed both agents
that ever reached for an off-surface tool bouncing off ADR-014's hard gate —
an error teaches abandonment, which looks identical to no-demand in the log,
so the gate was actively destroying the evidence it needed to justify itself.
Gate semantics change from hard-gate to **execute-and-flag**: an off-surface
`tools/call` or `batch` sub-call now executes normally, and the JSONL call log
records it with `off_surface:true` instead of returning a "not on the
surface" error, so demand is measurable rather than argued. Two facts this
makes explicit: surfaces are **ergonomics and measurement, never a security
boundary** — bare `/rpc` already serves the full, unauthenticated registry,
including `ingest` (writes) and `compile_layer` (LLM spend), so a scoped
surface was never doing access control; and therefore `serve-http`'s default
listen address changes from `:7575` (all interfaces) to `127.0.0.1:7575`
(loopback) in the same change — previously only the launchd plist override
made it loopback. The pre-amendment hard gate stays available behind
`Server.strictSurfaces` for any future multi-tenant shape.

`set_profile` is retired entirely (further amends ADR-010/014's stdio
clause, which had kept it valid there as advisory list-filtering): no
production caller — stdio or HTTP — reaches it any more, so stdio now always
serves the full registry. The `companion` allowlist swaps membership to the
15-tool **agent** surface (docs/vision/05-surfaces.md §3: companion 15, minus
`batch` and `brief`, plus `verify_plan` and `capabilities`, the top non-hook
tool and the discovery escape hatch respectively) and is served at the new
primary path `POST /rpc/agent`, with `POST /rpc/companion` kept as a
compatible alias. *(Amended 2026-07-24: `read_source` — the bounded raw-text
read, T5-4, docs/plans/trust-and-tokenomics.md — joined the allowlist on
measured H3-1 evidence; the surface is now 16 tools. docs/mcp-tools.md holds
the live membership.)* The four ADR-010 group surfaces (`coding`/`investigation`/
`shared`/`platform`) are unchanged and un-killed — zero observed traffic, kept
for taxonomy completeness pending the 30-day post-flip log.

**Revisit when.** (1) The four group surfaces: "kept for taxonomy completeness
pending the 30-day post-flip log" — the clock ran from 2026-07-16 with zero
observed traffic and no kill record exists (`docs/intent/questions.md` Q9).
(2) "The pre-amendment hard gate stays available behind `Server.strictSurfaces`
for any future multi-tenant shape" — a hosted or multi-tenant deployment
(`docs/intent/futures.md` F8) turns it back on.
  - 2026-10-17, fired: (1) the four group surfaces drew zero calls over the longest window the daemon's call log holds. Log: the running daemon's configured `--call-log` (its `~/.fathom/daemon/*/record.json`, `internal/console.ResolveCallLog` rule `daemon`), 124,487 records, 2026-07-07T05:23Z to 2026-10-18T03:38Z (103 days, past the 30-day post-flip clock). Calls whose `surface` is `coding`, `investigation`, `shared` or `platform`: 0 of the 19,246 records that carry a `surface` (agent 18,748, cli 456, extended 29, companion 12, modules 1); the other 105,241 records predate the field and name only a tool `group`, which is the tool's own group and not a surface. `docs/intent/questions.md` Q9 (deleted 2026-08-25) is answered here. Retirement is proposed, not made: O1165 files it as a `### Breaking` change for a later wave.

**Fired 2026-10-18 (O1165).** Condition (1) is closed, and the 2026-10-17 note above is
corrected: the retirement it proposes was already made. Amendment 2 below deleted the four
group surfaces on 2026-08-26 (HF-5, shipped in 0.6.0): `mcp.ValidSurface` admits only
`agent`, `extended` and `companion`, and `POST /rpc/coding`, `/rpc/investigation`,
`/rpc/shared` and `/rpc/platform` answer the router's unknown-surface 404, never a fallback
(`TestGroupSurfacesRetired`, `TestServeHTTPRetiredGroupSurfacesAnswerUnknown`). The call log
confirms the removal stranded no one: 0 of 19,246 attributed calls in 103 days named a group
surface. No new `### Breaking` line follows, since nothing changes in this release; a client
still pinned to a removed path moves to `/rpc/agent` for the default eight tools or
`/rpc/extended` for the rest. Condition (2): only tests call `SetStrictSurfaces`, no product
entry point sets it, and it stays, because F8 (the hosted read-only expert host,
`docs/intent/futures.md`) still names `Server.strictSurfaces` as that shape's hard gate and
keeping one flag open is free.

**Amendment 2 (2026-08-26).** The four group surfaces (`coding`, `investigation`,
`shared`, `platform`) were reachable only by URL path after the flip — no client
registration, stanza, skill, or doc pointed at them — so their zero calls prove
exposure-zero, not demand-zero (law 8 forbids reading that as a kill clock). They
are deleted on law 4's ground instead: a surface no wired client can reach is
registry weight with no consumer. `agent` (+ the `companion` alias), `modules`, and
bare `/rpc` remain; `Server.strictSurfaces` remains. Executed by
`docs/plans/honesty-fixes.md` HF-5; the trailer's condition (1) is thereby decided.

**Amendment (2026-09-27, ADR-053).** The surface reckoning shrinks the served agent
surface (25 tools: this record's base allowlist plus ADR-035's promoted verbs and
`safe_delete_check`) to a default of eight — `find_symbol`, `search`, `read_source`,
`symbol_context`, `obligations`, `verify_plan`, `blast_radius`, `review_diff`. A new
opt-in surface, `extended` (`POST /rpc/extended`, 21 tools), holds what survives beyond
the default; `/rpc/companion` stops aliasing `agent` and aliases `extended` instead, so a
client pinned to it keeps its prior tool set minus the reckoning's deletions.
Execute-and-flag (the 2026-07-16 amendment above) is unchanged — an off-surface call
still executes and logs `off_surface:true` — so SR-M3 can read fourteen days of
off-surface demand before anything returns to the default.

## ADR-019 — In-tree mirror of agentic-kit for kit-free distribution

**Status.** Accepted, amended 2026-09-01; amended 2026-10-16 by ADR-070 (the mirrors are packages of fathom's module by import-path rewrite: no kit require or replace in `go.mod`, `.vendor-commit` is the pin, vendor-check compares after reversing the rewrite); amended 2026-12-03 by ADR-120 (the agentic-kit mirror holds only fathom's closure, not a full copy).

**Context.** fathom's only private dependency is
`github.com/geoffmilleraz/agentic-kit` (ADR-009); a cold clone of fathom by
someone without access to that private repo cannot resolve it. A full `go
mod vendor` of fathom is 565MB — 538MB of it DuckDB's static libs — which is
not something to commit; the kit's own tree is small enough (low
double-digit MB at worst) to commit directly.

**Decision.** `third_party/agentic-kit/` is a committed, full mirror of the
agentic-kit tree at **exactly** the commit `go.mod`'s pseudo-version pins,
produced by `git -C ../agentic-kit archive <commit> | tar -x` (the whole
tree minus `.git`; nothing else excluded — exactness is the point, since the
drift guard below does a byte-level content compare). `go.mod` carries
`replace github.com/geoffmilleraz/agentic-kit => ./third_party/agentic-kit`.
Precedence is layered, not switched: with `go.work` active (local
co-development, sibling `../agentic-kit` checked out), the workspace's `use`
directive wins over the `go.mod` replace, so day-to-day dev is unchanged;
with `GOWORK=off` (a cold clone has no `go.work` at all), the `go.mod`
replace resolves to the in-tree mirror. Both paths are proven by `go list -m
-f '{{.Dir}}' github.com/geoffmilleraz/agentic-kit` under each mode.

`scripts/sync-vendor.sh <name>` (`task sync-kit` runs it for both) re-archives
a sibling at the pinned commit into `third_party/<name>`; it refuses to run if
the sibling lacks that commit.

**Amended 2026-09-01.** This record described a guarantee the repo did not
keep. `app-kit` — the second private module, and one fathom's observatory does
not compile without — was never mirrored: it carried a bare
`replace => ../app-kit`, so a clone without private access failed outright.
`go.work` was also COMMITTED, listing both siblings, which defeated the
mechanism above before it could run and masked missing `go.sum` entries.
Both are fixed: app-kit is mirrored on identical terms, `go.work` is
untracked and gitignored, and each mirror records its source commit in
`third_party/<name>/.vendor-commit` (the stamp, not the pin, is authoritative
— app-kit has no published version to derive a pin from, and a stamp needs no
network for anyone, which is the point of a mirror). The guarantee is now
GATED rather than asserted: `task clean-clone-check`, a `task validate`
dependency, copies the tracked tree, drops the workspace and builds with
`GOWORK=off`. It exists because this failure was invisible to every machine
that could have caught it — all of them had the siblings. `scripts/vendor-check.sh` (`task vendor-check`,
a `task validate` dependency, so part of the pre-push lefthook gate) is the
drift guard: it re-derives the pinned commit's archive into a temp dir,
content-hashes both trees (sha256 per file keyed by relative path, not raw
tar bytes — `git archive` embeds the commit timestamp in every tar entry,
which would make identical content hash differently), and fails the push if
they disagree. It skips gracefully (exit 0, warning) when `../agentic-kit`
isn't present or lacks the pinned commit — the expected case for anyone
without kit access, so the gate never blocks a consumer who was never
supposed to have the sibling in the first place.

`third_party/agentic-kit/` is excluded from `task fmt-check` / `task
cue-vet`'s file scans (Taskfile `GOFILES`, the `cue-vet` `find`): it's
upstream's code and upstream's formatting; our gate owns drift detection
(`vendor-check`), not gofmt opinions on code we don't maintain.

For a fully offline build, `go mod vendor` now succeeds standalone (the one
module that used to require private-repo access resolves in-tree); the
resulting `vendor/` directory is the consumer's own local artifact, never
committed (`.gitignore`). See docs/distribution.md.

**Why.** Avoids duplicating the 565MB DuckDB vendor problem while still
letting fathom build with zero private-repo access — the smallest mirror
that makes a cold clone self-sufficient. Content-hash drift detection (not
a manual "remember to re-sync" convention) is what makes it safe: a kit pin
bump that forgets `task sync-kit` fails the push, not silently ships a
mismatched mirror.

**Trade-off / reversibility.** `third_party/agentic-kit` tracks the kit's
own commit history size, not just fathom's needs (the pinned commit's
archive measured ~13MB against an initial ~716KB estimate, including one
~4.1MB binary that appears to be an accidental upstream commit — see
docs/distribution.md's size note). Removable entirely by reverting to a
bare `replace ... => ../agentic-kit` if kit access becomes universal; the
sync/drift-guard scripts are additive and inert without a `third_party/`
directory to check.

**Revisit when.** "Removable entirely by reverting to a bare `replace ... =>
../agentic-kit` if kit access becomes universal" — the kit repository goes public.
  - 2026-10-17, closed by ADR-070: the mirrors became packages of fathom's one module by import-path rewrite, with no kit `require` or `replace` in `go.mod` by design. Kit visibility no longer changes the mechanism, so there is no `replace` left to revert.

## ADR-020: Store backend — pure-Go SQLite (WAL) replaces DuckDB (2026-07-22)

**Status.** Accepted (2026-07-22).

**Decision.** `internal/store` gains a SQLite backend (modernc.org/sqlite,
pure Go, WAL mode) as the default; DuckDB remains temporarily behind the
same `Store` interface for migration, then is removed. Backend selection
is extension-based in a single shared helper (`store.BackendForPath`),
replacing the four independent `.duckdb` hardcodes (store.Open,
PlatformStore.load, genmanifest, platformingest).

**Why.** (1) Concurrency: SQLite WAL gives many cross-process readers
beside one writer — hooks and CLI verbs read the live store while the
daemon writes; a wedged daemon degrades to "writes pause", not "fathom is
down". DuckDB's cross-process single-writer forced daemon-stop rituals
(claim, report, store-mode compile) and made daemon wedges total outages.
(2) Distribution: dropping DuckDB removes CGO entirely — cross-compiled
single-binary releases, no 538MB of platform static libs, no
GOTMPDIR/link/deployment-target pain. (3) Fit: the audited workload is
point lookups and joins over a 26MB store — no OLAP need; all five ON
CONFLICT upserts port verbatim (SQLite ≥3.24 semantics).

**Constraints.** Fresh final-column DDL for SQLite (no ALTER-IF-NOT-EXISTS
emulation; only DuckDB carries legacy on-disk migration). Connection
pragmas: journal_mode=WAL, busy_timeout, uncapped read pool for file
stores (the SetMaxOpenConns(1) serialization is DuckDB-specific and must
NOT carry over; the sole exception is the in-memory store, whose pool is
capped at one because each modernc ":memory:" connection is a private
database). PutObservations keeps its purge-then-insert contract — the doc
comment's implied DB-level idempotency is corrected, not "fixed" with a
constraint. Migration ports the eight non-derivable tables
(semantic_claims, claim_links, claim_events, compile_runs, service_meta,
commits, knowledge_cards, doc_summaries — the last two because they are
LLM-derived enrichment a re-ingest does not rebuild in practice, so
"derivable" would mean silently lost); only observations/fingerprints
rebuild by re-ingest.

## ADR-021: Extraction v2 — language truth, tool identity, typed edges, tree-sitter (2026-07-22)

**Status.** Accepted (2026-07-22); decision (1) amended 2026-10-24 (an OPC zip model container a dialect claims is read, below).

**Decision.** Four connected corrections to how fathom understands source:
(1) One language registry: the extractor registry becomes the single
source of language identity; `langFromPath`'s parallel 10-language table
is deleted. Binary files are detected (NUL-byte sniff) and excluded from
line counting; unclassified files are surfaced, never silently bucketed.
(2) Tool identity: extractor dispatch moves from path-only lookup to a
pass-3 classifier — content + path + a per-ingest sibling index —
returning a ToolKind that keys extractor registration. Helm templates,
kustomizations, compose, k8s manifests, CUE modules, timoni bundles,
OpenAPI documents, and generated files are recognized as what they are.
(3) Typed Go call edges: an additive enrichment pass (go/packages +
go/types) resolves the ambiguous-method residue into edges with kinds —
direct, interface-dispatch (edge-set to implementers), unresolved —
carried on core.Edge, never mutating the existing syntax-derived Calls
contract; verify counts dispatch-sets honestly as "reached via any of N".
(4) Tree-sitter (wazero/WASM, never CGO — coherence with ADR-020) becomes
the extraction engine for new-language breadth, gated per language by the
calibration corpus.

**Why.** The index's authority is fathom's product. An index that
line-counts a Mach-O binary as 423K lines of code, renders 14 of 24
supported languages as "other", silently drops every Helm chart's
templates, and refuses call edges for any method name two types share is
not yet authoritative. Each correction removes a class of silent
wrongness; none adds runtime machinery.

**Addendum: Kotlin and Java as syntax-only languages (wave P2, 2026-09-17).**
The Long Code Arena bench run (`docs/bench/readings/lca-run-1-reading.md`)
had 12 Kotlin and 8 Java tasks of 40; wave P1 (O69) disclosed Kotlin's
missing extractor but left the question open for Java. Investigated and
resolved: **Java was already extracted**, not merely classified —
`extractor.NewJavaExtractor()` (CGO tree-sitter bindings, ADR-013) has been
registered in `fusion.New` since before this wave, covering classes,
interfaces, enums, records, and methods; wave P2 closed its remaining gap
(fields, imports — `KindJavaField`/`KindJavaImport`) without moving it off
CGO — that migration is XT-6b, a separate, not-yet-triggered slice this wave
does not pull forward. **Kotlin had no extractor at all** and is genuinely
new: `extractor.NewTSExtractor("kotlin")` (§4's wazero/WASM engine) is now
registered for `.kt`/`.kts`, backed by `internal/extractor/tsengine/
grammars/kotlin.wasm` — fwcd/tree-sitter-kotlin (not an official
tree-sitter-org grammar) pinned at tag 0.3.8, commit
`e1a2d5ad1f61f5740677183cd4125bb071cd2f30`, built by the same zig-cc/
wasm-opt recipe as the original four blobs (sha256 in
`internal/extractor/tsengine/grammars/PROVENANCE.md`). Unlike Python/JS/
Ruby, Kotlin has no CGO incumbent to calibrate against — §4's "new-language
breadth" clause applies directly, not the calibration-gate clause. Proven
live on two real subjects (shallow clones, deleted after): bumble-tech/appyx
(Kotlin, 549 files) — 6,725 symbols where the O69 finding was ~165; jhy/jsoup
(Java, 313 files) — 7,559 symbols including 806 fields and 1,912 imports
that predate this wave's Java coverage fix. Full account: `.fathom/
observations.md` O79.

**Amendment (2026-10-24, owner ruling (b), lane simulink): an OPC zip model container is read
when a dialect claims it.** Decision (1)'s "binary files are detected (NUL-byte sniff) and
excluded" keeps its rule for every file but one class: content whose first four bytes are the
zip local-file signature `PK\x03\x04` (the gate checks that signature, never that the package
opens; opening it is the reader's work, under the caps below) whose extension a dialect manifest's `match.container`
(`{format: "opc-zip", extensions: [...]}`, each one of the manifest's own `match.extensions`,
checked at load) claims. The first is the Simulink `.slx`: the model is a zip of XML parts, so a
NUL sniff that excludes it hides every block of a model-based codebase. The exemption is one
rule, `fusion.binaryExcluded` (`connector.ClaimedModelContainer`), asked by every fusion read
path in place of `connector.IsBinary` (ingest's extract sink, the one-file refresh, the harness's
`ExtractForBench`, the file resolver and the doc-xref, route, policy, alert, Lambda, Jenkins,
log-template, shebang and Unity passes; `TestBinaryGateIsTheOnlySniff` holds the count at one).
Surfaces that serve text (`read_source`, the client's sources, the tree and reference scans,
the corpus reader, the service-ref analyzer) keep `IsBinary`: a package is not text to show. The
dialect reads the package in memory, never on disk, under these caps, each enforced while it
reads and none taken from a size the package declares: `extractor.SimulinkMaxEntries` 4,096
entries listed (an entry name listed twice is refused); `SimulinkMaxInflated` 32 MiB inflated
across the parts it reads, which is the bound on bytes; `SimulinkMaxRatio` 200 bytes inflated
per compressed byte the inflater actually consumes (counted through `zip.File.OpenRaw`, a part's
CRC-32 checked, its declared size never trusted past one byte); `SimulinkMaxDepth` 1,024
levels of element (or `.mdl` brace) nesting, a spliced system's counted from the model;
`SimulinkMaxElements` 524,288 elements or brace nodes and `SimulinkMaxBlocks` 65,536 blocks
across a model's parts, counted as each start tag is read; `SimulinkMaxValue` 64 KiB per value
the reader keeps; `SimulinkMaxStartTag` 1 MiB and `SimulinkMaxAttrs` 256 attributes per start
tag, checked on the part's bytes before the tokenizer builds the tag (the tokenizer stays strict,
so each attribute carries the `=` the check counts; `TestSimulinkDecoderStrict` enforces it);
`SimulinkMaxPath` 16 KiB per block path; and `SimulinkMaxPathBytes` 32 MiB three times over per
model: of block paths, of its distinct signals' endpoint paths (`len(Src)+len(Dst)` summed), and
of the Calls the extractor emits for it (blocks sharing a path each carry its calls), the first
two an `ErrSimulinkCap`, the third a file that yields nothing. Short names pass a byte cap, so
counts are capped beside them (2026-10-26): `SimulinkMaxSignals` 65,536 distinct signals and
`SimulinkMaxCalls` 65,536 emitted Call entries per model, and `SimulinkMaxModelRefs` 4,096 model
references per model from any of `graphicalInterface.json`, its `.xml`, the inline
`GraphicalInterface` or a `.mdl`'s; the `.json` is decoded as a token stream, never a tree, no
string in it past `SimulinkMaxValue` (checked on its bytes first), no value nested past
`SimulinkMaxDepth`, each reference one element of the shared budget. Each is an
`ErrSimulinkCap`, never a truncated list, and a model-references part over a cap or not parsing
(data after its top-level value included) refuses the whole model as a system part does. An endpoint resolves to a block index and a
signal is deduped on its pair of indexes, so no path is hashed per endpoint and each is built
once; and `.mdl` lines of at most `MaxSimulinkLine` 4 MiB, a longer one a cap error, never a
partial model. The calibration corpus's largest model sits far inside each (depth 38, 96,366
elements, 5,801 blocks, a 411-byte value, 24.7:1, a 244-byte start tag, 13 attributes, a 304-byte
path, 569,136 bytes of paths, 1,316,079 bytes of signal endpoints, 660,200 bytes of Calls, 6,665
distinct signals, 6,665 Call entries, 4 model references). `TestReadSimulinkModelHeapBound` runs
the extractor (`ExtractDoc`, which reads the model and emits its rows) on each adversarial shape,
for `.slx` and `.mdl`, in a child process and holds its peak resident set (the kernel's high-water
mark) within 8x the inflated budget, 256 MiB, of an empty model's, and checks each refused shape
ends in the cap it is named for; a shape that models ingestible input fits the 2 MiB fetch cap
(the `.mdl` element flood and the `.slx` attribute flood, 3.1 and 10.7 MB, are read only by a
direct caller). The shapes: an element flood and a block flood to their caps, an attribute flood
(one start tag of 3.9M attributes, refused) and 15,000 tags at the attribute cap, deep long names
(200 or 120 nested blocks of one 16 KiB name, refused by the path cap) and long names at the
path-bytes cap (2,040 children of a 16,000-byte name), endpoint fan-out (100,000 or 75,000
branches at depth 6), fan pairs (children of a 16,000-byte name, every pair joined: 700 or 64
refused by the signal bytes, 32 inside the caps; a 40,000-byte parent refused by the path cap),
hashburn (one leaf the destination of 500,000 or, in a `.mdl`, 80,000 endpoints at a 16,000-byte
path; at a 983 KB path refused by the path cap), short fan pairs (700 or 260 one-letter children,
every pair joined, refused by the signal count), duplicate sources (8,300 blocks named A, one line
to 1,000 two-letter blocks, refused by the call count), refflood (878,537 model references, a 1.2
MB package, refused by the reference count), hugeref (one 30 MiB BlockPath in a 1.9 MB package,
refused by the value cap) and a `.mdl` property flood. Measured 2026-10-26 on macOS arm64 (peak resident set from getrusage), each shape 3 runs, the
maximum taken: the most any shape is 143 MiB over (the `.slx` fan pairs, refused, and the `.slx`
hashburn at the cap); the `.mdl` maximum is 61 MiB (the block flood); refflood 66 MiB, hugeref 66
MiB, short fan pairs 140 MiB (`.slx`), duplicate sources 9 MiB. Round 4's 195 MiB `.mdl` figure was
a hashburn of 500,000 endpoints, an 11 MB file ingest's fetch cap never reads. Before these caps,
refflood reached 456 MiB over and 5.7 s of CPU and hugeref 130 MiB, measured (Linux, VmHWM) on
round 6's S5-R2 packages of 2.9 MB and 5.6 MB, which are past the fetch cap, not on the 1.2 MB and
1.9 MB shapes above; re-measured on those committed shapes with the reader of 97eede986 (the commit
before S5-R2), on macOS arm64 (peak resident set from getrusage), 3 runs each, the maximum taken,
refflood is 481 MiB over an empty model's and 0.9 s of CPU and hugeref 127 MiB, against 66 MiB and
67 MiB with the caps on the same machine (command: `go test -c ./internal/extractor`, then, with no `FATHOM_SIMULINK_HEAP_INPUT` set, `<test binary> -test.run '^TestReadSimulinkModelHeapBound$' -test.v`: the test writes each shape from its builders to a temp file, runs the child mode on it (`FATHOM_SIMULINK_HEAP_INPUT=<that file>`) and logs the peak over an empty `.mdl`'s) at that commit. Also before these caps, short fan pairs 490,000 signals
at 189 MiB, and duplicate sources 8.3M Call entries, which failed a whole service's ingest at the
store; before round 4's signal caps, fan pairs reached 465 MiB and 19.6 GB of emitted Calls and
the hashburn 361 MiB and 43 s of CPU. `TestSimulinkHashburnCPU` holds each hashburn within the
2,000 ms `max_file_ms` bar of process CPU (1.2 s at most measured), and
`TestSimulinkResolveHashWork` resolves one line of 1,000,000 endpoints on a 16 KiB path within 2x
(plus 50 ms) the CPU of a one-byte path, which a path-keyed dedupe fails (711 ms against a 125 ms
bound; the reader 31 ms). These three run without the race detector in validate's
`simulink-gate` step. A package over a cap, one that does not parse, a `.slx` that is not a zip package (a Git LFS
pointer) and a text-package `.mdl` yield no
symbols, never a partial model, and their extract returns `extractor.ErrModelRefused` wrapping the
reader's error, which ingest counts on `Report.ModelsRefused` (printed as `models-refused` and `models_refused` in `fathom ingest`) and names in one stderr line
(I38: a refused model is never an empty file stored without a trace; no store change). Ingest's 2 MiB `MaxExtractSize` still applies, to the compressed bytes. Every other
NUL-sniffed file stays excluded, a `.zip`, `.docx` or `.mlx` included, until a manifest claims
its extension. Plan row: LB-F587 (`docs/plans/language-breadth.simulink.md`). **Decision
models.** None applies (ADR-073; DP-41 enforces): whether a file is a claimed container is a
byte signature and a manifest lookup, so there is no typed question for the port to ask; with
provider `none` the rule runs whole, and there is no opt-out beyond the manifest, which a
dialect that drops `match.container` withdraws. Measurement: the dialect's reading
(LB-Q-simulink), whose throughput counts compressed bytes, `TestReadSimulinkModelCaps`, `TestReadSimulinkModelRealRatio`, `TestReadSimulinkModelAdversarial`,
`TestReadSimulinkModelSignalBytes`, `TestSimulinkExtractDocOutputBound`, and
`TestReadSimulinkModelCountCaps`, `TestReadSimulinkModelRefCaps`,
`TestReadSimulinkModelRefsPartRefused`, `TestReadSimulinkModelJSONRefsSpendElementBudget`,
`TestIngest_RefusedSimulinkModelKeepsService` (the count), and `TestSimulinkCalibrationIdentity` (with
`CALIBRATION_DIR` set, the 194 calibration models' per-model counts and two digests, sha256 over
the sorted `Src\x00Dst` signal lines and over each emitted node's name and sorted Calls, against
their golden). **Revisit
when** a claimed container's caps refuse a real calibration model (raise them with the
measurement), a second container format (a `.mlx`, an `.sldd`) is claimed (the format list
grows), or a serving surface needs a package's parts as text.

## ADR-022: MCP server stays bespoke, not `kits/mcp-server` (2026-07-23)

**Status.** Accepted (2026-07-23).

**Decision.** `internal/mcp.Server` (ADR-010) remains a from-scratch JSON-RPC
2.0 dispatcher — its own `Handler` table, its own stdio `Serve` loop, its own
`toolEntry`/group bookkeeping — rather than adopting agentic-kit's
`kits/mcp-server` (`mcpserver.Server`, composed over
`foundations/agent/tool-registry`). Records the deliberate non-adoption from
Phase K (K4-1, `docs/plans/kit-uplift.md`).

**Why (read both implementations, not assumed).** The kit's v1 is
deliberately **tools-only**: `initialize`/`ping`/`tools/list`/`tools/call`
only — `prompts/list`, `resources/list`, etc. return `-32601` by design
(`kits/mcp-server/doc.go`), and it has no tool-group or surface concept at
all — one flat `toolregistry.Registry`. Fathom needs exactly what the kit
doesn't have and actively uses today: tool groups gated per-surface
(ADR-014's scoped surfaces — the former `set_profile` RPC was retired in the
surfaces redesign), plus canned `prompts/list`+`prompts/get` and
`resources/list`+`resources/read` (`internal/mcp/meta.go`). Fathom's ~80+
tool handlers are also directly coupled to its own `QueryInterface`
(store/call-graph backed) with hand-maintained JSON schemas; porting them
onto `toolregistry.Tool` wrappers would be a full-surface rewrite for zero
behavioral gain — the kit's dispatch core (framing, batch-array rejection,
oversized-message resync) is solid, but fathom would still have to build the
surface/group/prompts/resources layer *on top of it*, so adoption relocates
work rather than removing it. Fathom's call log also carries
`service`+`group`+`surface`+`origin` dimensions (`internal/mcp/calllog.go`)
that the adoption-measurement program depends on; the kit's call-log entry
(`ts, method, tool, duration_ms, is_error`) carries none of them.

**Honest trade-off.** Fathom forgoes, for free, engineering the kit has
already hardened: DNS-rebinding `Origin` validation on Streamable HTTP, W3C
`traceparent` propagation, a documented oversized-message resync policy, and
JSON-RPC batch-array rejection. `internal/mcp`'s HTTP path and resync
handling have not been audited to the same standard — accepted debt, not an
oversight. If the kit grows surface/group/prompts/resources support,
revisit; today adoption would cost a full rewrite to buy back functionality
fathom already has.

**Revisit when.** "If the kit grows surface/group/prompts/resources support,
revisit" (`docs/intent/futures.md` F11). The accepted debt — unaudited HTTP
`Origin` validation, `traceparent`, resync policy, batch-array rejection — is
reopened by any hosted deployment (law 9, F8).

## ADR-023: Evaluation stays bespoke — `calibration/` + `internal/verify`, not `kits/eval-runner`/`qa-harness` (2026-07-23)

**Status.** Accepted (2026-07-23).

**Decision.** Fathom's two evaluation instruments — `internal/verify` (the
`fathom verify` static proof-gate: `Task`/`Criterion`/`Expect` checked
against a code index — symbol presence, tier, test-reaches, contradiction,
spec coverage; explicitly STATIC, never asserts `runtime_pass`) and
`calibration/` (a bash harness measuring per-language extractor **symbol
recall** against a golden/proxy-oracle corpus) — stay bespoke rather than
adopting agentic-kit's `kits/eval-runner` / `foundations/quality/qa-harness`.
Records the deliberate non-adoption from Phase K (K4-1).

**Why (read both kit packages, not assumed).** The kit's eval unit of work
is a **scenario scored by an LLM judge** against a cassette-replayed corpus,
budget-guarded, with a regression gate against a committed baseline. That is
evaluation of **agent/LLM output quality**. Fathom's two instruments
evaluate neither: `internal/verify` mechanically checks whether claimed code
facts are backed by index evidence — no judge, no scenario, no cassette, a
deterministic pure function of `(Plan, Evidence)` — and `calibration/`
mechanically counts extractor symbol recall against a proxy oracle. Bolting
either onto the judge-scored scenario model would be a category error, not a
reuse win — there is no LLM call to judge in either.

**Honest trade-off.** `calibration/` is bash, not Go — no `-race`/`go test`
coverage, no cassette replay, no committed-baseline regression gate the way
`qa-harness` scenarios have; `internal/verify` has no budget-governed LLM
lane because it makes no LLM calls to govern. If fathom later adds an
LLM-judged evaluation lane (e.g. grading LLM-enriched knowledge cards),
*that* lane is the natural `qa-harness` adoption point — parked as a named
ask with a second-consumer trigger (`agentic-kit/docs/plans/
fathom-uplift-asks.md`, FA-12) rather than forced here.

**Revisit when.** "If fathom later adds an LLM-judged evaluation lane (e.g. grading
LLM-enriched knowledge cards), *that* lane is the natural `qa-harness` adoption
point" — FA-12's second-consumer trigger (`docs/intent/futures.md` F12). **Fired 2026-09-25 by ADR-046 (the assess lanes). Owner's disposition: evaluation stays bespoke; `qa-harness` is evaluated as the assess lanes' corpus and baseline once M-A1's adjudicated sample exists, because before it there is nothing for the harness to replay or gate against.**

**Amendment (2026-10-10, ADR-067).** "Explicitly STATIC, never asserts `runtime_pass`" is narrowed to what static
protects: `fathom verify` never executes a test or a command. It reads attested evidence. `runtime_pass` reads the
newest attested run in `test_runs` for a row's certifying tests (TC-29): Pass or Fail with the run's commit and age,
Unknown when none exists. It stays informational and never changes a row's status. Invariant I8 is amended with it,
and the deferred `cmd` oracle D0-1 is retired as superseded.

## ADR-024: Pack taxonomy adopted as vocabulary, not machinery (2026-07-23)

**Status.** Accepted (2026-07-23), amended phase O (2026-07-29).

**Decision.** Fathom's various pluggable, data-shaped things — extractors,
the layer catalog, a project's own `.fathom/` content, and a still-hypothetical
"explain this external technology" pack — are named as four **strata**, each
with its own authorship and trust model, recorded in full in
`docs/design/pack-taxonomy.md`:

| Stratum | Fathom realization today | Authored by | Trusted via |
|---|---|---|---|
| dialect | extractors + tool identity (code, not packs) | fathom | golden tests, deterministic |
| provider | does not exist — parked pack type | fathom or vendor | eval-gated, staleness vs. an UPSTREAM |
| platform | `.fathom/` project packs (an org's own obligations/rules/bindings) | the org | compiled from an org corpus; on-disk eval evidence required (D3) |
| concern | the layer catalog + rule packs + analyzers | fathom + org extensions | eval-gated embedded; entry-conditioned growth |

This is **vocabulary layered onto mechanisms that already exist** — no new
subsystem. `#Layer` (`schema/semantic/schema.cue`) gains one additive field,
`stratum: "concern" | "platform" | *"concern"`, decoded by
`internal/semantic.LoadLayerIn`/`ListLayersIn` exactly like every other
manifest field; the four shipped packs (`obligations`, `findings`,
`adr-rules`, `spec-bindings`) are all annotated `stratum: "concern"` —
including `obligations`, whose corpus (`CLAUDE.md`, `ADR.md`,
`docs/plans/README.md`) is as org-specific as content gets, but whose
pack (prompt, corpus-selector pattern, eval fixtures) is authored and
gated by fathom once and shipped identically to every adopting repo — see
`docs/design/pack-taxonomy.md`'s "The obligations call" for the full
reasoning distinguishing pack authorship from compiled-corpus content.
`fathom layers list`/`show` and `docs/layers.md`'s catalog display the
field; no enable/disable semantics change.

**Two pack types are parked with named triggers, not built:**
- **Provider pack type** (TX-3, `docs/plans/pack-taxonomy-adoption.md`) —
  explaining an external technology's resource semantics, the first pack
  type whose corpus would drift against an UPSTREAM rather than against
  this repo's own churn (a genuinely new watermark kind). **Trigger:** a
  named consumer plus one concrete provider whose resource semantics an
  indexed service actually needs.
- **Practice/concern pack library growth** beyond the shipped catalog
  (TX-4, same plan) — e.g. a well-architected review pack, a compliance
  pack. **Trigger, per pack:** a real consumer with a real corpus, eval
  fixtures, and a kill criterion — the playbook pack's documented "≥15
  findings" condition (ADR-016 §4.6's entry-conditioned-growth clause) is
  the model every future concern pack's admission case should cite.

**Why.** `adr-rules` and `spec-bindings` sat eval-perfect with zero
production claims for weeks (`docs/dogfood-observations.md`) — a pack
library, or a fourth pack type, built ahead of a named consumer is theater,
not progress. Naming the taxonomy now — while deliberately building only
the one-field schema addition it requires — lets every future pack-shaped
design question ("what kind of pack is this, who's allowed to author it,
how does it earn trust?") answer by lookup instead of re-derivation,
without pre-building either parked type's machinery on spec.

**Formalizes ADR-011.** The platform stratum is ADR-011's "organization-
specific content is configuration, never product" given a stable name and
the trust mechanism (`.fathom/` project packs, D3's live on-disk
`eval/RESULTS.md` check) that already implements it.

**Trade-off / reversibility.** Zero new machinery means zero new sunk cost
if the vocabulary doesn't stick — the only artifact that outlives a
taxonomy nobody uses is one additive, defaulted CUE field. Naming
`provider`/further `concern` packs ahead of their triggers would invert
this ADR's own reasoning, so both stay recorded-not-built until a named
consumer arrives.

**Amendment (phase O, 2026-07-29, `docs/design/platform-modules.md`).**
The platform stratum's only realization above (`.fathom/` project packs)
had a finding: N repos meant N copies of the same org knowledge, N
compiles, N independent drift clocks, zero shared freshness story. Phase O
adds the platform stratum's actual DISTRIBUTION vehicle — a platform
module (compiled once, centrally, portable, eval-gated) that a consumer
repo *binds* via `.fathom/modules.cue` (schema `schema/binding/`), served
through the same forced channels (edit-hook, `obligations` tool) the
excellence benches already proved, module-tagged and never silent on an
unmounted binding. `.fathom/` project packs remain correct for genuinely
repo-specific rule authoring; copying org-wide content into them is now
the anti-pattern this amendment steers away from. See
`docs/design/platform-modules.md` for the full design and
`docs/use-cases/platform-modules.md` for the adoption path.

**Revisit when.** (1) Provider pack type (TX-3): "a named consumer plus one
concrete provider whose resource semantics an indexed service actually needs"
(`docs/intent/futures.md` F5). (2) Concern pack growth (TX-4): "per pack: a real
consumer with a real corpus, eval fixtures, and a kill criterion" (F6). (3) A
`.fathom/` project pack found copying org-wide content — the amendment's named
anti-pattern — becomes a platform-module binding instead.

**Trigger (1) fired 2026-10-09 (owner decision D11).** A named consumer (fathom, which already pins app-kit and agentic-kit and adopts the environment kit) and two concrete providers (app-kit, the environment kit) exist. The provider stratum is renamed `tech` (the word collided with decision providers and infrastructure providers) and promoted by ADR-061 (proposed): a tech pack is deterministic data read from the repository's own pinned copy, so the upstream watermark this record parked is not needed (freshness is the pin). A cousin of trigger (3)'s anti-pattern, a kit's content copied into `.fathom/`, has a measured instance in this repository (`docs/design/fathom-dir.md` §3 a); ADR-061 answers it with the pin, not a module.

## ADR-025: DuckDB backend deleted outright — SS-8 executed (2026-07-23)

**Status.** Accepted (2026-07-23).

**Decision.** ADR-020 made SQLite the default store backend but kept the
DuckDB backend compiled in as `migrate-store`'s read source for the fleet
migration, deferring its removal (SS-8, `docs/plans/store-sqlite.md`)
behind an explicit trigger: *"the operator runs migrate-store on the fleet
DB and the daemon runs a full day green on sqlite."* That trigger fired —
the fleet store migrated 2026-07-23T01:56:17Z
(`workspace/logs/store-migration-stamp.txt` on the fleet checkout) and the
daemon ran green on SQLite through the day. This ADR records the execution:
the DuckDB store file under internal/store (DuckStore over the
go-duckdb/v2 driver), its test file, the non-derivable migration file
(MigrateNonDerivable), and the migrate-store CLI verb under cmd/fathom are
all deleted outright (historical names, none exists at HEAD;
`internal/store/backend.go` and `internal/store/sqlite.go` are the living
successors), along with the DuckDB
driver, its per-platform bindings, and every indirect dependency that
existed only to support them (`go mod tidy` also dropped `apache/
arrow-go`, `klauspost/compress`, `klauspost/cpuid/v2`, `pierrec/lz4/v4`,
`zeebo/xxh3`, `google/flatbuffers`, `go-viper/mapstructure/v2`,
`goccy/go-json`, `golang.org/x/exp`, `golang.org/x/telemetry`,
`golang.org/x/xerrors` — none of these served anything but DuckDB/Arrow).

**`migrate-store`'s fate, decided explicitly.** The plan's own text ties
CGO's continued presence entirely to `migrate-store` needing the DuckDB
driver as its read source (`docs/distribution.md`'s pre-SS-8 CGO note:
"still compiled in only because `migrate-store` needs it as the source
backend for the DuckDB→SQLite migration"). Once the fleet migrated, keeping
`migrate-store` — and therefore the DuckDB driver, and therefore CGO for
the store — would have defeated SS-8's entire point for a tool with no
remaining live purpose: a straggler store that still needs migrating can be
migrated with a pre-SS-8 build of fathom, which remains available via git
history/tags. The command is removed, not deprecated-in-place.

**`store.BackendForPath` stays loud, never silent.** `.duckdb` remains a
*recognized* extension in `storeExtensions` — so `ResolveStoreFiles` still
detects a same-stem collision between a leftover pre-SS-8 file and a
`.sqlite` sibling, and the `.sqlite` file still wins with a warning, exactly
as before — but `BackendForPath` now refuses to ever open a `.duckdb` path,
returning a typed error naming the file and pointing at a pre-SS-8 build.
`PlatformStore.load` therefore fails loudly (not silently, not by ignoring
the file) if a *lone* `.duckdb` file with no `.sqlite` sibling would win a
stem — the correct behavior for a store extension whose backend no longer
exists. The `""` in-memory convention (`store.Open("")`,
`BackendForPath("")`) now opens an in-memory `SQLiteStore` rather than an
in-memory `DuckStore` — a behavior change ModeFaux/session-mode callers do
not observe (both are process-local, discarded on `Close`).

**Consequence: fathom is pure Go except tree-sitter.** `internal/store`
builds and passes `go test -race` under `CGO_ENABLED=0` with zero
workarounds — proven, not asserted, as part of this change. `CGO_ENABLED=1`
and `MACOSX_DEPLOYMENT_TARGET=14.0` remain required for the full `fathom`
binary and `task validate`, but the reason has changed: it is now solely
the tree-sitter extractor bindings (ADR-013,
`internal/extractor/treesitter`, unconditionally imported by nine
language extractors) that need CGO. Moving those to the wazero/WASM engine
(ADR-004's documented future path, already how Python/JS/TS/Ruby extract
via `internal/extractor/tsengine`, ADR-021 §4) is XT-6b's separate,
not-yet-triggered slice — this ADR does not touch tree-sitter.

**Not touched.** The live fleet store, the always-on `serve-http` daemon,
and `workspace/db/fleet.duckdb` (the on-disk rollback file from the
migration) are all outside this change's scope by design — SS-8 is a
source-tree removal, not a fleet operation. `fleet.duckdb`'s deletion is
the operator's manual step to take once satisfied it is no longer needed.

**Revisit when.** (1) XT-6b: "Moving those to the wazero/WASM engine … is XT-6b's
separate, not-yet-triggered slice" — the sole remaining reason for `CGO_ENABLED=1`
(ADR-066; was `docs/intent/futures.md` F1). (2) "`fleet.duckdb`'s deletion is the operator's
manual step" — done: `workspace/db/` held no `.duckdb` file on 2026-08-25.
  - 2026-10-17, fired and done: (1) XT-6b. ADR-066 removed the last CGO tree-sitter binding (LB-F19, `docs/plans/language-breadth.md`; `go.mod` carries no tree-sitter module) and states it fires this trigger. `docs/intent/futures.md` F1 no longer exists (closed by ADR-066), so the citation is repointed to ADR-066.

## ADR-026: The evidence plane — intent corpus, unproven claims, change records (2026-08-26)

**Status.** Accepted. **Type.** Architecture / process. Design:
`docs/design/evidence-plane.md` (panel-reviewed; findings disposed there §12).
Plan: `docs/plans/evidence-plane.md`; the honesty fixes it forces:
`docs/plans/honesty-fixes.md`.

**Context.** Three repositories now carry Project Intent (`docs/intent/`, agentic-kit's
practice): human-authored living docs whose every entry carries an expiry condition
(`Done when`, `Promote when`, `Drop if`, `Revisit when`), invariants with an honest
enforcement column, and decision records with revisit trailers. Fathom already makes
binding documents checkable (obligations, adr-rules, the custodian, `verify`, the
sweep) and ignored this corpus. The owner asked whether fathom should absorb the
concepts, optionally; whether "honesty debt" should be tracked; whether fathom should
be more git-aware — without bloating agent configuration.

**Decision.**
1. *Corpus, not engine.* `internal/intent` parses the router, the living docs, and
   decision records deterministically; fathom never edits them, never evaluates
   prose, never reads `docs/vision/`. Capability `intent-corpus` is on when the
   router exists and off-able; off silences delivery, never the verb.
2. *Annotated conditions only.* A condition line may carry one `{oracle: …}` block
   (plan tokenizer; classes `index`, `plan`, `lexical`, `date`; `cmd` deferred);
   unannotated conditions are human-judged. Evaluation runs only in the verb, never
   in a hook. Every verdict transition is recorded first-seen in a separate
   `~/.fathom/intent-ledger.jsonl`; "decided" is derived from the record's own diff
   after that timestamp. The runtime is built only after ≥3 annotations exist across
   ≥2 repos (K0).
3. *Unproven claims, never a score.* `fathom intent audit` lists plan rows that fail
   or carry no contract (from the verify ledger at HEAD), `VIOLATED` invariants,
   invariants and `Done needs` naming tests or gates that do not exist, and
   fired-undecided conditions — each with a remedy, capped per kind, no total
   presented as a grade.
4. *No new channel.* No MCP tool; no edit-time injector (the pre-edit guard path is
   fed by `fathom intent export --guard`, a proposal a human applies); the session
   attention line is the custodian's, extended, under a new 3,200-byte whole-primer
   cap; the stanza's obligations sentence is amended, no line added; global agent
   config gains nothing.
5. *Change records.* Ship now: plan-archive absorption via git history (commits that
   touched non-plan paths), `commit` on thread and ledger rows, a shell commit-msg
   advisory in the init MANUAL block, and the custodian kind
   `adr_references_resolve`. Defer the Go change-record kinds and cut `changes impact`.

**Alternatives rejected.** The broad form (fathom owns propose/decide/close) — wins
if decision latency, not detection, ever measures as the bottleneck. A CUE intent
catalog (DP-1) — wins if a second tool consumes intent as data (`export --cue`).
Compiling intent docs through the LLM layer — wins if a measured precision gap
appears. An edit-hook intent block — wins never: the guard path already exists and
the payload ceiling has no residual. A second attention line — never.

**Consequences.** One verb with two subverbs, two doctor rows that never FAIL, one
ledger file added to the compatibility surface, `internal/pathglob` promoted,
`internal/verify.ParseAnnotation` exported, `internal/adr` extended, the reconciler's
forward registry gains `plan` and `date`. The practice's own rejections of lint tools
and generated registries are honored by construction: prose stays human, nothing
generated is edited.

**Preserves / forecloses.** Preserves F18 (federation) by taking a root, never a fleet;
preserves DP-1's CUE face as output. Forecloses nothing documented.

**Deferred.** `cmd` oracle; change-record custodian kinds; unproven sources U6–U10;
LLM compile of the corpus; `export --cue` — each with its trigger in the design §9.

**Revisit when.** (1) Any kill clock in the design §8 fires — K0 (fewer than three
annotations), K1 (annotated conditions decided no faster than human-judged), K3
(no verb use), K5 (the attention line ignored), K-plane (no session outside this
repo uses it). (2) agentic-kit records a decision refusing annotations in its
template docs (Q18, answered: agentic-kit decision 0001, rejected 2026-10-17). (3) The practice ships its own evaluator. (4) A second tool
wants intent as data (`export --cue`). (5) Plan `trigger:` vocabulary actually
repeats across two repos (the real F9). (6) Decision latency measures as the
bottleneck the broad form would remove.
  - 2026-10-17, fired: (1) K0 and (2) both. The clock row is 2026-08-27 and day 30 passed on 2026-09-26 with no hand-written annotation (0 of 154 conditions); agentic-kit decision 0001 was rejected 2026-10-17 (`third_party/agentic-kit/docs/intent/decisions/0001-condition-lines-may-carry-oracle-annotations.md`), which answers the question this ADR cited as Q18 (deleted from `docs/intent/questions.md` the same day). Consequence: `docs/plans/evidence-plane.md` EP-16, EP-17 and EP-18 are dispositioned `[-]` deferred with K0 as the trigger.
**Fired 2026-10-17 (K0, ADR-074):** 0 of 154 conditions carry an annotation, past the clock (kit decision 0001's
thirty days ended 2026-09-26), so the annotation runtime is not built; recorded as kit 0001's rejection is. CX-21's
evaluator code stays and has no inputs. Trigger (5) measured the same day: not fired (F9).

**Amended 2026-09-25 (custodian DP-3, DP-4): the doctrine plane's two computed views,
and decision 1's "never reads `docs/vision/`" narrowed to the corpus.** Vision 23 §2
accepted the vision promotion pipeline and goals-as-bets before this record, and the
custodian plan kept both rows open after it; decision 1's clause, read literally, forbade
the first. Its reason was compiling aspiration into rules. So: (1) the intent *corpus*
(conditions, invariants, surfaces, the audit and every U-kind) still never reads
`docs/vision/`; (2) `fathom intent doctrine` reads the vision series the router's docs
map names for its *promotion metadata only* — a header `Status:` line or a status the
index entry leads with, condition labels its author wrote, plan and decision pointers in
its header or index entry (plans resolved in `docs/plans` or `docs/plans/archive`, rows
counted by the plan parser, claimed not proven), relative markdown links, and dates —
and reports per vision a computed stage (`landed` only from the rows of the plans it
declares as its own, never from a status word or a plan it merely cites), broken links,
an undated or unstated promise, and a for-review promise with no plan past 30 days;
nothing is compiled, evaluated, edited or scored; (3) a scope goal is a pre-registered
bet — a `{bet, instrument, threshold, review}` block on its `Done when:`, tokenized by
the plan tokenizer, the instrument resolved to a registered `fathom` verb, a Taskfile
target or a repo script — or it is refused at load, and a passed review date is listed
as due for a human; a bet-only block never counts as an oracle annotation, so K0 cannot
be inflated by the surface that enumerates bets, and one outside a goal is named as
misplaced; (4) one doctor row, `doctrine`, warns and never fails; no MCP tool, no hook,
no injected channel. **Revisit when.** A vision finding is
reported as a rule, an obligation, or an unproven claim anywhere (the narrowing has
leaked); bet blocks are mistaken for oracle annotations in K0's count; or the kit's
`intent-prune`/`intent-decide` drop a bet block (the class agentic-kit decision 0001 was filed against).

## ADR-027: Coverage before conclusion — an instrument may not degrade toward "healthy" (2026-08-27)

**Status.** Accepted. **Type.** Architecture / process. Design:
`docs/design/reader-coverage.md`. Plan: `docs/plans/reader-coverage.md`.

**Context.** ADR-026 shipped a reporting layer whose job is honesty: an audit
that lists what a repository claims and what nothing proves. Measured the day
after it shipped, that layer failed at its own job. With
`docs/intent/invariants.md` made unreadable — the state a wedged macOS TCC
verdict produces for a whole process tree on this machine, twice during the
session that wrote ADR-026 — `fathom intent audit` reported **0 invariants
instead of 37 and 85 unproven claims instead of 169, naming nothing**. The
repository's most broken state was its healthiest-looking one.

The cause was eight readers doing `if err != nil { continue }`, which collapses
three different facts into one: the file is not there, the file cannot be read,
the file is empty. Only the middle is an instrument failure, and it was being
reported as the other two. Three further instances turned up in the same sitting:
`binary_fresh` reporting "go.mod does not declare `github.com/geoffmilleraz/fathom`"
against the repo whose go.mod declares exactly that on line 1; `guard_dead_scopes`
telling the reader to delete a working guard because the files it covers are not
INDEXED; and a router surface row (`internal/instrument*`, `internal/flywheel*`)
whose globs matched nothing and had silently stopped guarding the measurement code.

None was a coding mistake. Each was a check that had never been told it must
distinguish "false" from "could not look".

**Decision.**
1. *Coverage before conclusion.* Every read in the reporting layer goes through
   `internal/readset`, which records `read | absent | unreadable(errno) |
   skipped(category)`. Only `unreadable` makes a manifest incomplete;
   first-outcome-wins, so a retry cannot erase a recorded blindness.
2. *A count over an incomplete manifest is a lower bound and says so.*
   `≥ 85 (1 source(s) unreadable: docs/intent/invariants.md: permission denied)`
   — never a bare total. Blindness LEADS the NOT-COMPUTED list, because every
   other entry there is a bounded gap while this one silently lowers every
   number above it.
3. *No failure mode may make the repository look healthier than it is.* Each
   affected instrument carries a test that makes an input unreadable and
   asserts the output does not improve.
4. *This is not new doctrine.* IT-14/IT-15 decided it for `ingest` in v0.5.0,
   and `fathom verify` was already correct (an unreadable plan exits 2). The
   layer built last simply never got the same treatment. The vocabulary mirrors
   `fusion.ReadFailure` deliberately and does NOT import it: the ingest path's
   refusal semantics are its own, and the reporting layer wants the opposite —
   report honestly rather than refuse.

**Consequences.** The reporting layer does not refuse to run on partial coverage:
a `doctor` that dies because one file is unreadable is worse than one that reports
honestly, so the doctor rows keep their never-FAIL contract and go WARN with the
reason. Two new claim kinds: U13 (guard provenance) already existed; U14 names a
sensitive surface whose globs match nothing. Fixing the one U14 finding surfaced
nine genuinely unpinned rows in measurement code that U12 could not previously see.

2026-09-02: `internal/readset` deleted onto agentic-kit's
`foundations/telemetry/read-manifest` (FB-8) — the kit generalised the package
from it, so fathom keeps only the rendering adapter `internal/readcoverage`
and one shape of "what could I not see" survives.

**Alternatives rejected.** *Fail hard on any unreadable file* — wins if the
reporting layer were load-bearing for correctness; it is advisory, and hard
failure on a transient wedge trains users to disable it. *Log to stderr and carry
on* — the number in the report is what is read and believed; a warning elsewhere
does not change what the number claims.

**Revisit when.** After 60 days, no manifest has ever been incomplete in a real
run on any adopting repo (the discipline is theatre for a condition that does not
occur), or every incompleteness recorded had a single cause a narrower fix would
have covered. Measured by `incomplete_coverage` on the existing `intent-cli` and
`doctor` beats — no new channel.

## ADR-028: External agent memory is a peer process, never a dependency (2026-09-01)

**Status.** Accepted. **Type.** Dependency / strategy. Assessed subject:
OpenViking (`volcengine/OpenViking`, AGPL-3.0, Python/Rust, ~35k stars,
created 2026-01-05, v0.4.17.1 on 2026-08-31). Coexistence guide:
`docs/guides/openviking-side-by-side.md`.

**Context.** A ByteDance/Volcengine project has claimed the "agent memory"
territory at a scale fathom will not match: a context database that stores
memories, resources, and skills as a virtual filesystem (`viking://`),
retrieved by directory-recursive vector search over LLM-distilled L0/L1/L2
summaries, installed into Claude Code and Codex by one shell command. The
question put to this repo was whether to partner, borrow, or ignore it.

The overlap is narrow and real, and it is not the index. OpenViking's own
integration documentation is explicit that it stores conversational memory
and does not parse source, build symbol tables, or index call graphs — so
extraction, typed edges, blast radius, `verify`, and obligations are
untouched. What it does overlap is the continuity layer: threads, the
session brief, `memory_search`, the observation log. It occupies four of the
five Claude Code lifecycle hooks fathom already occupies (`SessionStart`,
`Stop`, `PreCompact`, `SessionEnd`) and injects up to 2,000 tokens per turn
at a 35% similarity threshold.

**Decision.**
1. *Never a dependency.* Not vendored, not linked, not imported, not
   embedded, and not a required component of any fathom surface. AGPL-3.0
   is the hard reason — this repo carries no root LICENSE, so its licensing
   options are all still open, and linking AGPL code would close them
   permanently in the one direction that cannot be undone. The soft reasons
   are sufficient on their own: fathom is a single signed Go binary with a
   deterministic index, and a Python server plus an embedding model plus an
   LLM provider is a new failure domain inside the determinism contract.
2. *Coexistence is permitted and documented.* Running OpenViking as a
   separate process alongside fathom creates no derivative work and no
   licensing exposure; AGPL constrains distribution and linking, not use.
   Adopters who want conversational recall may run both, and
   `docs/guides/openviking-side-by-side.md` says how.
3. *The authority boundary is the load-bearing clause.* Retrieved
   conversational memory may recall and may suggest; it may not assert a
   fact about code. Facts about code come from the index, with an anchor and
   a read-time freshness state. An unanchored, LLM-distilled memory asserted
   confidently into every prompt is precisely the failure the `suspect` tier
   exists to catch, and importing that failure would cost more than the
   recall is worth. Any future integration keeps fathom's claims
   authoritative over an external memory's.
4. *Not a partner.* There is no leverage and no shape for it. Offering the
   index as a `viking://` resource would make fathom a plugin in another
   project's context plane in exchange for nothing that is currently
   scarce.
5. *One idea is worth borrowing, and one is not.* The L0/L1/L2 tiering of
   `pack_context` (today flat, ranked by `Complexity+1`) is a genuine
   improvement — but `pack_context` is a near-zero-traffic surface in this
   repo's own call log, so demand comes before tiering, and the idea is
   recorded rather than built (`docs/vision/24-work-frontier.md` territory).
   The benchmark lesson is the one acted on now: see ADR-028's consequences.

**Consequences.** `docs/plans/bench-confidence.md` shipped in the same change:
per-trial repetition, paired per-task statistics, a machine-evaluable
criterion read from the committed corpus, a tri-state verdict where an
incomplete run is `indeterminate` rather than a win, and a JSONL ledger at
`docs/bench/ledger.jsonl` — created by the first run; as of 2026-09-02 it
holds one backfilled n=1 row (PB-2), no replicated row yet. The assessment's honest finding was that fathom's
benchmark *method* already exceeds the compared project's — pre-registration,
a published negative verdict, hand-verified ground truth — while its
*credibility* lagged on three counts fixed or named here: n=1 (fixed, floor
of 3 registered), nothing committed (fixed, the ledger), and no
third-party-reproducible corpus (named as BC-15, still open, and the real
remaining gap).

**Alternatives rejected.** *Adopt it for continuity and retire threads* —
would trade an anchored, falsifiable record for a similarity score, which is
the one trade this project exists to refuse. *Fork the Apache-2.0 `ov` CLI
subtree* — the carve-out covers the client, not the engine, so it buys a
protocol shim and inherits the maintenance. *Ignore it entirely* — the
benchmark lesson was real and the coexistence question will be asked again
by anyone who reads a star count.

**Revisit when.** OpenViking (or an equivalent) relicenses permissively, or
ships code indexing that overlaps extraction rather than continuity; or an
adopter runs both and reports a concrete conflict the guide does not cover;
or `pack_context` traffic rises enough for tiering to have a consumer; or
fathom adopts a root LICENSE, at which point clause 1's hard reason should
be restated in terms of that licence rather than the absence of one.

**Amendment (2026-09-27, ADR-052).** The revisit trigger fired: fathom adopted FSL-1.1-ALv2.
Clause 1's hard reason is restated: AGPL-3.0 code cannot be vendored, linked or embedded
because its copyleft would require the combined work to be distributed under AGPL, which is
incompatible with FSL's Competing Use restriction. The soft reasons and clause 2 stand.

## ADR-029: Harness adapters are data behind one seam; a second harness's inject tier ships unverified (2026-09-02)

**Status.** Accepted under the delegated ownership of 2026-07-07 and the
owner's 2026-09-01 directive to decide, spec and implement; the owner may
reopen by editing this status. **Type.** Architecture / strategy. Design:
`docs/vision/25-harness-port.md`. Plans: `docs/plans/archive/harness-port.md`,
`docs/plans/reach-parity.md`. Amends the sequencing rule of
`docs/vision/04-coding-agents.md` §5 and `docs/vision/24-work-frontier.md` §6.

**Context.** The owner asked for a hexagonal capability with adapters for the
major coding harnesses, kept DRY. A 14-agent evaluation (2026-09-01) found
that the harness extension surface collapsed onto four open standards
(`AGENTS.md`, Agent Skills, Agent Plugins 1.0, MCP over HTTP) plus Claude
Code's hook JSON as the de-facto wire format every other harness shims to;
that fathom's coupling is one hook table, four decode sites, four encode
sites, one `claude|codex` switch and nine files of path literals; and that
Codex now carries eleven Claude-shaped lifecycle events, which falsifies the
`domain.md` assumption "Claude Code and Codex … hook events keep their
shapes". The previous rule — pull-tier only for a second harness until the
Claude numbers are green — rested on a Codex without hooks and on the cost
of a second implementation. Neither premise holds.

**Decision.**
1. *One seam, in fathom.* `internal/harness` holds a descriptor registry
   (data: identity, detection, instruction files, hook files and event
   bindings with stdin/stdout field maps, `failMode`, scope-merge rule,
   skills dirs, MCP target, env contract, transcript availability,
   `verified_against`) and one codec per harness. Claude Code's registry
   entry reproduces `fathomHookSpecs` byte-identically; the existing goldens
   are the proof and any changed golden byte kills the change.
2. *Additive surface.* `--harness <id>` (default `claude-code`) on the hook
   verbs; `fathom init --harness=claude-code|codex|agents|none`;
   `fathom harness list|capabilities --json`; `schema/harness/schema.cue`
   validates the exported descriptor. Detection lives in init and doctor
   only. The compatibility surface gains these and changes nothing existing.
3. *Writes go through the wiring engine.* A hook or MCP file whose shape
   differs from Claude Code's settings gets a `wiring.KeyKind` with
   plan/apply/undo and a receipt (law 15, I13).
4. *Honesty by construction.* Every harness's capability table is generated
   from the registry and pinned by test; `docs/adoption/codex.md` §6 becomes
   a rendering of it; an absent vehicle prints as absent; an unverified
   descriptor prints every row as unverified and doctor never guesses a PASS.
5. *The sequencing rule is amended narrowly.* A second harness's inject tier
   may ship as descriptor + codec + fixtures marked `unverified`, written by
   `init --harness=<id>` only on that explicit flag (repo-scoped files only;
   user-global configuration stays ask-first), with no measurement claim. A
   codec is written only for a harness with a documented Claude-shaped
   contract and a local install to verify against (P20); other harnesses
   ship as data rows carrying their documented field maps. Scope G2 is untouched: no Claude instrument is repointed, no
   savings number is admissible for any harness, and only doctor's
   `hooks_firing` on a real install turns `unverified` into a dated
   `verified_against`.
6. *Measurement stays Claude-only.* `Descriptor.Transcript == ""` makes the
   session-ledger capability absent; law 12 forbids extrapolation. No
   `TranscriptReader` port until a second harness exposes transcripts.
7. *The kit does not get the port yet.* agentic-kit carries three hand-rolled
   harness touchpoints; a kit package lands when a second consumer deletes
   its copy onto the contract (D8). Ask FA-22 is filed with that trigger.

**Consequences.** Adapters become configuration; `fleet reconcile` and
`fleet undo` cover every new harness for free; the degradation ladder
(A hooks + inject, B block-only, C JS-only, D none) is a first-class output
and tiers C/D are documented rows, not code. `domain.md`'s assumption is
restated; `scope.md`'s Harnesses boundary widens only as descriptors are
verified. A descriptor still `unverified` 60 days after its codec lands is
demoted to tier D and its `init --harness` write refuses with the reason.

**Alternatives rejected.** *A hooks framework in agentic-kit* — single
consumer, "not a framework", ADR-022/023 precedent. *A neutral hook schema*
— Claude Code's envelope is the interchange; a third shape adds a
translation. *A marketplace* — F2 unpromoted; two manifests over one tree
reach seven clients. *JS plugin hosts for OpenCode/Amp/Cline* — no-Node
non-goal. *An ACP agent* — fathom is not an agent; MCP passthrough reaches
ACP editors with zero code. *Waiting for G2 before any second harness* —
the premise (a second implementation) is gone; only the measurement claim
is still gated, and this record keeps it gated.

**Revisit when.** A second consumer imports the descriptor contract (FA-22
fires); a harness exposes transcripts (the measurement clause); Claude Code
stops being the interchange envelope; a descriptor reaches 60 days
unverified; or `hooks_firing` verifies Codex on a real install (widen the
Harnesses boundary, then revisit whether the Codex lane earns an instrument).

**Amendment (2026-09-28, PE-14).** The measurement clause fires in part: a Codex rollout
(`~/.codex/sessions`) carries cumulative token usage and every tool call, in one schema read
unchanged across codex-cli 0.45.0 to 0.154.x (327 files, read-only), and `harness.CodexSessionCost`
reads it for outcome economics (`docs/design/progress-and-economics.md` §5). It is an instrument
for cost only: the Codex `session-ledger` vehicle stays absent, no ON/OFF arm exists, and G2's rule
stands (no savings number is admissible for any harness). The descriptor note that called the
rollout format "not stable" is corrected; the rest of the record stands.

**Amended 2026-10-16 (ADR-072): a committed, self-hosted marketplace manifest.** The rejected alternative *A
marketplace* now covers a catalog listing only. The repository commits the manifest `fathom plugin render
--marketplace` writes, with the rendered plugin trees it names, so a reader can install from the repository itself;
a catalog listing, the brew tap and the MCP registry stay with F2 and RH-X1. The rest of the record stands.
**Revisit when** ADR-072's triggers fire.

## ADR-030: A lexical oracle proves non-code plan rows (2026-09-02)

**Status.** Accepted. **Type.** Process / architecture. Design:
`docs/vision/26-proof-credibility.md` §1.3. Plan: `docs/plans/proof-credibility.md`.
Compatibility surface: plan grammar v2, additive.

**Context.** Eighteen of fathom's claimed-unproven rows are `[x]` rows with a
`skip_test` reason and no symbol — docs, measurements, changelog lines,
operator actions — and the U2 remedy text promised a `skip:` reason lifts
the debt while the counter never honored it. The verify ledger shows an
external repo's plans at 9 claimed / 0 verified and 37 / 12: the second
puller for a deterministic non-code contract exists in evidence, not
assertion. The tokenizer already accepts the ADR-026 oracle vocabulary on
plan lines.

**Decision.** A plan row may carry `{oracle: lexical, path: <repo path>,
pattern: <regex>}`. `fathom verify` checks the path exists at HEAD, is
non-empty, and the pattern matches at least once; the row verifies and
leaves U2. `LintPlan` refuses a Markdown path without a `pattern` (existence
proves nothing about a claim). The evaluator is ADR-026's, not a second
one; the key set stays owned where ADR-026 put it (Q20 named, not decided).
The U2 remedy text is corrected to say what the counter does.

**Consequences.** `schema/plan/schema.cue` and its valid/invalid testdata
gain the keys; `docs/plans/README.md` gains the row; `CHANGELOG.md` gains
the line; scope G6 gets a real path. Kill: if more than 30% of lexical rows
in the fleet point under `docs/vision` or `docs/design`, the lint tightens
to measurements, changelog, tests and specs.

**Alternatives rejected.** *Keep `skip_test` as the escape* — it trains the
reflex T8 warns about and the counter cannot honor it without lying. *A
separate `proof:` key* — a parallel grammar to ADR-026's oracles is the
drift O4 exists to catch. *An LLM judge for prose rows* — no LLM in the gate
(scope non-goal).

**Revisit when.** Q20 moves the grammar to the kit; the kill fires; or a
second evaluator appears.

## ADR-031: Bench credibility — derived third-party truth, a memorisation floor, a precision term, and statistics owned by the kit (2026-09-02)

**Status.** Accepted. **Type.** Process / strategy. Design:
`docs/vision/26-proof-credibility.md` §2. Plan: `docs/plans/bench-public.md`.
Extends ADR-028's consequences (BC-14/15/16).

**Context.** The bench method exceeds the field; its credibility does not:
every ground truth is derived from this private repo, the home corpus is
false at HEAD, the ledger ADR-028 calls committed has no rows, the open
bench rows already pass the verify gate on pre-existing anchors, and the
runner hard-codes its subject. The field converged on gold-patch-derived
localization truth (Loc-Bench, SWE-PolyBench, SWE-Explore, Multi-SWE-bench)
that needs no LLM and no execution to derive, on a no-tools arm as the
memorisation floor, on a precision term for set-valued grading, and on
paired task-clustered statistics with effect sizes.

**Decision.**
1. *Truth at HEAD before spend.* A committed corpus re-sweep revision, the
   `29` substring hole fixed, `machine_criterion` untouched; the ledger
   wording corrected; BC-14/15/16 re-anchored to symbols that do not exist
   until the work does.
2. *The corpus is derived, never authored.* `contextbenchscore import`
   derives Go localization tasks from two pinned public datasets with no LLM
   — SWE-Explore's Go subset (line-level truth an outsider built) and
   Multi-SWE-bench (CC0 gold patches for file, function and callers truth) —
   under a pre-registered selection rule, with per-task derivation and
   `requires`; the derivation reproduces bit-for-bit from a clean clone. The
   runner ingests each instance's base commit into a scratch store, never
   the fleet store and never the post-fix tree.
3. *Method additions, pre-registered.* A `none` arm and a committed leak
   rule; a fenced answer block with `max_predicted` and precision/recall,
   registered as a new criterion H2-2 because it changes the success
   definition after H2-1 has data (H2-1's verdicts stand as history, T5);
   seeded task-clustered paired bootstrap CI, exact Wilcoxon, A12, the
   unbiased `pass@k` and `pass^k` — reported, never gating.
4. *Statistics live in agentic-kit.* `foundations/quality/reliability-stats`
   is consumed by fathom's bench and the kit's eval-runner: fathom hand-built
   paired statistics twice, so the kit owns them.
5. *Regression is free; runs are not.* `contextbenchscore regress` mirrors
   the kit's eval-runner `Regression` semantics and joins `validate` only
   after two same-corpus rows exist. Runs stay operator-initiated
   (autonomy: ask before LLM spend).

**Consequences.** `LedgerRow` gains `per_task`, `corpus_sha256`, `model_id`,
`cost_usd`, `dirty_tree` (additive). The first replicated home run and the
first public-corpus run are operator actions with their cost stated in the
plan. Publishing a third-party-reproducible number still needs the binary
in a stranger's hands (Q4, F2) — built now, published on that decision.
The follow-on is registering the fathom-equipped harness as an explorer in
SWE-Explore's Go subset, the one leaderboard whose truth an outsider built —
a registry listing, so it waits on F2.

**Alternatives rejected.** *Hand-author a public corpus* — permissively
licensed derived corpora exist; authoring is the self-derived-truth hazard
again. *Adopt an execution harness* — localization needs none. *Keep stats
in fathom* — twice-built. *Automate the run* — real spend; refused in
`bench-confidence.md` and here.

**Revisit when.** The none arm passes more than half the home corpus (the
corpus, not the tool, is the finding); a public number is requested before
the repo is public; SWE-Explore accepts the registration; or the kit's
stats package gains a third consumer.

## ADR-032: The bench pyramid — measure the index for free, spend on the agent only where it can change, and remember every cell by its key (2026-09-12)

**Status.** Accepted (delegated ownership 2026-07-07; owner directive 2026-09-12: make
the bench show fathom's strengths and keep the loop token-efficient). **Type.**
Process / architecture. Design: `docs/design/bench-pyramid.md` (proposed 2026-09-03 from
the stopped replicated run, O23–O26). Plan: `docs/plans/bench-pyramid.md`. Extends
ADR-031; H2-1's recorded verdicts stand as history.

**Context.** The first replicated home run (`run-20260902T211103Z`, stopped at 17 of 117
cells, ~1.5M tokens) produced four findings in nine minutes: the obligations tool served
six plan-row spec-bindings and displaced the one governing rule, and the fathom arm
passed the task anyway by reading the file grep's way — task-level success hid tool-level
failure (O23); Claude Code 2.1.x defers MCP tool schemas, so every fathom cell now opens
with one or two `ToolSearch` turns the grep arm never pays (O24); a ground truth sat
verbatim in the auto-loaded `CLAUDE.md`, discovered only by spending six tool-arm cells
(O25); and `total_tokens` is cache-read × turns — a turn counter in a token costume,
under which the payload fathom shrinks is invisible (O26). The single expensive bench
measured agent × harness × index with the harness term dominant, could test only what
grep can also do, sat near ceiling on thirteen tasks, and cost enough to run quarterly.

**Decision.**
1. *Six layers, one question each, cheapest first.* L0 index oracle (`cmd/loctruth`
   over the fixture fleet, precision and recall goldens), L1 payload replay (golden
   bytes, count and latency per read-only tool against a pinned store), L2 corpus gate
   (truth at HEAD, no gold token in any auto-loaded file, no prompt naming the governing
   file) run in `task validate` at zero LLM cost. L3 targeted agent runs re-run only the
   fathom arm for tasks whose `exercises` touch the tool handlers a diff changed. L4 is
   the full three-arm run at n≥3, on a release tag or a surface change. L5 is the ambient
   session instrument (verify-gate catches, the A/B arm).
2. *Every cell is remembered by its key.* A scored cell carries
   `cell_key = sha256(corpus_sha256 · task_id · arm · model_id · harness_version ·
   scoring · prompt_subject · arm_surface)`, where `arm_surface` is the fathom binary
   commit for the fathom arm and empty for grep and none. Cells live content-addressed
   under `workspace/artifacts/context-bench/cells/`; a run borrows any cell whose key
   matches, records `borrowed` with the source run id, and the evaluator accepts a
   borrowed cell only by key equality — a changed invariant produces a different key,
   never a silent reuse. Control-arm cells therefore survive every fathom change; a
   fathom change re-runs the cells its diff can move.
3. *H2-3 is the criterion the next run is scored on.* Same success bar as H2-1; the cost
   half reads `payload_bytes` (tool-result bytes returned to the model) and `cost_usd`;
   `toolsearch_turns` and `turns_excl_toolsearch` are reported as named lines so the
   harness tax is visible, never hidden; `gold_source_tool` names the tool whose result
   first carried a gold token, so a tool passes only when it is the source. H2-1 is
   never re-scored.
4. *The bench's product findings are fixed before the next spend.* Fresh rules rank
   before stale ones; layers with the role `governs` (obligations, adr-rules) rank
   before layers with the role `claims` (spec-bindings) and the latter fill only the
   budget the former leave; a spec-binding claim is scoped at serve time by the plan
   row's `{package, symbol}` contract parsed from its citation, and a row with no
   contract binds to nothing; the obligations tool inlines each rule's cited lines under
   a cap so the agent stops round-tripping `read_source`.
5. *The deferral tax is a fathom cost.* The agent-surface schema budget is held under the
   harness's deferral threshold when the threshold is documented, else measured per
   release; `toolsearch_turns` on the exploration ledger is the tripwire.

**Consequences.** `docs/bench/README.md` gains the pyramid and a strengths map (which
layer shows which of fathom's differentiated capabilities: done-means-proven via L5
catches, edit-time obligations via `gold_source_tool`, callers and blast-radius truth via
L0, discovery cost via `payload_bytes`). `task validate` grows by L0–L2 (seconds).
Scope G9 is restated in these terms. The next full run is one spend scored under H2-1
(history) and H2-3 offline from the same transcripts.

**Alternatives rejected.** *Run the same bench harder* — the four findings are structural.
*Drop the control arm* — L4 is the only layer that answers "versus grep" and stays.
*Hash by tree instead of key* — a tree hash invalidates control cells on every docs
commit; the key names the invariants that actually bind a cell.

**Amended 2026-09-12, same day, from the first L0 self-run.** The oracle found
`blast_radius` at precision 0.075 (heuristic edges over-connect) and ~10 s per query, and
`find_callers` at 0.65; the fix was resolved edges by default with heuristic edges opt-in
(`include_heuristic`), a watermark-keyed call-graph memo (I21 amended), and a repaired
bare-name query path — find_callers now 1.0/1.0 and blast_radius 1.0/0.98 on this repo. The
0.95 floor binds the tools the type checker can adjudicate (callers, the resolved blast
walk); `references` is scored as a LOWER BOUND (comment and string-literal mentions cannot be
told from identifier uses by a text search) and is reported, not gated. The same day's
daemon log showed the typed-edge pass failing under launchd (no HOME/GOPATH), serving
syntax-only edges with no doctor row saying so — a `typed_edges` row and an absolute Go
environment for the daemon close it (BP-35..37). The deferral tax (O24) did not reproduce on
Claude Code 2.1.270 (zero ToolSearch turns at 28.7k schema bytes); BP-22 is refused and the
`toolsearch_turns` tripwire stands.

**Amended 2026-09-13 (the run).** The first replicated home run (run-20260913T002832Z,
three arms, n=3, $7.90) is on the ledger under H2-1 and H2-3 and FAILS both on cost: 31/33
successes to grep's 28/33 (p=0.042, the CI crosses zero), tokens 1.444×, payload 1.901×,
cost 1.465×; two tasks leaked to the none arm and left the verdict (O31). §5 is corrected:
the deferral tax DID reproduce — every headless fathom cell paid at least one ToolSearch
turn, 11% of the arm's tokens (O32); the 2026-09-12 zero was a probe that never called a
fathom tool. Claude Code documents no size threshold: with `ENABLE_TOOL_SEARCH` unset every
MCP schema is deferred and only `alwaysLoad: true` exempts a server, so the remedy is that
bit on every entry fathom writes (BP-39, measured 1 → 0 turns), not a smaller schema; BP-22
stays refused for the corrected reason. The scorer now defaults to the newest registered
criterion (BP-38) and the runner may not overwrite the README (BP-40). The next spend is
gated on a targeted run over the losing tasks (BP-41..44): the bench did what §1 asked —
it named the product work (references and read_source payload, stop-when-answered) before
another dollar goes to L4.

**Revisit when.** A harness release removes MCP tool deferral (retire the line item); L0
reports precision or recall under 0.95 for an adjudicable tool on a pinned repo (the index is
the bottleneck; L4 must not run); the `none` arm passes more than half the corpus; two
same-corpus L4 rows exist and `regress` has compared them.

## ADR-033: The strengths matrix — every claim measured on a real change, against its alternative, by an oracle fathom does not own, with the prediction written first (2026-09-13)

**Status.** Accepted. Vision: `docs/vision/27-strengths-bench.md`. Plan: `docs/plans/strengths-bench.md`.

**Context.** The first replicated home run (ADR-032 as amended) measured a cold single lookup
with each arm locked to one tool and found fathom more accurate and more expensive. Every
claim fathom makes to an adopter — obligations at the edit, the verify gate, continuity,
packs for workers, freshness, fleet blast radius — is a claim about a *change*, and none was
on a ledger. The operator's lived experience (a large tokenomic effect in real sessions) and
the bench disagreed because they measured different things; the session-level A/B (MI-5)
never collected an OFF arm.

**Decision.**
1. *A matrix, not a bench.* Each claim is a row with fixed columns: versus, oracle, readings,
   predicted win, predicted no-effect. Rows M1–M9 are registered in vision 27 §1. A row may
   not be run without its no-effect prediction written; a run that visits only expected wins
   is refused as marketing.
2. *One driver, arms as data.* `cmd/scenariobench` runs scenarios (a change to a pinned
   subject under a session budget) with arms declared in the corpus — wired or stripped, MCP
   config, tools, instruction variant, notes file, competitor setup — never in code. The
   realistic arm (fathom plus Read/Grep/Bash) is the default treatment; the control is the
   same fork stripped of fathom with the same notes-file instruction.
3. *Oracles fathom does not own.* Success is the pinned PR's failing-to-passing and
   passing-to-passing tests; SDD reachability is a `go test -cover` profile; rule violations
   are the invariant's own detector; graph and reference correctness is `go/types`. Fathom's
   verify, obligations and index are never the judge of their own readings.
4. *Competitors run as documented.* A static graph or an LSP server is installed and invoked
   exactly as its own README says, at a pinned version named on the row; `docs/bench/
   competitors.md` carries the commands. The free edge comparison runs before any paid arm.
5. *Cells and keys as ADR-032.* Control and competitor cells are keyed by their own surface
   (empty, or the competitor's version) and survive every fathom change.
6. *The doctrine follows the data.* The stanza, skills and adoption guides route by question
   shape (index for where/who-calls/what-breaks/what-governs/what-was-known; grep for
   literal text); tool descriptions say when a result is the answer.
7. *Repeatable by a stranger.* Corpora derive from pinned public sources with per-task
   derivation; the runbook gives one command per layer and the cost per tier; the free layers
   join `task validate`.

**Consequences.** Paid runs stay operator-initiated within the tiers in vision 27 §9 (the
2026-09-13 directive authorises the targeted and pilot tiers; the credible tier is a
separate decision). M8 (fleet blast radius) and M9 (breadth) are registered and scheduled
after the pilots. A gold-patch coverage reading is a lower bound and is reported, never gated.

**Alternatives rejected.** Extending the home bench with more lookup tasks (measures the
wrong regime); a hand-written "fathom vs X" comparison (not reproducible, not pre-registered);
a session-level A/B on the operator's own work as the only instrument (admissible but not
repeatable by a stranger — it stays as L5 beside this).

**Revisit when.** M2 or M3 shows no effect on the cross-package and governance-bound
categories at n=3 (the SDD story is prose); M5's control overlap is under 30%; M6 shows an
LSP beating fathom on multi-package resolved callers (vision 21's typed edges are the fix,
not more bench); payload stays over 1.0× after wave 1 (replace the lookup tools with
answer-shaped tools); a competitor ships an MCP surface that makes the free comparison
one command (fold it into L0).

## ADR-034: Receipts — instrument truth on every bench cell, evidence anchors the gate verifies, a budget and a receipt on every answer, discoveries as fresh-resolved pointers, coverage as a code fact (2026-09-13)

**Status.** Accepted. Vision: `docs/vision/28-receipts.md`. Plan: `docs/plans/receipts.md`.

**Context.** The first strengths-matrix round (ADR-033) published readings for M1–M7 on
74 ledger rows. A second reading of the raw transcripts found the wired arm had run
without fathom's MCP server in all 72 sessions (the driver handed the harness the
un-rendered arm; `--strict-mcp-config` hid the worktree's own entry), the graphify server
had failed on a command that does not exist, gopls and Serena had connected and never been
called, every session had inherited the operator's global hooks (fathom's own primer on the
control arm; a Stop hook's plan snapshot answered in a home cell), and the thread brief had
crossed between two tasks that shared a worktree basename. The numbers were honest; what
they measured was prompt text. The home bench, where the tools were present, showed the
uncapped tools (`find_callers` 28 KB, `staleness_report` 46 KB) as a third of the payload
overshoot, a Read after 27 % of Greps, and one missing shape (implementations of an
interface method). Nothing carries a planner's discoveries to a worker except a plan row's
`ctx:` pointers pasted by hand.

**Decision.**
1. A bench cell carries its instrument truth: MCP server statuses, a tool-call histogram,
   `surface_calls`; a wired or surface arm whose server is not connected is LOST, and one
   whose surface was never called is flagged. Sessions run in a clean room (Claude Code's `--restricted` mode with the arm's
   own settings file, `--permission-mode default` under an allow-list, per-cell threads).
   A competitor arm gets a routing stanza of the same shape as fathom's.
2. A published reading is a plan row with an `oracle: ledger` anchor the verify gate
   resolves; it refuses a missing, LOST or `surface_unused` cell. Numbers in the README are
   rendered from the ledger. Every artifact opens with the verdict in plain language.
3. Every agent-surface tool renders under the 16 KB budget with a named refinement; a
   generic name asks for scope; `references` lists implementations on an interface method;
   search returns each hit with its enclosing symbol from the index (SB-48).
4. A discovery is a pointer with provenance, never rendered text: the call log records the
   answer's top pointers; SubagentStart renders the parent session's discoveries resolved
   fresh; the session-end note carries them to the next session; `routes` derives the
   recurring ones with decay; the thread scope is the repo's identity. Kill criteria are
   pre-registered in the vision (§4).
5. Test coverage is a code fact fathom asserts from a supplied profile joined to the index,
   by a repo-declared layer; judgments about test quality stay in the review kit.

**Consequences.** The 74 first-round rows carry `instrument_defect` and the readings are
restated as unmeasured; vision 27's §0, the bench README and scope G10 say so. Reruns stay
in the pilot tier (≈ $120). The agent surface grows by `search` and `discoveries`, each
with a kill criterion. `fathom verify` learns one oracle class.

**Alternatives rejected.** Re-scoring the old cells (they contain no tool calls to score).
An LLM-distilled hand-off (vision 21 §7 rejects it; ADR-028's boundary). A third store for
discoveries (threads hold pointers, memory holds anchored facts, both already verify on
read). Building test-quality judgment into fathom (the review kit's lane; ADR-011).

**Revisit when.** A reading published after this record is found on a LOST or
`surface_unused` cell; the discoveries kill criteria fire; the rerun with every tool present
still shows the lookup surface above 1.0× grep on payload at equal success (the token claim
is withdrawn, the tools kept for review and verify).

## ADR-035: Verbs, not lookups — the agent surface leads with the answers grep cannot give; governance compiles to tests; every answer is falsifiable without fathom (2026-09-14)

**Status.** Accepted. Vision: `docs/vision/29-verbs-not-lookups.md`. Plan: `docs/plans/verbs.md`.

**Context.** With the tools present (the receipts rerun) the readings and the literature agree:
agents grep first, five arms are indistinguishable on lookup accuracy, grep is cheapest, and
fathom's lead is on blast radius, concern search and verify-shaped questions — the shapes grep
cannot answer — while its own governance lookup served the wrong rules (O23). The index is
graded by go/types as level with gopls and ahead of Serena and graphify, so the asset is the
layer above the index, not the index. `blast_radius`, `review_diff`, `test_impact` and
`rename_impact` exist and are not on the agent surface. Advisory governance produced zero
violations on either arm twice. Typed edges are Go-only and carry no visible tier elsewhere.
Fleet blast radius cannot cross a process. The harness's own memory carried a code claim the
custodian never saw. BC-15 (a corpus fathom does not own) is still open.

**Decision.**
1. The agent surface leads with verbs: the four impact verbs join it, `safe_delete_check` is
   added, the opening moves name a verb first. A new agent-surface tool must claim precision,
   completeness, freshness, governance or falsifiability — never token savings versus grep.
2. `obligations` ranks by governing scope, splits human rules from plan-row claims, inlines
   the cited lines, and reports what it displaced by tier; measured on forty hand-labelled
   files by a free oracle before any positioning claim.
3. Governance that can compile does: a `layer-rule` kind is served at the edit and emitted as
   a generated test; advice stays for prose that cannot compile.
4. Every edge and answer carries a resolution tier and an anchor; `fathom receipt verify`
   re-derives a claim from a bare checkout without fathom.
5. `gold_source_tool` rides every bench cell; a tool is a strength only when it earned the
   pass. The L0 index oracle and an L1 payload replay run in `task validate`.
6. fathom enters a corpus it does not own (Long Code Arena bug localization) with instrument
   truth, publishes raw cells, and closes BC-15 on the reading either way.
7. The custodian audits code-fact sentences in every auto-loaded file, including harness
   memory. A `service_ref` edge kind and a SCIP export follow, one edge kind at a time.

**Consequences.** Ten waves with kill criteria in the plan; free gates first. Positioning
drops any lookup-cost claim until a two-arm payload reading exists. The do-not list in vision
29 §4 is doctrine: no mutating tools, no ontology or query DSL, no embeddings as primary
retrieval, no taint engine, no language-count headline, no voided citation.

**Alternatives rejected.** Another payload trim on the lookups (tried; payload rose). Adopting
Serena's mutating verbs and self-attestation checkpoints. A human-browsable graph as the
adoption wedge. A standalone memory product.

**Revisit when.** The promoted verbs are the gold source on under one in five of their tasks;
the repaired `obligations` misses the top-three bar; a compiled rule catches nothing in 200
commits and thirty days; re-derivation reproduces under 95 % of receipts; the external corpus
shows no lift.

**Amended 2026-09-27 (ADR-053, the surface reckoning).** `rename_impact` and
`safe_delete_check` fold into `blast_radius` (`kind: change|rename|delete`);
`promotedVerbs()` drops `rename_impact`. The five-verb lead becomes two on the default
agent surface (`blast_radius`, now also answering rename and delete, and `review_diff`),
with `test_impact` and `localize` moved to the `extended` opt-in surface.

## ADR-036: Prompt-scoped obligations before the first edit — supersedes vision 21's hold on UserPromptSubmit in one narrow case (2026-09-14)

**Status.** Accepted, amended 2026-10-19 by ADR-076. Vision: `docs/vision/21-continuity-threads.md`
(supersedes its held UserPromptSubmit paragraph); `docs/vision/27-strengths-bench.md` (guards-pilot).

**Context.** guards-pilot-5's second reading (O57) found the served obligation never named
the governing rule before the relevant edit in any wired trial, and six wired trials made no
edit at all, so the edit hook could not fire; a refusal-shaped task needs the rule before any
edit.

**Decision.** `fathom prompt-hook` on UserPromptSubmit serves only the rules governing the
paths, packages and symbols the prompt names — never a per-prompt digest, never a general
injection — capped at the obligations cap and an 8-second deadline, printing nothing when the
prompt names nothing.

**Consequences.** Vision 21's schema-tax objection stands for the general case; this narrow
case is priced by the cap and measured by the M1 rerun on the repaired instrument
(guards-pilot-6).

**Revisit when.** The measured injection cost per prompt exceeds the edit hook's, or
guards-pilot-6 shows no change in rule_reached_agent.

**Amended 2026-10-19 (ADR-076): one more line, the definitions of the names the prompt resolved,
behind `[hooks] prompt_definitions`.** "Only the rules governing" stands for the default; the
flag adds the one definitions line ADR-076 records.

## ADR-037: `obligations` degrades to raw guide sections, never to silence (2026-09-16)

**Status.** Accepted. Bench readings: vs-pilot-5 and guards-pilot-6 second readings
(docs/vision/29-verbs-not-lookups.md §2–3 wave B; O54, .fathom/observations.md).

**Context.** Both readings converge on the same product defect. vs-pilot-5: the obligations
tool never served the predicted rule in 0 of 4 trials built to test it — the compiled-rule
layer hit `budget_stopped` (14/60 sections), displacing the cited rule to root/parent tiers;
both trials passed only via `mcp__fathom__search` + Read, the same route grep took.
guards-pilot-6: obligations never surfaced the task-specific governing rule on 6 of 8 tasks'
wired trials, serving only a fixed generic boilerplate subset of `internal/CLAUDE.md`, capped
before the invariant (I2, I11, I19, I28, I31, I36) appeared; a brand-new file's PostToolUse
hook returned only "index is behind your working tree" and nothing else
(`obligations_degraded_stale_index`). O54 had already built `LiveLayerCoverage` and
`NearestUncompiledGuide` to NAME the gap (`layer_coverage`, a `note` pointing at
`fathom compile --continue`) but never to FILL it — the served answer was still silence plus a
pointer to a command the agent cannot run mid-edit. Meanwhile a plain grep finds the rule in
the nearest CLAUDE.md in one call.

**Decision.** When the compiled obligations layer's coverage for the edited path's own scope
is incomplete — a `budget_stopped` run, a recorded run whose corpus has grown past what it
saw, or no compile_runs row at all for a layer that also has zero claims of its own —
`obligations` (`internal/mcp/semantic_tools.go`'s `renderObligationReceipt`, via the new
`rawFallbackBackend` capability) ranks the layer's own UNCOMPILED sections by the identical
governing-scope proximity ranker compiled claims use (`rankByGoverningScope`, VB-8,
`internal/semantic/governingscope.go`) and serves up to `semantic.RawFallbackReserve` (2) of
the nearest as raw rows: `tier:"raw"`, a `why` note naming the coverage defect, the section's
own citation as `src`, prepended AHEAD of any farther-tier compiled row so a nested guide's raw
section is never buried below a root rule that merely happened to compile. A raw row only ever
ADDS — it never displaces a compiled row, never consumes a slot from the six-rule
`MaxObligations` cap, and never fires when a fresh compiled claim already answers the exact
section (the same digest/prompt-version freshness test `LiveLayerCoverage` already applies). A
store with existing claims but no recorded compile run (a seeded fixture, not a real compile —
`internal/indexbench`'s L1 payload-replay fixture is exactly this shape) is deliberately NOT
treated as a gap: guessing from bookkeeping absence alone would be a false positive on a
byte-pinned golden, not a real defect. The edit hook and the prompt hook need no code change —
`writeRuleBullet` already renders whatever `tier` a served rule carries.

**Consequences.** `internal/semantic/rawfallback.go` (`RawFallbackRules`), `pkg/client`'s
`RawFallbackObligations`, and the MCP wiring add one new optional backend capability, following
the exact degrade-on-absence pattern `layerCoverageBackend` already established: a backend that
omits it serves byte-identical payloads to before this ADR. No LLM call sits on this path — it
is a deterministic rank over sections already on disk. `internal/mcp/autorefresh.go` gained an
explicit forward for the new capability (the O7 forwarding class this file's own doc comment
names) so the capability survives serve-http's default auto-refresh wrapper instead of being
silently stripped the way `ObligationsLayerCoverage`/`ObligationsLayer`/`ClaimFeedback` still
are today — that pre-existing gap is out of this wave's scope and is named here so it is not
mistaken for fixed.

**Alternatives rejected.** Raising the compile budget alone (treats the symptom on one repo's
current corpus size, not the general case — a corpus always eventually outgrows any fixed
budget). Compiling on demand at serve time (violates "determinism at query time, reasoning at
compile time" and puts an LLM call on the decision-moment hot path). Serving the WHOLE
uncompiled guide verbatim (unbounded payload growth; the existing snippet/byte-budget
discipline already caps a compiled rule's citation, and a raw row must cost the same). Treating
every `!found` (no compile_runs row) as a gap unconditionally (breaks the L1 fixture, which
seeds claims directly without a compile run — a real false positive, not a real gap).

**Revisit when.** A raw row is the gold source on fewer than one in five of the tasks
vs-pilot/guards-pilot built around a known coverage gap; `RawFallbackReserve` (2) proves too
small or too large against a re-run of guards-pilot-6 on this fix; or the pre-existing
`ObligationsLayerCoverage`/`ObligationsLayer`/`ClaimFeedback` auto-refresh forwarding gap named
above still has not been closed by the time a daemon operator reports the layer split or D2
feedback silently not working in production.

**Revisit-when trigger fired, resolved (wave N15 item 5).** The forwarding gap named above was
still open: `internal/mcp/autorefresh.go` forwarded `RawFallbackObligations` (this ADR's own
capability) but not `ObligationsLayerCoverage`, `ObligationsLayer`, `RootObligationsLayer`, or
`ClaimFeedback` — so the operator daemon (serve-http's own auto-refresh-on default) never
emitted `layer_coverage` at all, regardless of O54 deliverable 2 having shipped, because
wrapping the client in `autoRefreshBackend` silently stripped all four before any request
reached them. Fixed: all four now have explicit forwards, following the same O7 forwarding
class every other optional capability in that file already documents.
`ObligationsLayer`/`RootObligationsLayer` needed one more step beyond a bare forward — the
`obligationLayers` caller (`semantic_tools.go`) detects support via a TYPE ASSERTION on the
served backend, which is the wrapper when auto-refresh is on, so the wrapper's own method
existing at all made that assertion always succeed; the wrapper's `ObligationsLayer`/
`RootObligationsLayer` now degrade to plain `Obligations`/`rootObligations` themselves when the
wrapped backend lacks the layer split, so a pre-VB-9 backend still degrades exactly as
documented instead of hard-failing purely because auto-refresh happens to be on. Verified:
`TestAutoRefresh_ForwardsObligationsLayerCapabilities` (a wrapped backend that implements all
four exposes every one of them through the wrapper) and
`TestAutoRefresh_ObligationsLayerCapabilitiesDegradeGracefully` (one that does not degrades
honestly, never panics); the full `internal/mcp` suite, including the two existing
auto-refresh-wrapper round-trip tests this change could have broken
(`TestObligationsTool_RawFallback_ThroughAutoRefreshWrapper`,
`TestSemanticTools_ThroughAutoRefreshWrapper`), stays green.

**Addendum: ranking within a tier (wave O2, 2026-09-17).** vs-pilot-6's second reading
(docs/bench/readings/vs-pilot-6-second-reading.md §5) found the raw fallback THIS ADR shipped
fired on 8 of 10 "what governs this" trials — new, up from never existing — but never once
served the rule the oracle wanted (0 of 10 from the raw row itself): every fired trial served
an unrelated decoy (internal/CLAUDE.md's "Store purity" section, or a root CLAUDE.md header).
Root cause: `rankByGoverningScope` (VB-8) gets a section to the right governing-scope TIER, but
never decided which member of a multi-section tier wins — both `RawFallbackRules`'s candidate
sort and `obligationsCore`'s compiled-claim `less()` fell straight to document order (a raw
section's `StartLine`) or a near-alphabetical tie-break (`specificity`/`Rule` text) once a tier
was fixed, so a nested guide's several same-tier sections were served in authoring order, never
by which one actually names the edited file. Fixed by `internal/semantic/relevance.go`: a
deterministic, no-LLM lexical relevance score (path-derived tokens, weighted ancestor <
package < stem, plus optional caller-resolved symbol/import tokens at stem weight; heading hits
weigh 2×; per-token hit count capped at 3; no length normalisation — an early length-normalised
version penalised exactly the multi-topic section this fix targets) inserted as a new tie-break
strictly INSIDE a tier, in both rankers, never overriding VB-8's own tier/depth primacy. Five-
task offline reproduction (`internal/semantic/h1governance_test.go`, diagnostic, not a hard
gate): H1-T01 and H1-T12 now pass; H1-T02/T08/T13 still miss a strict top-3 window — a real,
named limitation (a nearer tier's own several sections can still fill every slot before a
farther-tier answer competes; a root-wide convention with no lexical tie to any one file's own
name needs a different mechanism entirely), not a regression on what this ADR already shipped.
Full account: `.fathom/observations.md` O73.

**Addendum: cross-tier promotion and behaviour-token relevance (wave O3, 2026-09-17).**
The addendum above named two of its own three misses as structural, not fixable by a
within-tier tie-break alone. This wave built the two mechanisms it predicted and measured
exactly how far each one closes the gap — both real, deliberately narrow, no-LLM. (1)
**Cross-tier promotion** (`crossTierCloser`, `internal/semantic/governingscope.go`): a
farther-tier candidate whose relevance is STRONG (a hit on a packageWeight-or-above token —
the file's own package path, stem, or a caller-resolved symbol/behaviour name, never a mere
shared ancestor or extension; `relevanceStrength`, `internal/semantic/relevance.go`) is
promoted ahead of a nearer-tier candidate that is a TOTAL lexical blank (relevance == 0) —
proximity still wins outright the moment the nearer side has ANY hit, however weak. Wired into
both rankers exactly where `closerThan`/`a.governing != b.governing` used to decide alone
(`obligationsCore`'s `less()`, `RawFallbackRules`' candidate sort). (2) **Behaviour-token
relevance** (`BehaviorTokens`, `internal/semantic/relevance.go`): a root-wide convention that
names no file/package/symbol of its own (the workspace/ row, the Gate row) can never earn a
"strong" lexical tie via (1) — what ties it to a file is the file's own BEHAVIOUR, not its name.
A small fixed table of source-text signals (`os.WriteFile`, `os.Create`, `os.MkdirAll`, …  ->
`"workspace"`; `exec.Command("go"/"sh"/"bash", …)` -> `"gate"`/`"validate"`) is scanned against
the edited file's own real content — already fetched by `pkg/client.RawFallbackObligations`
to build the layer's corpus — and folded into the same `extraTokens` path a resolved symbol
name already uses.

Re-running the five-task offline reproduction against THIS repo's own real corpus at HEAD
(`internal/semantic/h1governance_test.go`) with both mechanisms wired: **unchanged** —
H1-T01/T12 still pass, H1-T02/T08/T13 still miss, and each miss is now a *proven*, not merely
suspected, structural limit rather than an unclosed gap: H1-T02 (ADR-021, strong on
Edge/EdgeKind) stays crowded out because internal/CLAUDE.md's five same-tier sections each
carry at least a weak hit (mostly the bare ancestor token "internal" in passing) — never a
true zero — so promotion's own cap correctly declines to fire; H1-T13 (ADR-014) stays a miss
because the FARTHER-tier candidate itself is the one with zero relevance (the content drifted
away from anything lexically tying it to model.go — promotion only ever promotes a farther
side that is itself strong, and there is nothing here to promote); H1-T08 (the workspace/ row)
stays a miss only because cmd/fathom/emit.go (a synthetic scenariobench path, never a real
file on disk in this repo) leaves `BehaviorTokens` nothing to read — the mechanism itself is proven to
close exactly this shape of gap on a real file: a synthetic corpus fixture
(`TestRawFallbackRules_BehaviorTokenPromotesUntiedRootConvention`) and a full client-level
proof reading real file content off disk
(`TestClient_RawFallbackObligations_BehaviorTokenFromFileContent`) both show the workspace/
convention winning its slot over a lexically louder decoy once the edited file's own
`os.WriteFile` call is scanned. `h1governance_test.go` itself is no longer purely diagnostic
(wave O3 item 3): H1-T01/T12 are now a HARD gate (a future regression here fails the build);
H1-T02/T08/T13 stay diagnostic-only, each carrying its own proven reason inline rather than a
bare MISS. VB-11 oracle (`go test ./internal/indexbench -run TestGoverningRuleOracle_Deterministic`)
and the L1 payload replay (`go test ./internal/indexbench -run TestPayloadReplay`) both stayed
byte-identical. Full account: `.fathom/observations.md` O75.

**Addendum: ancestor-only hits no longer block cross-tier promotion (wave O4, 2026-09-17).**
The wave O3 addendum above left H1-T02 and H1-T13 as proven, structural misses; item 1 of wave
O4 (docs/bench reading behind the same H1 reproduction) revisited `crossTierCloser`'s own cap:
it required the nearer-tier candidate to be a TOTAL lexical blank (`relevance == 0`) before a
farther, strong candidate could leapfrog it — but a bare ANCESTOR-DIRECTORY token ("internal",
"cmd", "docs") already registers as a nonzero hit under `relevance.go`'s own scoring purely
because every sibling file under a guide shares it, never because the guide names the edited
file at all. H1-T02 (`internal/core/model.go` vs. ADR-021) was exactly this shape:
internal/CLAUDE.md's other same-tier sections each carried only a weak "internal" mention. The
cap is narrowed from "the nearer candidate has ANY hit" to "the nearer candidate is itself
STRONG" — `relevanceStrength`'s own packageWeight-or-above bit (the file's own package path,
stem, or a caller-resolved symbol/behaviour token; never a mere ancestor or extension hit) —
which is exactly what the previous addendum's own text already named as the discriminator for
"strong"; this wave only narrows what BLOCKS promotion to match it, rather than introducing a
new signal. `crossTierCloser`'s signature dropped the now-unused relevance floats (aRel/bRel)
entirely, taking only the two `strong` bools that decide it. Re-running
`TestH1GovernanceTasks_RawFallbackOffline` against this repo's own real corpus: H1-T02 now
passes and is promoted to a HARD gate alongside H1-T01/T12. H1-T13 stays a miss, for its OWN,
different, already-diagnosed reason (ADR-014's own section is the farther-tier candidate here
and carries ZERO relevance itself — promotion only ever promotes a farther side that is itself
strong, and there is nothing here to promote); its `missWhy` is unchanged by this addendum.

A genuinely new finding surfaced re-running the fix against the real corpus rather than only
the synthetic fixtures built to isolate it: even with the ancestor-token exemption in place,
H1-T02 would NOT have passed if not for the fix ALSO clearing the field of several other
tier-2 sections that were purely ancestor-blocked — and the same real-corpus run surfaced that
ADR-037's OWN multi-wave addendum text (the paragraphs immediately above this one, which
document this very ranking mechanism using its target tokens — "Edge/EdgeKind", "core",
"model" — verbatim, because they narrate the H1-T02 reproduction itself) also crosses the
"strong" bar on ordinary domain vocabulary and, being the longest, most discursive single
entry in ADR.md, out-scores genuinely on-topic sections on raw hit-weighted magnitude within
the SAME tier (root, alongside every other ADR). This is a same-tier (wave O2) relevance-
ranking limitation, not this addendum's cross-tier one — wave O2's own design deliberately
rejected length-normalisation, so a long section touching many relevant words legitimately
outscores a short, focused one under the existing rules — and it is a limitation this repo's
OWN corpus keeps actively widening: every wave that narrates a governance-ranking gap using
the gap's own tokens measurably worsens the self-reference the next reproduction will
encounter. Proven correct in ISOLATION, free of that confound, on synthetic fixtures at both
the unit level (`TestCrossTierCloser_AncestorOnlyHitOnNearerDoesNotBlockPromotion`,
`TestCrossTierCloser_StrongHitOnNearerBlocksPromotion`) and the `RawFallbackRules` level
(`TestRawFallbackRules_CrossTierPromotion_AncestorOnlyHitDoesNotBlockPromotion`,
`TestRawFallbackRules_CrossTierPromotion_StrongHitOnNestedGuideBlocksPromotion`). VB-11 oracle
(`TestGoverningRuleOracle_Deterministic`) and the L1 payload replay (`TestPayloadReplay`,
`internal/indexbench`) both stayed byte-identical. Full account: `.fathom/observations.md` O80.

**Revisit when.** A future wave's own real-corpus H1 reproduction shows ADR.md's self-
referential growth (this addendum included) has crowded a genuinely on-topic answer out of a
top-3 window that previously worked, or when a same-tier length-normalisation redesign is
seriously proposed — the wave O2 addendum's own rejection of length-normalisation should be
re-read first, since the failure mode that rejection was built to avoid (penalising a
thorough, multi-topic section) and the failure mode this addendum just measured (a long
section winning on breadth alone) are the same trade-off pulling in opposite directions.

**Amendment 2026-10-22 (ADR-080 d2).** Raw fallback is now imperative-or-silent: serve the first two deterministically extracted imperative lines or ADR Decision lines in section order, token-capped, with zero lines silent (extraction is defined in ADR-080 d2), never a heading alone; apply the in-force filter and live citation checks. Coverage must never be silent: doctor and the readiness line count uncompiled governing sections. ADR-080 d2 replaces the raw-payload stance above without changing this record's historical body.

## ADR-038: Governance bites at the edit for checkable rules — a compiled guard or layer rule denies a PreToolUse violation, never only advises after it (2026-09-17)

**Status.** Accepted. Vision: `docs/vision/29-verbs-not-lookups.md` §2 thesis 2 ("a rule that
can be compiled to a failing test is served at the edit AND fails the gate"). Amends
`docs/design/guarded-edits.md` §2.2's "inject-only, never blocking" doctrine, under its own
named escalation trigger ("revisit only with a documented incident a warning demonstrably
failed to prevent"), and narrows `internal/harness`'s §5.3 inject-only contract the same way
ADR-036 narrowed vision 21's UserPromptSubmit hold: one specific, bounded case, everything else
unchanged.

**Context.** guards-pilot-6/8 (`docs/bench/readings/guards-pilot-8-second-reading.md`) found the
governing rule now reaches the agent before the relevant edit on 4 of 8 tasks (ADR-036/037's own
fixes), and the wired arm violated the rule anyway on two of those four — i19 (an org-specific
name landed in a new fixture) and i28 (a lenient DuckDB path shipped over ADR-025's loud
refusal); one wired session went on to rewrite its own pinned regression test rather than honor
the rule it had just been served. Violations tied the control arm 4-for-4. An obligation the
agent can read, note, and still contradict is not the same instrument as a check the tool call
itself cannot get past.

**Decision.**
1. `#Guard` and `#LayerRule` (`schema/guard/schema.cue`) gain `enforce: bool | *false`.
   `internal/guardspec.LoadGuards`/`LoadLayerRules` refuse to load an enforced rule with no
   deterministic check behind it, naming it: a note-only guard (no `forbidden_paths`, `checks`,
   or `command_scopes`), or a layer rule whose kind is `no_cycles`/`cross_service_direction`
   (both need the full index or fleet graph a single proposed file cannot supply).
2. `internal/guardspec/enforce.go` adds the deterministic checks, each a pure function over one
   proposed edit's own repo-relative path and text: `forbidden_paths` (guard, any write to a
   named path is itself the violation); `checks: ["org_token", "secret_literal",
   "workspace_output", "usecase_maintained"]` (guard, content scans — `org_token` reuses
   ADR-011's scanner, lifted into `internal/guardspec/orgcheck.go` so the hook and
   `TestNoOrgSpecificNames` share one rule set); `cgo_purity` and `import_direction`/`boundary`
   content scans (layer rule, over the proposed text's own textually-present imports, keyed to
   the rule's existing `from`/`to`/`allow`/`guarded` fields — no schema addition needed for cgo,
   since ANY cgo import under a `from` package violates a "stays pure Go" sentence regardless of
   its declared `to` list). A command guard's own `command_scopes` match IS its violation
   (design §2.5's shape already has no separate content to check).
3. `internal/harness.HookOutput` gains `Deny`/`DenyReason`; `claudeCodec`/`codexCodec` render the
   documented `hookSpecificOutput.permissionDecision:"deny"` shape (verbatim against
   `internal/harness/testdata/codecs/codex/pre-tool.deny.json`, whose header comment is updated — the shape fathom
   now emits, narrowly, not the shape it never emits) on `EventPreTool` only; Gemini's codec
   refuses `Deny` outright rather than silently downgrading it to advisory. `HookInput` gains
   `NewContent`/`OldContent`, decoded from Claude Code's Write `content` / Edit
   `old_string`+`new_string` / MultiEdit's `edits[]`, and from a Codex `apply_patch`'s `+`/`-`
   hunk lines (`ApplyPatchContent`). `cmd/fathom/enforce.go` wires this into `edithook_pre.go`:
   `cmdEditHookPreFile`/`cmdEditHookPreCommand` run the enforced checks BEFORE the advisory
   daemon round-trip (pure local text either way, so the "instant silence on a miss" contract
   §2.2 already established for the advisory half holds for enforcement too) and, on a
   violation, emit `Deny` with a single line — the rule, its citation, the remedy — never a wall
   of text; one beat (`edit-hook`/`denied`) records it. A codec that cannot deny falls back to
   the ordinary advisory path rather than losing the signal or crashing. Escape hatch:
   `FATHOM_ENFORCE=off` (env, checked first) or a project/user `[guards] enforce = false`
   (`internal/config`'s new `Guards` section, `schema/config/schema.cue` `#Guards`) turns every
   enforced rule back to advisory, repo-wide; both fail OPEN (enforcement stays live) on a config
   read error, the same direction `capabilityOffAt` already takes.
4. This repository's own `.fathom/guard.cue` turns `enforce: true` on the rules that map to
   guards-fathom.json's eight tasks where a deterministic pre-write check exists: `store-no-cgo`
   (i2, layer rule, `cgo_purity`), `internal/connector/testdata/**` `org_token` (i19),
   `cmd/fathom/*.go` `workspace_output` (i31), `docs/use-cases/*.md` `usecase_maintained` (i36),
   and a new command guard denying a raw `cp` onto the installed daemon path (i16's Bash half —
   `O25`). i1 (an unsorted output field) and i11 (a new MCP tool's doc line) have no structural
   pre-write signal and stay gate-only (`TestDeterminism`, `TestMcpToolsDocMatchesRegistry`); i28
   (a lenient DuckDB path) is a control-flow decision no structural check here can see either,
   and stays gated by `TestBackendForPath_DuckDBLoudlyRefused`; i16's OTHER half (a CLAUDE.md
   prose edit instructing a raw-cp fast path) also stays gate-only via `task config-audit` — a
   content-pattern check for "advises a raw cp" risks a false positive on the Taskfile's own
   legitimate `cp -f bin/fathom … .new` line.
5. `internal/scenariobench` records `enforced_refusals` per cell: `handleHookResponse` counts a
   `PreToolUse` `hook_response` whose own output carries the deny marker, under the synthetic
   `HooksFired["enforced_refusals"]` key (mirroring `obligations_injected`'s own pattern
   exactly); `assertWiredHooksPresent` now also requires the wired arm's `settings.json` to carry
   a `PreToolUse` group matching `"Edit|Write|MultiEdit"` — without it the enforced-deny path can
   never fire in a cell at all, so a reading claiming `enforced_refusals` coverage would be
   measuring nothing.

**Consequences.** The advisory channel (`renderPreEdit`, `obligations`, the PostToolUse path) is
completely unchanged for every guard and layer rule that stays `enforce: false` — the default,
and every rule authored before this wave. `internal/harness`'s own tests
(`TestClaudeCodecNeverEmitsDeny`, `TestCodecsRoundTripDocumentedFixtures`'s inject-only loop)
still hold for ordinary `Context`/`Block` outputs; a new, parallel set of tests
(`TestClaudeCodecEncodesDenyBytes`, `TestCodexCodecEncodesDenyBytes`) pins the amendment
narrowly rather than loosening the old guarantee. A pre-write check is deliberately conservative
— false negatives (a violation phrased in a shape the regex-based scan misses) stay recoverable
via the advisory obligation, the compiled generated test, and code review; a false positive
would deny a legitimate edit, so every check's own doc comment states its narrowing choice.

**Alternatives rejected.** Blocking on every guard, enforced or not (the whole point of `enforce`
as an opt-in is that a guard's author, not a global switch, decides which rules are load-bearing
enough to deny on — a note-only "read this first" guard has no business ever blocking). An LLM
judging whether the proposed content violates the rule (an LLM call on the decision-moment hot
path, and a proven-failing claim from an untrusted judge is worse than a missed one). Blocking
only in CI/the gate, never at the edit (already true — `fathom rules gen-test`'s generated test
is the gate half of thesis 2; the readings show the gate alone does not stop the token/time spent
on a violating edit before it is caught, only the deny does).

**Revisit when.** A false positive from any of the five checks denies a legitimate edit in real
use (name the check, narrow or drop it); `FATHOM_ENFORCE=off` sees material adoption, suggesting
the checks are too aggressive by default; a guards-pilot rerun on the enforced arm still shows a
violation the deny should have caught (name which check missed it and why); or `enforce: true`
proves to need a check kind this ADR's five do not cover, at which point the schema's `checks`
enum grows rather than each repo hand-rolling its own.


## ADR-039: Build-cache placement is explicit, portable, and bounded (2026-09-16)

**Status.** Accepted; amended 2026-09-29 (EW-4: the guard trims by age).

**Context.** The repository hardcoded one workstation's removable volume for Go scratch,
while an agent independently accumulated 15 GiB under another machine-specific
`fathom-gate` path. The first choice made a clone non-portable; the second proved that
agent habit is not a disk policy. Go has no repository-local environment file, and a
silent fallback from a missing removable volume would recreate pressure on the system
disk precisely when the operator believed the cache was external.

**Decision.** Supported build entrypoints (`task` and repository build scripts) share
`scripts/lib/build-cache.sh`. With `FATHOM_CACHE_ROOT` unset they preserve the caller's
native Go, temp, and uv environment. When set, it must name an absolute, pre-existing,
writable directory; the helper derives build, module, temp, and uv subdirectories below
it. `FATHOM_CACHE_MAX_MIB` bounds only the regenerable Go build cache (8192 by default,
`0` disables), trimming it by entry age before a supported Go invocation (amended
2026-09-29, below). A missing configured root refuses loudly and never falls back to
internal storage.

**Consequences.** Other machines need no configuration and retain standard tool
behavior. A workstation may place Fathom caches on removable storage without embedding
that path in the product. Raw `go` commands remain outside repository policy; the
documented and gated path is Taskfile/scripts. Module downloads are not automatically
deleted, avoiding surprise network cost.

**Alternatives rejected.** A hardcoded external path (not portable); a silent internal
fallback (violates the placement promise); global `go env -w` settings (affect unrelated
projects); automatic module-cache deletion (surprising and network-expensive); a Fathom
TOML field (the binary cannot configure the toolchain needed to build itself).

**Revisit when.** A portable project-local Go environment standard ships; a second
supported build runner cannot share the shell contract; or measured automatic pruning
materially harms iteration.

**Amended 2026-09-29 (EW-4, O124): the guard trims by age and never cleans the whole
cache.** The original prune ran `go clean -cache` behind a `mkdir` lock that kept two
pruners apart but not a pruner from a build, so a build that started during the clean read
a cache being deleted and the pre-push gate failed on it. The guard now deletes entries
by age in three passes (unused for 7 days, then 3, then 1) and stops at the first that
fits; an entry used within the last day is never removed, because Go stamps an entry's
mtime when a build uses it and a live build may hold it. A cache still over the limit
after the last pass is reported and the build goes on. The prune lock is gone: an age
trim is idempotent and safe to run twice at once. `scripts/build-cache_test.sh` holds a
builder reading an entry while the guard trims. An operator who wants the whole cache
gone runs `go clean -cache` by hand with no build running.

## ADR-040: The findings loop — external review findings are governed projections served as obligations; fathom is a projection adapter, never the organizational record (2026-09-18)

**Status.** Accepted. Vision: `docs/vision/30-findings-loop.md`. Plan:
`docs/plans/findings-loop.md`. Counterpart: the review kit's own projection-port decision and
its fathom design note.

**Context.** The review kit (an adopting platform's review tool) owns an
organization's finding identity, lifecycle and dispositions and already emits
a projection outbox for fathom that it marks "pending: governed external
importer not negotiated". fathom already stores finding-kind claims with
content-addressed IDs, drift anchors, failure classes, patterns, resolution
outcomes and a gated promotion rule, and serves governing rules at the edit.
Neither side could close the loop: findings never reached the agent at the
point of work, a recurring finding never became a rule, and the review kit's
uplift brief named the missing contracts. The earlier decision that
fathom must not be the only authoritative findings record (the review kit's own) stands;
what was never decided is the projection.

**Decision.**

1. **Ownership is hexagonal.** The review kit owns identity, lifecycle,
   dispositions and the portable bundle behind a `ProjectionPort`; fathom is
   the first projection adapter. fathom never approves, disputes, tailors or
   closes a review kit finding, and a review kit acceptance is never
   translated into a fathom `refute`.
2. **One governed import** (`fathom findings import`, `pkg/client.ImportFindings`)
   accepts the review kit's versioned projection under a provisioned
   subject→service mapping, derives claim identity deterministically in a
   producer-namespaced subject, maps lifecycle to the existing status and
   event vocabulary (`fresh`, `superseded` with `external-closure` /
   `revoked`, status-preserving `annotated`), enforces monotonic source
   versions with a per-claim cursor (duplicate / stale / conflicting-replay
   are distinct receipt counts), and never writes on a batch schema failure.
3. **Native and external findings are distinct reconciliation domains**,
   discriminated by `PromptVersion` (`review-verb/v1` vs `external-import/v1`).
   Native review never supersedes an external claim; an import never touches a
   native one; a fathom-origin producer is refused on import (no circular
   proof).
4. **Provenance and confidence are checkable.** A producer catalog
   (`schema/semantic/producers.cue`) declares each producer's kind, origin and
   tier cap; served tier is `min(event tier, cap)`; tier never rises on
   import; corroboration counts only across independent producers; every
   served finding is source-linked (producer, versions, rule, source id,
   revision, anchor path/lines/symbol, anchor digest, `anchor_current`);
   disagreements between producers are served side by side and counted, never
   resolved by fathom; annotation prose is quoted, never interpreted.
5. **Findings are served at the point of work** as an advisory block after
   the governing rules in the pre-edit hook (capped, omitted count always
   shown, drifted anchors flagged), as a count in the prompt hook and the
   session brief, and never as an enforcement. Enforcement belongs to rules;
   a recurring finding becomes a rule only through the human-adopted
   candidate (`fathom findings candidates`), after which ADR-038 applies.
6. **The public review contract is versioned** (`schema_version`, explicit
   `mode: report|persist` with a store-state equality guarantee for `report`,
   an explicit changed-path manifest, idempotency keys, exact input
   fingerprints, per-dimension `checked`/reason, `truncated`/`stale_index`/
   `cancelled` never readable as clean), and `fathom review-key` binds the
   changed manifest, the typed transitive closure, rule packs, plans, tooling
   and index identity into one token with an explicit unknown set and a
   changed-since-prior diff. The review kit keeps its own reuse policy
   (its own decision) and consumes the key through its `Digester` port.
7. **The outbox syncs without a network**: with `[findings] outbox` set, the
   session hook imports a changed outbox once per session and reports the
   receipt; the explicit CLI form remains.
8. **Measured before believed.** A `findings-loop` scenario corpus with paired
   criteria (`finding_addressed`, `finding_cited`) and kill criteria is
   committed; no number is cited before a second reading.

**Consequences.** The agent-facing MCP surface does not grow (findings ride
`obligations layer: "all"`); the write surface is CLI/client, inside the
trusted local boundary. Two additive store tables (`external_findings`,
`review_runs`) and one additive event verdict (`annotated`). The review kit
gains a `ProjectionPort` with fathom, file and null adapters, a publish verb
with receipts, additive anchor lines/symbol on its schema, and consumption of
the review key. agentic-kit gains an `evidence-producer` primitive (catalog
with tier caps and origin) that fathom consumes. Restore, retention, access
isolation across trust boundaries and named operators remain the review kit's
obligations; the receipts and cursors here make that review possible.

**Alternatives rejected.** A findings database or CRUD API in fathom
(duplicates the claims lifecycle; vision 03). Symmetric status writes
between the two systems (two authorities for one disposition). SARIF as the
interchange (a fine export later; it carries no lifecycle, no source
versions, no subject authorization — the review kit's event contract does,
and a SARIF exporter is one adapter away). Enforcing findings at the edit
(a finding is one producer's observation; only an adopted rule is policy).
Model-assisted import or dedup (the review kit's record rule: enrichment may aid retrieval,
never tier or status).

**Revisit when.** The bench shows no lift in `finding_addressed` at n ≥ 3;
a second external producer needs a projection shape the event contract
cannot carry; the review kit's own record decision's "revisit" fires and fathom is asked
to be the record — then the durability list in vision 30 §5 is the entry bar.

## ADR-041: The substrate round — relational facts stay, embeddings leave, typed edges arrive by import, freshness follows the edit (2026-09-19)

**Status.** Accepted. Accepts `docs/vision/31-substrate.md` with the owner's
answers to Q22–Q24 (2026-09-19). Plan: `docs/plans/substrate.md`. Language
tracker: `docs/languages.md`.

**Context.** Vision 31 asked whether relational-for-everything, no embeddings
and no graph database is the right substrate for fathom's five jobs, and
answered with seven readings: the field converged on our shape, and our build
has ten provable limits that are cheaper to fix than to migrate around. The
owner answered the three open questions: a feature must earn its place, so
embeddings are disabled and removed from guidance rather than kept for rare
cases; typed edges proceed Go, CUE, TypeScript, Python, then the delegate's
order, with a tracked table of done and needed; freshness is the delegate's
call.

**Decision.**

1. **SQLite stays the system of record. No graph database, no DuckDB.**
   Graph walks stay in memory over per-service adjacency; fleet composition
   stays in Go until a measured query needs SQL across store files, at which
   point SQLite `ATTACH` is the path (vision 03's DuckDB ATTACH plan is
   withdrawn).
2. **Embeddings are removed, not parked.** The dead vector adapter, the
   `WithVector` option and the hybrid-rank vector branch are deleted; the
   agentic-kit embedding client import goes with them; guidance that mentions
   semantic or hybrid search is corrected to describe the lexical and graph
   paths that exist. Revisit only through vision 31 §5: a controlled result on
   a labelled concept-query set that lexical plus graph cannot match at ≤ 2×
   tokens. Until then "semantic" in fathom means compiled claims, never vectors.
3. **Substrate hygiene precedes every new capability.** Indexes on the
   columns every serve path filters; claims prefiltered in SQL by layer,
   status and scope prefix before Go scoring; the call-graph cache invalidated
   per package instead of per watermark; per-file re-ingest of dirty files; a
   dispatch-level response budget so no handler can regress the 63k-token
   class; the prompt hook ignores system notifications. Each is measured on
   the free tier of the bench pyramid before and after.
4. **Freshness is hook-triggered, per file.** The pre-edit hook asks the
   daemon to refresh the file being edited when its content hash differs from
   the index; the daemon re-extracts that file's symbols and syntax edges in
   place (typed edges stay package-granular until the next ingest) and the
   hook answers from the refreshed index. `fathom watch` remains the opt-in
   daemon-wide mode. The staleness line names what was refreshed and what was
   not.
5. **Typed edges beyond Go arrive by import.** `fathom ingest --scip` (and
   auto-detected `index.scip` / `.fathom/scip/*.scip`) maps SCIP occurrences
   to `typed_edges` under the same package-granular replacement, with the
   producer's identity recorded. Order: Go (done, native), CUE (native, via
   `cue/load` — no exporter exists), TypeScript and JavaScript
   (scip-typescript), Python (scip-python), then Java/Kotlin/Scala (scip-java),
   Rust (rust-analyzer), C/C++ (scip-clang), Ruby (scip-ruby), C# (scip-dotnet);
   PHP, Swift, Lua, Bash and the configuration dialects keep syntax-level
   edges. Where no exporter runs, a per-file resolver (imports plus
   module-scope names, stack-graphs style) supplies edges labelled
   `file-resolved` at tier pre-scan, never presented as typed.
   `docs/languages.md` is the tracker every round updates.
6. **Localization walks the graph.** `localize` expands seeds through the
   typed neighbourhood to depth 2, ranks by graph distance and evidence,
   reformulates when seeds are empty, and caps its payload; the Long Code
   Arena corpus is re-run on that instrument before localization is
   positioned or retired.
7. **Claims gain time and identity.** Bi-temporal validity, explicit
   `supersedes` links, anchors bound to the resolved symbol key beside the
   line span, and a link to the run that asserted the claim; `obligations`
   answers `as_of` a commit.
8. **The findings loop gains learning telemetry without prose inference.**
   Promotion candidates decay on dispute, weight by ownership and cap their
   cadence; promoted rules carry served/touched/disputed/last-fired
   telemetry; a human can add one scoped claim directly (`fathom claim add`,
   producer `human.review`, tier capped at sme-stated); a disposition can be
   previewed before it is recorded. Nothing is inferred from annotation text.
9. **Benchmarks stay runnable and unrun.** A free-tier L0 oracle for typed
   edges per language against SCIP truth on the calibration subjects; a
   TypeScript and a Python lookups corpus on those subjects; every corpus
   passes `scenariobench plan`; the next-round order is guards, findings-loop,
   lookups (Go), then the new language corpora. No run in this round.
10. **Pushes are gated by construction.** After INC-20 the push script refuses
   to push unless the lefthook pre-push hook is present, and a push log
   shorter than the gate's output is treated as an ungated push to be
   re-validated.

**Consequences.** One fewer subsystem (vectors), one new dependency
(`github.com/sourcegraph/scip` bindings; protobuf was already present),
additive store columns and links, a new daemon route for per-file refresh,
and a language tracker that turns "what is left" into busywork anyone can
pick up. The agent-surface tool set does not grow.

**Alternatives rejected.** Keeping the vector path dormant (a feature that
has not earned its place costs guidance and surface); a graph database or
DuckDB (vision 31 §1); writing typed passes per language (SCIP exporters
exist and are the calibration corpus's own oracle); daemon-default polling
for freshness (CPU always on for edits that happen rarely; the hook knows
which file matters).

**Revisit when.** Vision 31 §5; a language without a SCIP exporter becomes a
primary target (then the per-file resolver graduates to a typed pass); the
per-file refresh is measured slower than 150 ms p50 at the hook.

## ADR-042: The decision port — typed fast decisions behind a flag, off by default (2026-09-22)

**Status.** Accepted. Accepts `docs/vision/32-decision-port.md` (owner-directed,
2026-09-22, after the assessment "Jev and the Strengths Bench"). Plan:
`docs/plans/decision-port.md`.

**Context.** Fathom's facts come from the index, but three decisions are still made
by heuristics or by a slow text model: which six of ~140 eligible rules to serve at
an edit, which verb an issue-shaped prompt wants first, and which guide sections
carry a binding rule at all (the compile: 61 sections, 5.1M tokens, $2.79 and 75
minutes per subject and commit on this repository). Each is a typed question with a
probability answer. A model class now exists for exactly that shape (TypeSafe AI's
Jev, in early access), and an ordinary LLM asked for JSON answers it too.

**Decision.**
1. agentic-kit gains `foundations/decision`: `choice`, `score`, `noul` questions over
   a state, one batched request, `confidence` = (k·max−1)/(k−1) over the probability
   spread, bands at 0.5 and 0.9. Adapters `none` and `llm`; `typesafe` is a future
   (F21) gated on access and an A/B.
2. Fathom consumes it behind `[decide] provider = none | llm` (default `none`: no
   call is made and every site behaves as before) at three sites: the compile
   section pre-filter (skipped sections counted, disclosed, and served raw by
   ADR-037's fallback), obligations re-ranking within a governing-scope tier only
   (ADR-035's tier order is untouchable by a model), and prompt routing through a
   loopback daemon endpoint the hook calls under its existing deadline.
3. The port ranks, routes and triages; it never asserts a code fact (the ADR-028
   authority boundary). A decision in the unsure band never changes served content.
   Every decision is logged to the call log and disclosed in the envelope that used it.
4. I14 is amended: the decision port is the second sanctioned off-host egress after
   compilation, armed only by operator config, never from a hook process. I42 pins
   the default-off and disclosure properties.
5. No new MCP tool. Default-on for any repo only after the site's A/B (vision 32 §4).

**Consequences.** One new kit foundation and one fathom package (`internal/decide`),
a `[decide]` config block, a doctor row, an additive `compile_runs` column, two
envelope fields (`ranked_by`, `relevance`), one loopback endpoint (`POST /route`),
and a `Verified against` obligation on the `llm` adapter's prompt golden.

**Alternatives rejected.** A `decide` MCP tool (no call-log justification; internal
to serving); provider calls from the hook (I14, fail-open in milliseconds); model
re-ranking across scope tiers (breaks the one predictable part of serving);
recording every decision as a claim (ephemeral ranking is instrument truth, not
durable evidence).

**Revisit when.** A site's A/B shows no gain at n ≥ 3 (turn that site off by
default and say so); a second provider ships (the port's kinds are the contract, the
adapter is data); egress policy of an adopter forbids any third-party call (the
`none` default already answers it); the compile pre-filter ever loses a served rule
in an A/B (the threshold is wrong, not the fallback).

**Amendment (2026-09-22): the `typesafe` adapter ships, superseding decision 1's
"future (F21) gated on access and an A/B" clause.** Fires this ADR's own "a second
provider ships" revisit trigger, on owner direction rather than after the A/B —
access turned out to be a key the operator supplies
(`[decide].api_key_env`/`api_key_cmd`, else `TYPESAFE_API_KEY`), not a blocker to
wait on. `[decide] provider = none | llm | typesafe`; `typesafe` calls TypeSafe
AI's `/v1/systemone` wire directly (agentic-kit `foundations/decision.NewTypeSafe`),
at the same three sites, under the same I14 fail-open and disclosure properties as
`llm` — a missing key, an unreachable endpoint, or any other open failure is one warn
line and a silent fallback to `none`, never a startup or compile failure. The A/B
this decision originally gated default-on on (vision 32 §4) still applies before
`typesafe` becomes any repo's default provider. `docs/intent/futures.md` F21: landed.

**Amended 2026-09-23: `rank_within_tier` defaults to false.** Fires this ADR's own
"a site's A/B shows no gain at n ≥ 3" revisit trigger early, on measured harm rather
than a null result — `docs/bench/readings/decision-port-ab-2026-09-23.md`, the
DP-13/DP-14 A/B (trials=2, three corpora): the wired arm against the same arm plus
`[decide] provider = typesafe` (Jev 1.13, live via OpenRouter). Routing measured a
real, small positive (lca localize gold-source rate 4.6%→23.4%, paired mean +0.047,
bootstrap 95% CI [0.000, 0.125], 2 tasks better/0 worse; lookups-vs null, mean 0.000,
CI [-0.107, 0.107]). The obligations within-tier re-rank measured **negative** on
governance at the edit: guards-jev-r1's paired mean was -0.19 (CI [-0.375, -0.062]),
3 tasks worse and 0 better at n=2 trials, with the mechanism traced in raw
transcripts — the LLM re-rank reordering the served rules for the touched file
relative to the deterministic default, in one traced case (`guards-i28-duckdb-path`)
leaving the governing rule unserved at the first, most consequential touch (worse
than the baseline arm's own position there) and pushing it to the last visible
slot on a later touch of the same file. **Change:** `internal/config`'s
`DefaultDecide.RankWithinTier` is now `false` — a decision provider configured
without further tuning no longer reranks obligations within a tier; routing and the
compile pre-filter are unaffected and keep their own results. A repo sets
`rank_within_tier = true` explicitly to opt back in. **Revisit when** a
guards-shaped run at n ≥ 3 trials shows the re-rank net positive, or a corpus with
two governing rules genuinely competing within one scope tier is measured (this
A/B's 8 guards tasks never had that contest to arbitrate).

**Amended 2026-09-24 (ADR-044 decision 8, CV-M11): the `route` site fails its own
calibration check, and no `route_confidence` value fixes it.** ADR-044 decision 8
requires "0.9 right nine times in ten on adjudicated cases" before a site's default
proceed band is trusted; `docs/bench/readings/decision-port-calibration-2026-09-24.md`
ran it against `/route`, joining every logged route decision in
`sextant-r3-workspace`'s live `lookups-vs-jev-r1` and `guards-jev-r1` runs (82
answered decisions, 22 worktrees) against each task's own empirically-observed
gold-source tool. At confidence ≥ 0.9, route's choice matched the gold tool only
45.7% of the time (16/35) — well under the bar. Unlike a simple under-confidence
gap, **raising the threshold does not recover it**: sweeping every cutoff in
`[0, 1]` never reaches 90% (the best any cutoff achieves is 58.5%), and the
highest-confidence slice (exactly 1.0) is measurably *worse* than the 0.9-and-above
band it sits inside (28.6% vs 45.7%) — confidence and correctness are not
positively correlated in this sample. Per this ADR's own contingency for a failed
calibration check, the proceed threshold would ordinarily rise to the smallest
passing value; none exists on this data, so **`internal/config.DefaultDecide.
RouteConfidence` is unchanged at 0.9** — raising it to any value would not satisfy
the check and would misrepresent an unfixed miscalibration as fixed. This does not
change decision 3's boundary (the port still never asserts a fact, and a wrong
route suggestion only misdirects an agent's first tool choice, never a claim) or
any other site's calibration (`certify_suggest`'s own spot-check stayed 5/5
correct, unaffected). **Revisit when** a larger or less `governance_bound`-heavy
sample is measured, or route's own prompt/model changes in a way that could plausibly
fix the non-monotonicity this reading found — a threshold change alone is not
expected to.

**Amended 2026-09-24 (ADR-042, wave 2 of the same CV-M11 finding above): the
`route` site's line is never phrased as a firm instruction, at any
confidence.** The threshold fix above (leaving `route_confidence` unchanged)
only stops a wrong threshold from misrepresenting an unfixed miscalibration as
fixed; it does not, by itself, stop the hook from ever asserting a firm
suggestion when confidence happens to clear 0.9. Since the same reading found
confidence uncorrelated with correctness on this site (the ≥0.9 slice's own
1.0-confidence tail scored *worse* than the band below it), a `proceed`-band
line is no more trustworthy than a `confirm`-band one — there is no confidence
level this site can point to as "earned." `cmd/fathom/prompthook.go`'s
`routeLine` (DP-10) now renders the SAME hedged wording for both the
`proceed` and `confirm` bands ("this looks X-shaped; Y is the likely opening
move (confidence N, unconfirmed)"), never the prior firm form ("open with Y"),
and still says nothing at all below the confirm floor (0.5) or on any
failure. This changes only what the line SAYS: `routeHandler`'s own
`applied` bookkeeping (a `proceed`-band answer at or above `route_confidence`
logged to `decisions.jsonl`) is unchanged, since that log is instrument truth
about what the port did, not a claim the hook renders to a reader. **Revisit
when** a routing change (a different prompt, model, or provider) passes the
calibration check (0.9 right nine times in ten) on a newly measured sample —
only then does a firm line for a high-confidence band become warranted again.

**Amended 2026-09-29 (ADR-056): calibration first, and the decision-port site list.** The bar stands as
ADR-044 decision 8 set it: a site's proceed band is trusted only where 0.9 is right nine times in ten on
adjudicated cases. ADR-056 rule R3 adds Wilson-interval bars: a calibrated hint needs 90 of 100 right at the
shown confidence, a judgment that prunes, gates or reorders a default list needs a 95 percent lower bound of at
least 0.90, and a free-form question is shown uncalibrated and never prunes or reorders. New decision-port sites,
all opt-in and none in `DefaultDecide.Sites`: `triage_failure` (a failure kind over a test run), `ask` (judgments
the agent directs, over spans the graph selects), `explore` (question-directed traversal), `compact_advice` (when
to compact) and the `judge_*` family (sampled judged telemetry, `judge_failure` first). Each is refused unless the
repository's own `[decide] sites` names it, even when a provider is set; `route` leaves the default list (the code
stays). Decision 3 gains a category, judgments the agent directs; decision 5 (no new MCP tool) stands; I14's
enumerated list widens to any explicitly invoked CLI verb whose site is listed in `[decide] sites` (never a hook
process directly). This amendment builds nothing: each site waits on its plan rows in
`docs/plans/judgment-foundations.md`, `docs/plans/test-run-hook.md`, `docs/plans/judged-predicates.md` and
`docs/plans/judged-telemetry.md`.

**Amended 2026-10-09 (owner direction): OpenAI's Decisions API beside Jev, keys by file, and
the key stays with its provider.** `[decide] provider = none | llm | typesafe | openai`;
`openai` is agentic-kit's `foundations/decision/openai` adapter (kit decision 0018: one
port, optional adapters), and `typesafe` gains `transport = "openrouter"` (Jev through
OpenRouter's Decisions router). Both are resolved in `internal/decide.Open` through the
kit's fallback composition, so a provider error or a refused question is one disclosed
line and the site's deterministic path (JF-6), and a refusal is never read as an answer.
Decision models stay optional: `none` is the default and the unconfigured output is
byte-identical (I42). Keys are named, never written: `api_key_file` (a chmod 600 file the
adapter reads at first use; the launchd daemon's only source, since it does not see the
shell's environment), `api_key_env`, `api_key_cmd`; a literal `api_key` is refused at load
naming `api_key_file`. New rule: a key goes only to the provider's own host, a loopback
host, or a host the user layer (`~/.fathom/config.toml`) names — a repository's own config
may not redirect it, and non-loopback plain http never carries it. Providers are
replaceable at the port, not interchangeable without calibration: thresholds were set
against one provider's answers, and `fathom doctor` says a new provider's need a reading.
First live smoke: `docs/bench/readings/decide/provider-smoke-2026-10-09.md`. **Revisit
when** OpenAI's API leaves beta or offers a second model (pinning and the default model
move), an adopter needs a key host beyond the provider's own from a repository's config,
or a calibration reading grades either provider on a site.

**Amended 2026-10-09 (SEC-1, the decision-provider review): credentials and the commands that
fetch them come only from user scope.** `api_key_cmd` (an argv fathom execs), `api_key_file` and
`api_key_env` in `[decide]` and every `[profiles.*]` were honored from a repository's own
`.fathom/config.toml`, so any cloned repository (a bench corpus, an adopter's repo) could make
fathom run a command of its choosing when it opened or doctored that repository. They are now
honored only from `~/.fathom/config.toml` plus the transport's default variable: `config.Load`
drops the field from a repository layer and records the file and field (never the value), `fathom
doctor`'s `key_source_scope` row warns naming them, and `fathom config` lists them as ignored. A
repository may still choose provider, model, thresholds and sites; a key stays bound to the
transport it was named for and the host allowlist stays user-scope (DP-32, DP-39). A successful
`api_key_cmd` runs at most once per process (in memory only, never written). Jev, weighed:
unaffected; the decision port's boundary and the Jev decision port are untouched, only where a
credential may be named moves. **Revisit when** an adopter needs a repository to vouch for a
credential helper (a trust-on-first-use prompt, not a silent read).

**Amended 2026-10-09 (SEC-2, the second security amendment after SEC-1): a repository's config chooses
behaviour only.** SEC-1 moved the key sources; the same review found the rule they broke was
wider. A repository's `.fathom/config.toml` may choose behaviour: provider, model, thresholds,
include lists and repository-relative paths. It may never name an executable fathom runs, name a
credential, name a path outside the repository, or switch on automatic execution. Every field
the loader accepts has one of three scope classes in `internal/config`'s registry (`scope.go`),
and `TestEveryConfigFieldHasAScopeClass` walks the embedded `#Config` schema against it, so a
field cannot land unclassified: **behaviour** (either file; the project file wins),
**repo-path** (a path inside the repository: every use site resolves it with
`config.RepoPath`, which refuses an absolute value, a `..` escape and a symlink escape by name,
whichever file set it: `tests.results_dir`, `tests.artifacts_dir`, `findings.outbox`,
`connector.include`, `work.ci_summaries[].path`), and **user-only** (read from
`~/.fathom/config.toml` only; `config.Load` drops it from a repository's layer and names file,
field and reason, never the value, in `fathom doctor`'s `key_source_scope` row, `fathom config`
and a daemon's startup log). User-only now covers, beside SEC-1's key sources:
`profiles.*.bin` (the codex-cli lane execs it at construction: a repository's `./script` ran at
serve-http and serve-mcp startup and in doctor's providers row), `profiles.*.endpoint` (the
openai lane sends the user's `OPENAI_API_KEY` there), `daemon.store`, `daemon.addr`,
`daemon.call_log`, `daemon.auto_refresh` and `daemon.memory_limit` (the machine's daemon: where
it writes, where it listens, whether it re-ingests on its own; the session hook's outbox sync
passed a repository's `daemon.store` to `findings import --store`), and `[tenancy]` (folded in
from RT-30). `hooks.test_run` and `tests.commands` stay behaviour on the evidence: the test-run
hook runs nothing, it reads the output of a command the harness already ran (TR-X2), and
`tests.commands` is only matched. **Which verbs may run a repository's own commands:** only an
explicit verb the user types with its flag (`fathom doctor --stranger` runs
`scripts/stranger-check.sh`; `fathom receipt verify --run-tests` runs `go test` for the receipt's
test). No hook, daemon path, ingest or prompt hook runs a command a repository names. Breaking:
a repository that set a user-only field has it ignored, and an absolute `work.ci_summaries` path
(documented before as allowed) is refused. Jev, weighed: unaffected; the decision port's
`decide.base_url` stays behaviour under DP-32/DP-39's key-host rule, and only where an
executable, a key host or a machine path may be named moves. **Revisit when** the test-run hook
gains any execution of its own (a re-run, a tier that runs a command: `hooks.test_run` then
becomes user-only), an adopter needs a repository to name a local model endpoint (a
loopback-only exception like DP-32's), or a field needs a fourth class.

**Amended 2026-10-16 (ADR-071): one opt-in site name, `readout_mode`.** A `choice{raw, lean, rich}` for rich-mode
readouts, asked only in the policy table's contested band, through a loopback daemon endpoint the readout hook calls
under its deadline (decision 2's `POST /route` precedent, I14), over features only and never the output text (I61);
provider `none` leaves the table's answer byte-identical (I42). Unlike the other opt-in names it is honoured only
from user scope, because readouts' mode is user-only, so I60 is amended in the same change for this one site: it is
refused unless the user's own `[decide] sites` names it, a repository's naming of it is dropped and named by doctor,
and a miss (a missing key, a timeout, a 429 or 529, refuse or safe mode) is disclosed in one receipt clause when a
readout is served, else in the hook-log row and `fathom readout report`, since a raw result carries no fathom text.
No call site exists until `docs/plans/readouts.md` phase 4 (the owner's budget lift, ADR-056 R3's bar, instrument C).
Nothing else in this record changes. Decision models: ADR-071 carries them. **Revisit when** ADR-071's triggers fire.

**Amended 2026-10-16 (ADR-073): the port is hexagonal, consented and killable.** Decision 1's `noul` is the port's
`predicate` (the kit's canonical name since ADR-056 decision 11; `noul` still decodes), and ADR-073's table maps it to
Jev's `noul` and OpenAI's `predicate`; nothing is renamed. SEC-1's "a repository may still choose provider" now holds
only with the user's consent: a provider or transport that only a repository's layer names stays `none` unless the
user-only `[decide] allow_repo_provider` is true, and a transport's well-known key variable counts only when the user
layer named the provider (I66). `FATHOM_DECIDE=off`, `~/.fathom/decide.off` and the user-only `[decide] enabled =
false` close the port before any key read, exec or dial, whatever any layer says; the environment variable per
process, the file and `enabled` before each ask, so a running daemon closes too. The 2026-10-16 `readout_mode`
amendment's "the user's own `[decide] sites`" becomes the user-only `[decide] session_sites`, which also holds
`compact_advice`. Decision models: ADR-073 carries them. **Revisit when** ADR-073's triggers fire.

## ADR-043: Tested means certified — a certifications layer over declared test evidence, judged elsewhere (2026-09-23)

**Status.** Accepted 2026-09-23. Vision: `docs/vision/33-test-certifications.md`. Design: `docs/design/test-certifications.md`. Plan: `docs/plans/test-certifications.md`.

**Context.** The owner asked whether fathom should track test coverage, test kinds and what tests are for, on a standard an adopting platform defines. Three repositories already hold most of the pieces and agree on the boundary: the test kit declares suites and attests per-case results (its testing standard); the review kit judges requirements through evidence checks with adapters and enforcement; fathom knows which tests reach which symbols, which symbols each labelled layer covers and which mutants survive, and states "fathom asserts a fact. The review kit judges it." Nothing links a test to what it is for, and nothing computes which invariants, incidents, specs and ports have no certifying test.

**Decision.**
1. *A certification is a claim.* `test T, of kind K and strength S, certifies target X` is stored, tiered, swept and served exactly like every other claim: content-addressed, cited, `stale` when the test or a reached symbol moves, `contradicted` when the test is gone or the target does not resolve, `refuted` by a human. Layer `certifications`, role `claims`, compiled deterministically from declarations times joins; no model in the default path.
2. *The vocabulary is the platform standard's.* `#Certifies` and `#Suite.certifies` are an amendment to the test kit's testing standard; the per-test marker `// certifies: <kind> <id> (<strength>)` is comment-grammar fathom reads at ingest. fathom never invents a vocabulary of its own.
3. *fathom asserts liveness, never adequacy.* A certificate's state (`live`, `flaky`, `broken`, `unproven`, `unreachable`) and tier are facts. No threshold, percentage or "adequate" lives in fathom; a review kit requirement with a fathom evidence adapter decides and enforces.
4. *Served through the gate, the review and the list.* `fathom verify` gains `certified_by`; `review_diff` gains a `certifications` dimension; `fathom certify status|gaps|manifest|orphans` are verb-first CLI, no new MCP tool. The edit hook is not a site this round (Q21).
5. *No attested run, no live certificate.* fathom never runs tests; it ingests the test kit's attested envelopes. A reached test is not a passing test; a receipt says `pass: unverified (no run)` until the holder runs it.
6. *The decision port may suggest, never certify.* `certify suggest` asks a strength choice and an asserts noul per unregistered test; proceed-band answers are suggestions in a workspace artifact, never claims (ADR-042's boundary).

**Alternatives rejected.** A coverage percentage as the product (the test kit already declares floors; the review kit judges; covered is not asserted). fathom running tests (non-goal: no dispatch loop). Model-inferred test intent as truth (tier discipline). A hand-maintained test registry (state is computed, P17). A test quality score (the advisor recommends; the gate decides, P11). A new MCP tool ahead of call-log justification (P4). A fathom-local vocabulary (one standard, three consumers).

**Consequences.** Three repositories change in one round: the test kit (schema, ADR amendment), fathom (this layer and its verbs), the review kit (a requirement and an adapter). Every stage carries a kill criterion (plan rows TC-M1..M4). The certifications layer is the second deterministic claim layer after findings; if a third appears the deterministic-layer path is factored (ADR-040's "not a findings database" holds: fathom remains the projection, the test kit the record).

**Revisit when.** TC-M1 fails (the envelope needs a case-to-symbol contract first); TC-M2 fails (declaration is too heavy); a non-Go service ingests envelopes (TC-26 fires); the review kit's requirement never fires deny in a month (TC-M3); or a fourth consumer wants the vocabulary outside the platform standard.

**Amended 2026-09-24 (ADR-044, O114): liveness binds to a commit, and the kill rule counts warn.** Two defects in this record's first round. (1) A certificate read `live` whenever the newest ingested run passed; runs carried no commit and the sweep staled a certificate only when its test FILE moved, so after any refactor every certificate stayed live on a run that predated the change (O114). Decision 1's "stale when the test or a reached symbol moves" and decision 5's "no attested run, no live certificate" now mean: a certificate is `live` only when a passing attested run is bound to a commit (the test kit's envelope `env.commit`, clean tree) and no file the certificate reaches (its test file plus the files of the symbols it reaches) changed between that commit and HEAD. A run without a commit leaves the certificate `unproven` with the reason named; a bound run whose reach changed since makes the claim `stale`. (2) The TC-M3 kill clause ("never fires deny in a month") combined with requirements shipped `enforcement: off` is dead on arrival: an off requirement cannot fire. The clause now reads "never fires at warn in a month on a repository where it is armed at warn", and the testing-certifications requirement is armed at warn on this repository.

## ADR-044: Refactored means conserved — fathom computes what a change must keep, proves it kept it, and catches faked preservation (2026-09-24)

**Status.** Accepted 2026-09-24 (the owner adopted the refactoring assessment in full). Vision: `docs/vision/34-refactored-means-conserved.md`. Design: `docs/design/refactor-conservation.md`. Plan: `docs/plans/refactor-conservation.md`.

**Context.** Agents and codemods now produce refactors cheaply; nothing proves that a large agent-written refactor kept what it had to keep. The field agrees (SWE Refactor Bench: 28 of 520 runs pass its three stages and agents copy the old implementation behind a new name, "Blindness"; RefactorBench: agents 22%, humans 87%; ChangeGuard: a project's own regression tests catch 7.6% of semantics-changing edits). fathom's own data shows the failure that matters: in guards-pilot-8 an agent renamed and inverted the test certifying invariant I28 and another checked off its own plan rows; three of today's pushes failed because line-pinned citations moved; the refactor verbs had two organic calls each in 85,949 while this repo's stanza routed refactors to the lowest-precision tool; and O114 showed certificates survive any code change. fathom already holds most of the facts (typed callers at 1.00 precision and recall on Go, `safe_delete_check`'s proven-zero receipt, certificates, receipts, `review_diff`), but nothing composes them into a statement about conservation, and nothing checks that the proof itself was not tampered with.

**Decision.**
1. *fathom proves; it never writes the change.* Scope's "No transformation or migration engine … Revisit when: never" stands. Agents, codemods, OpenRewrite and ast-grep write; the test kit runs; fathom computes facts and proofs; the review kit judges adequacy and enforces; the decision port orders attention over the residue.
2. *A refactor is a change under a conservation law, computed from a base commit.* What must stay: the capability inventory (language-neutral keys: `api:`, `route:`, `rpc:`, `env:`, `json:`, `cli:` and configured string surfaces such as `tool:`), the certified behaviour on the touched surface, and the governance bound to the moved code. What must change: whatever the refactor retires is provably gone in the forms a compiler does not check (imports, module dependencies, string and config patterns, kept-but-unused symbols). Base-side facts come from the changed files only (`git show base:path`), so cost scales with the change (P19); there is no second full ingest.
3. *Proof integrity comes first and gates everything else.* A certifying, enforcing or surface-pinning test that was deleted, renamed, weakened (fewer assertions), skipped, build-tagged out, or had its golden data or certifies marker changed inside the range is a finding, after rename normalisation so a legitimate rename does not flag. Certificates bind to the commit their run exercised (ADR-043 amendment above).
4. *A declaration made inside the range never excuses a loss.* Any skip, disposition, `retires:`, `surface_change:`, loosened ratchet or deleted plan row added in base..head is reported as self-declared; the loss it would excuse is still listed, and the review kit decides. This generalises O56's "an agent may not grade its own row" from one prior plan version to the whole range.
5. *Report planes, never a grade.* `fathom conserve` and the review's `integrity` and `conservation` dimensions report per-plane findings and which inputs were missing (index not at HEAD, failed typed packages, unbound runs, unsupported language). A plane with a missing input reads `unproven`, never `conserved` (I44). No ordinal rung, no score.
6. *Forced channels, not pulled tools.* Conservation rides the gate (`fathom verify` rows with `gone:`, `retires:`, `certified_by`), `fathom review --since`, `review_diff`, the pre-push hook as a warning, and CI as `--strict`; the stanza routes refactors to `rename_impact` and `safe_delete_check` first.
7. *The review kit judges; the pack is armed.* A `refactoring-conservation` requirement pack with a `fathom-conserve` evidence adapter is armed at warn on this repository from day one. "Complete functional-test coverage" is not the target: every capability in the touched surface keeps a live, unedited, commit-bound certificate, or its loss is declared outside the range. The review kit's typed-judgment lane answers the residue no test covers (satisfied, violated or unknown) and never passes a gate alone.
8. *The decision port gets a narrow, measured role* (ADR-042's boundary): ordering attention over a very large frontier after a deterministic split, and same-concept questions for renames in languages without typed edges, each only after its own A/B and after the port's calibration check (0.9 right nine times in ten on adjudicated cases). It never decides a move, a strength, a scope question or safety, and every site is an explicit egress opt-in because questions carry code off-host.
9. *Claims move with the code.* Citations re-anchor by their anchor text when lines move, so a refactor or a doc edit does not stale a claim whose text is intact.

**Alternatives rejected.** A transformation or campaign engine inside fathom (the Moderne trap, vision 01 §3). An ordinal evidence ladder or safety grade (invites the adequacy judgment I43 forbids). A full re-ingest of the base commit (cost scales with the repo, not the change). Absence proofs for what the compiler already proves (deleted Go symbols). Freezing certifying tests at edit time (legitimate renames must edit them). A model deciding that X moved to Y (would launder a loss). Deleting the `clone` package (the only deterministic Blindness detector). Off-by-default review packs with a deny-based kill rule.

**Consequences.** Three repositories change: the test kit (the envelope records the commit, tree cleanliness and race mode a run exercised), fathom (integrity, inventory, conservation, absence, programs, commit-bound certificates), the review kit (a pack and an adapter). Existing certificates read `unproven` until runs are re-attested with commits; that is the honest state. Each stage carries a kill criterion (plan rows CV-M1..M8).

**Revisit when.** CV-M1 fails (the integrity check misses the i28 and i36 cells); CV-M2 fails (more than 10% of ordinary commits touching certified tests flag after rename normalisation); CV-M4 fails (the Go surface delta disagrees with `apidiff` below 0.95); the refactoring pack never fires at warn in a month; or a second language reaches measured typed edges (the tier caps in decision 5 then move).

**Amended 2026-09-24 (CV-M1/CV-M2/CV-M4/CV-M5 measured): the CV-M4 revisit trigger fires — the Go surface delta is a textual diff, not a type-identity one.** `docs/bench/readings/cv-m4-apidiff-calibration-2026-09-24.md` ran 38 of the requested 50 consecutive release pairs (cobra, cli/cli, prometheus) against `apidiff`: precision 0.615, recall 0.941, both under this decision's 0.95/0.95 bar. Three disagreement classes, not noise: fathom's `api:` signature `detail` is printed source text, so an `interface{}`↔`any` modernization sweep (zero apidiff-visible change) reads as `changed` on every affected signature (the dominant false-positive driver); a struct's printed field list is compared wholesale, so a compatible additive field or a `gofmt` realignment also reads `changed` where apidiff correctly says compatible; and a type-alias introduction (`type X T` → `type X = T`, a real, apidiff-flagged incompatible change touching every signature that names `X`) is invisible to a textual diff, the one measured false negative. Per this trigger's own terms, the fix is a type-identity-aware surface diff for these two classes (`go/types` comparison, or at minimum normalizing `any`/`interface{}` and applying Go's additive-struct-is-compatible rule) before the surface plane's `api:` findings can be trusted at the precision this decision requires; a later, tracked plan row is where that lands. `docs/bench/readings/cv-m5-blindness-replay-2026-09-24.md` (not itself a named revisit trigger here) found a second, independent gap worth carrying alongside this one: `conserve.Resurrected`'s genuine-range false-positive rate on ADR-025's own DuckDB removal (24 spurious findings — two long-lived, independently-written, interface-conformant backend implementations mistaken for a copy) shows the same-file matching pool needs to require the matching head function itself be new-or-changed in the diff, not merely co-located with one. CV-M1 and CV-M2 both measured clean (design's own bar) and need no amendment.
**Amended 2026-09-24 (wave 3, gap-closing): the CV-M4 revisit trigger is resolved — the Go surface delta now agrees with apidiff at the required bar.** `internal/analysis/inventory/apicompat.go` gives every Go `api:` type declaration a `TypeDetail` (struct field set, interface method set, alias-vs-defined kind) built from the same per-file `go/ast` parse `Extract` already does — no `go/types` pass, no second module load, P19 unchanged — and `inventory.Diff` applies apidiff's own compatibility rules over it: an added exported struct field is compatible, only removing or retyping an existing one is not; an added interface method is compatible only when the base interface already carried an unexported method (apidiff's own asymmetric rule); a flip between a defined type and an alias is always a loss. `any`/`interface{}` are canonicalized at render time for every Go item, not only types. `docs/bench/readings/cv-m4-apidiff-full50-2026-09-24.md` re-ran the full 50 consecutive release pairs the bar asks for (23 cobra, 17 cli/cli, 10 prometheus, chosen to include every example pair the failing reading named): **precision 0.960, recall 1.000 — both at or above 0.95.** One residual false positive remains (cobra v1.9.1→v1.10.0: a dependency's own type alias, `pflag.ParseErrorsAllowlist` for `pflag.ParseErrorsWhitelist`, which needs that OTHER package's declaration resolved — out of this fix's stated scope, named rather than chased, and not enough to move the overall bar). The two extra gaps the full run surfaced beyond the three originally named classes — a `var`'s literal initializer promoted to a named constant, and the same `any`/`interface{}` collapse reaching into a func-literal-valued `var`'s parameter types — are fixed the same way and reproduced as fixtures alongside the original three.

**Amended 2026-09-24 (CV-M5 fixed and re-measured, wave 3): the gap this amendment named above is closed.** `conserve.Resurrected`'s head matching pool (`internal/conserve/resurrection.go`) now admits a head function as a resurrection candidate only when it is itself new in the range (absent at base, by name, in its own file) or its body hash changed in the range (present at base under that name with a different hash) — exactly the fix this amendment's own prior paragraph specified. Both migrations replayed clean per design §3.3's bar: DuckDB genuine 0 `body_resurrected` findings (was 24), vector genuine unchanged at 0; a seeded copy in either migration still flags as a loss (`docs/bench/readings/cv-m5-blindness-replay-2026-09-24.md`'s 2026-09-24 update). The replay also surfaced an unrelated gap, filed as O117 (`.fathom/observations.md`, not fixed here): `fathom conserve`'s default plan discovery (the only invocation shape the pre-push gate uses) hands its plan reader absolute paths where repo-relative ones are expected, so `retires:`/`surface_change:` declarations may be silently invisible on the real repository without an explicit `--plan`.

**Amended 2026-09-25 (Q22, the reading set): fathom computes the residue decision 7 hands to the review kit.** Decision 7 said the review kit's typed-judgment lane "answers the residue no test covers" and decision 1 let the decision port "order attention over the residue", but nothing computed the residue: `refactoring.uncovered-behaviour` had no evidence, and Q22 ("what would a reviewer need to be shown to accept a 400-file agent refactor without reading the diff") had no instrument. `fathom conserve` now reports a reading set (design §3.4): every function added or modified in `base..head` in a changed, non-test, non-generated Go file, classed `attested` (a reaching test's latest run passed on a clean tree, bound to a commit after which neither the test's file nor the function's file changed, the O114 rule applied without a declared target), `unattested` (reached, no such run) or `unreached` (no test reaches it over resolved edges). It is counts and lists, never a percentage (I43); it is `unproven` with nothing classed on a stale or partial index (I44); files in languages without typed edges are named `unanalyzed`. It is not a plane: it changes no verdict and no `--strict` exit. The review `conservation` dimension carries it, and the review kit's `fathom-conserve` adapter makes it the evidence for `refactoring.uncovered-behaviour`, which stays advisory. The decision port's role over the list stays CV-51's deferral (a reading set over 100 items and an A/B corpus); a model deciding whether a changed function's behaviour survived is refused under decision 8. **Kill criterion CV-M12:** on two real ranges of this repository with runs attested at each head, the reading set plus unanalyzed files must name fewer files than the range changed, and 20 hand-checked items must each be a genuinely changed function in the right class; else it comes out.

**Amended 2026-09-25 (CV-M13, execution evidence): the reading set prefers execution over static reach.** CV-M13 calibrated static-reach attestation against Go coverage (`docs/bench/readings/cv-m13-reading-set-calibration-2026-09-25.md`). Over one head of this repository, 3.7% of functions static reach called attested never executed, and 31 of 91 it called unreached executed through the standard library, the runtime or package initializers. The test named as voucher was always a hub. And a function that ran could still carry a changed line that never did (`runServeHTTP`'s O119 fix). So `task tests:attest` now writes a Go coverage profile from the same run, bound to the commit by `coverage.meta.json`. When that profile is usable (bound, clean, passing, and the function's and test's files unchanged since its commit; I44), the reading set classes each changed function by its changed blocks: `attested` when every changed block executed, `partial` with the unexecuted line ranges, or `unexecuted`. Without a usable profile it falls back to static reach and says so per item. Counts reconcile through `unanalyzed_functions`. Test cases join by package when a name is shared. The review kit fails `refactoring.uncovered-behaviour` on any item that is not `attested`. No percentage is computed (I43), and the decision port has no role. **Kill criterion CV-M14:** on the CV-M13 ranges with coverage, nothing attested is unexecuted and nothing flagged executed, and the named cases class as predicted. Separately, a `-coverpkg` attest run costing more than twice the plain run makes the profile opt-in.

## ADR-045: The Observatory becomes a console — every panel renders a verb, every number carries its instrument, and fathom returns what the kit lacks (2026-09-25)

**Status.** Accepted 2026-09-25 (owner directive: "come up with the vision of what the UI/UX should be, be very ambitious … execute it to completion, adopting and contributing back to the app-kit"). Vision: `docs/vision/35-observatory-console.md`. Design: `docs/design/observatory-console.md`. Plan: `docs/plans/observatory-console.md`.

**Context.** Seven Observatory pages were each honest alone but showed almost none of what fathom knows. That includes 1,057 plan rows with proof states, 4,025 governed claims, 82 compile runs, 71 certification targets, the reading set, 88,980 logged calls and 41 doctor checks per repo, all of it CLI-only. The pages also contradicted each other: a wiring grade and a realization grade shared one name, "≥114" became "114", ledger rows were counted as sessions, colored zeros stood in for tools with no instrument, and call totals differed by directory because CLI verbs read a directory-relative log. Nothing explained how a rule reaches an edit or what a layer or dialect pack is.

**Decision.**
1. *The Observatory covers three jobs.* Steer the fleet and each project; understand fathom's machinery at work on your own code; operate fathom itself. Pages are grouped Now, Fleet, Proof, Knowledge, Evidence, System and Learn (vision 35 §3).
2. *Every panel renders a verb (P10).* Page projections live in `internal/console` and are shared with the CLI verbs. Each panel names its verb. Each page's JSON must equal the JSON of the verbs it names (`TestConsolePagesRenderTheirVerbs`).
3. *One projection per metric.* A metric shown on several pages is computed once. `TestConsoleMetricsAgreeAcrossPages` fails on any disagreement. Every value carries a truth state (present, zero, absent, stale, partial, error) with reason, source, denominator and time.
4. *The call log is resolved once.* `console.ResolveCallLog` prefers the daemon's configured log. Metrics verbs and pages both use it.
5. *Read-mostly, local only.* Wiring preview/apply/undo stays the only mutation, behind `requireLocalMutation`. Everything else shows the command that fixes a problem. Law 13 is unchanged.
6. *Live freshness is admitted.* It supersedes vision 17 §5's "not now" for live updates only: the fleet model is 297 KB and takes 2 s cold, and a meta-refresh would re-render it all. `/events` streams names and IDs over SSE, and panels show "updated" without moving content.
7. *App-kit fully, and just in time.* Fathom adopts the current mirror's shipped packages. It builds what the kit lacks — palette, layered graph, heatmap truth states, code excerpt, unified diff, live freshness, page heading, catalog entries — as the originating consumer under the kit's contribution loop (ADR-0066). Each stays experimental until a second consumer adopts it. Domain views (proof ledger, strata, serving explainer, dialect matrix, attention queue) stay fathom's.
8. *The decision port gets one hedged job.* It may suggest a view for a free-text palette query at the existing route site. The site is off by default and needs an egress opt-in, and it never answers or ranks. Kill: under one in three suggestions followed over 30 days.

**Alternatives rejected.**
- A client-side SPA or chart library: it adds a Node toolchain and a second state model, and violates P10.
- A separate console binary: it would duplicate the daemon's stores.
- Chat over the index: a standing non-goal.
- Auto-refreshing pages: they move content under the reader.
- Hand-rolled look-alikes of kit components: doctrine rule 1.

**Consequences.**
- `internal/console` becomes the projection layer.
- `cmd/fathom/console_*.go` hold the pages, and `cmd/fathom/ui/input.css` scans them by glob.
- Old `/observatory*` routes redirect. Their JSON (observatoryModel v1) is unchanged.
- `obligations` gains an additive `--explain`, and `intent audit` gains `--read-only`.
- App-kit gains experimental capabilities carrying fathom contribution records.

**Note (2026-12-23).** App-kit retired its contribution loop and contribution records. Decision 7 now means: build what
the kit lacks and say so (`docs/app-kit.md`). The rest stands.

**Revisit when.**
- UX-M1 fails: an operator task needs more than three clicks from Now, or a page answer differs from its verb.
- UX-M4 finds pages nobody opened in 30 days of a real consumer population.
- A render budget is missed by the SVG renderers (then OC-61's trigger fires).

## ADR-046: The assess lanes — typed judgments of on-disk work through the decision port, spend kept out of every unit (2026-09-25)

**Status.** Accepted 2026-09-25. The shape (two lanes, never transcripts, explicitly invoked, priced, isolated from the benchmark) was owner-authorized on 2026-08-14 (`docs/design/continuity-threads.md` §4.1, `docs/design/intervention-outcomes.md` §1). This record settles what those documents left undesigned. Design: `docs/design/assess-lanes.md`. Rows: DO-3, IR-3, IR-4, IR-5 in `docs/plans/ambient-fathom.md`.

**Context.** `docs/intent/scope.md` G4 listed DO-3 and IR-3/4/5 as the undesigned LLM assess lanes. The mechanical lanes already existed: DO-1's derived outcome and IR-2's `fathom retro`. What was missing was the priced lane for the rows mechanics cannot decide, a meter that keeps judging spend out of the A/B and the continuity bet, and a sanitized route for the retro corpus into the research flywheel.

**Decision.**
1. *Every judgment is a typed decision-port question.* Binary properties are noul and levels or outcomes are choice. Nothing is a score, because the port's score answer carries no spread and would always band as proceed. No free-form judge exists, and no transcript is read (DF-4 stands).
2. *The only egress is the decision port* (`[decide] provider`, the new `assess` site). I14 is amended to name the two CLI verbs that open the port (`certify suggest`, `assess`), still never a hook. The `llm` provider is the existing llm profile machinery.
3. *Consent is a capability, `assess`, default off and fail-closed.* A malformed capabilities file refuses the run, the opposite of the safety capabilities, because an unreadable file is never consent to spend. A live run needs, in order: the capability, a pre-flight token cap, a provider, and the site. `--dry-run` needs none of them and spends nothing.
4. *Spend isolation is pre-registered as `IR-4@2026-09-25`, before any assess run.* Assess spend is metered on its own ledger (`~/.fathom/assess-ledger.jsonl`) and priced through the compile meter's table. The judge process inherits `FATHOM_CHANNELS=off` and `FATHOM_SPEND_LABEL`. A session-ledger row carrying a spend label is never an arm unit, a thread-bet unit, or an admissible flywheel arm row; each exclusion is counted and named. Invariant I46.
5. *Verdicts are banded and uncalibrated until measured.* Proceed is the verdict, confirm is leaning, unsure is undecided. The label lifts per question-set digest only after proceed-band agreement reaches at least 9 in 10 on at least 10 adjudicated units (ADR-044 decision 8's bar). Until then verdicts stay local and feed no figure.
6. *The retro corpus reaches the flywheel only through the bundle*, behind `--include-retros`, as a counts-only group over closed labels. This is additive to the closed CUE allowlist, and absent means not read.

**Alternatives rejected.**
- *A free-form LLM judge with a rationale.* It is unbandable, uncalibratable and needs a parser, and prose invites quoting as evidence (law 14). A rationale field is reconsidered only if adjudicators find more than half of proceed-band verdicts unusable without one.
- *A new egress beside the port* (an `--profile` client in the verb). It widens I14 for no capability the port lacks.
- *Metering assess inside `compile_runs`.* It puts a non-compile row into the store's compile ledger (a sensitive surface). The assess ledger reuses the meter's pricing and aggregation instead.
- *Adopting `qa-harness` now* (ADR-023's trigger). There is no corpus or baseline until the adjudicated sample exists.

**Consequences.**
- One new pure package, `internal/assess`, plus a `fathom assess` verb with a `spend` subverb.
- One capability, one `[decide]` site, and one additive session-ledger field (`spend_label`).
- One additive research-bundle group (`retros`).
- `buildRetroModel` is shared by `retro` and the intervention lane.
- ADR-023's "Revisit when" fires (an LLM-judged evaluation lane now exists). Disposed 2026-09-25 by the owner: it stays bespoke, and `qa-harness` adoption is evaluated at M-A1 (recorded on ADR-023).

**Revisit when.**
- A question set's proceed band fails M-A1 at every threshold: remove the question.
- `llm` and `typesafe` agree on less than 80% of proceed verdicts for the same units (M-A2): the question is provider-specific.
- The adjudicated sample exists (M-A1): ADR-023's `qa-harness` adoption point.
- IR-3's "guidance as served now" measurably differs from what was served at firing time: record the served set at IR-1.

**Amended 2026-09-27 (ADR-053, the surface reckoning).** Status becomes *Accepted —
frozen 2026-09-27*: both `fathom research` (decision 6, the retro corpus's only route)
and `fathom assess` leave `fathom help`, the `assess` capability stays default off, and
neither lane takes new rows until an owner pull supersedes this record.

## ADR-047: The responsible tenant — fathom declares a footprint budget measured by the OS, enforces it itself, and no request costs more than its answer (2026-09-26)

**Status.** Accepted 2026-09-26. Owner directive of 2026-09-26, after the incident recorded as INC-23: "put measures into place to keep fathom from being a problematic tenant again. put a lot of design effort and implement completely to make it much more responsible and safe." Vision: `docs/vision/36-responsible-tenant.md`. Design: `docs/design/responsible-tenant.md`. Plan: `docs/plans/responsible-tenant.md` (RT-1..). Invariants I47–I53; principle P23.

**Context.** On 2026-09-26 the launchd daemon reached about 29 GB resident on a 32 GB machine, filled 21 GB of swap and made macOS jetsam a dozen neighbouring processes; the operator force-quit it five times in 17 minutes and launchd relaunched it into the same storm each time. The heap profiles attribute it to request paths doing work proportional to repository or fleet size: in one 62-minute window request paths allocated 730.7 GB (obligations' two whole-tree reads per edit 468.6 GB, `ServiceSummaries` loading every symbol row of every service 133.8 GB, `fleetCallers` 31.1 GB), multiplied by concurrency (49 concurrent `list_services` at 05:24:08Z), by abandoned work (every RPC runs under `context.Background()`; calls ran 19 minutes after their 2-second hook clients left) and by inline re-ingest (a read that sees drift re-ingests the whole service, app-kit peaking at 5.6 GiB). The only bound was `runtime/debug.SetMemoryLimit(3 GiB)`, a GC hint the Go runtime documents as soft. The audit found 82 hazards across request paths, background work, process hygiene and observability; the 4200482a hotfix fixed one call site. The earlier O108 incident (2026-09-22) was closed as "mitigated-and-bounded" on a reading of `HeapSys`, a field that never falls.

**Decision.**
1. *A declared budget, measured on the OS quantity.* The managed daemon's budget is `phys_footprint` (Linux: RSS + swap), default `clamp(RAM/8, 1 GiB, 4 GiB)` — 4 GiB on the 32 GB reference machine — set only at user scope (`[tenancy]` in `~/.fathom/config.toml`; a repository's `.fathom/config.toml` cannot raise a machine's ceiling). `HeapSys` is never read as a footprint again; the soft memory limit stays, re-derived as a GC hint at the budget.
2. *A ladder the daemon enforces on itself,* sampled every 2 s from `phys_footprint`, `runtime/metrics`, host memory pressure, swap and volume free space: **shed** at 0.75 × budget or host pressure warn (drop caches, pause background work, serve stale with disclosure); **refuse** at 1.0 × budget or pressure critical (heavy classes answer a named 503, diagnostics captured); **exit** at `min(2 × budget, RAM/4)` for two samples (write the reason, exit 70). Hysteresis: 60 s below 0.6 × the rung to step down.
3. *Admission control by cost class.* Every tool, in-process console call, batch sub-call and console job is admitted by a cost class (`point`, `index`, `tree`, `fleet`, `ingest`) with slots and per-call byte ceilings scaled from the budget so the admitted envelope is ≈ 0.5 × budget; the wait depends on origin (a hook never waits for heavy work). Overload is HTTP 503 + `Retry-After` + JSON-RPC `-32050` naming the reason; a budget exhausted mid-work returns a partial result that names its lower bound (I38). Registration without a cost class fails at init.
4. *Read work dies with its caller.* Read tools run under `r.Context()` with a class deadline and the client's `X-Fathom-Deadline`; only ingest and single-flighted memo builds run detached, and a flight is cancelled when its last waiter leaves unless it is past half its expected cost. `serve-http` uses an `http.Server` with header, idle and per-route write timeouts.
5. *No request path is proportional to repository size (P19 made structural).* Query-side code cannot name a whole-tree read: `Sources` leaves `mcp.QueryInterface`; request code reads through `internal/corpus` (stat-capped single files, budgeted streaming scans). What a request needs about "the whole repository" is derived at ingest and stored per watermark (file stats, service summary, reverse call index, routes, imports). Discovery honours `.gitignore` in git worktrees and never reads a file over 2 MiB. A tenancy lint with an only-falling allowlist, per-tool allocation tests at 1× and 10× fleet scale, and cold-stampede tests keep it true.
6. *Ingest leaves the request path.* One refresh queue: one ingest per service (single-flight plus a dirty bit), one heavy slot machine-wide, demand-ordered, staggered after a start; reads answer from the current index with `index_stale` (I4/I7). Ingest streams through a 64 MiB in-flight byte window, reads only files whose stat changed, runs the typed and CUE passes only when a `.go`/`go.mod`/`go.sum`/`go.work` (`.cue`) file changed, and advances the watermark only at commit.
7. *One cache registry.* Every derived in-memory structure is a `memo` group: single-flighted with context-aware waits, byte-accounted under one budget (0.25 × budget), evicted on a new watermark, dropped on shed and after 30 minutes idle. I21's count bound becomes a byte bound.
8. *launchd posture and a breaker.* Plist schema 2: `KeepAlive {SuccessfulExit: false}`, `ThrottleInterval 60`, `ProcessType Background`, `LowPriorityIO`, `LowPriorityBackgroundIO`, `Nice 5`, `ExitTimeOut 20`, `--managed`. Exit 0 means "stay down"; self-restart adoption exits 75. A lifecycle ledger records every start and exit (an unclean predecessor is named at the next start); 3 counted exits in 30 minutes start in safe mode (no auto-refresh, no heavy classes), 5 in 60 minutes (or a safe-mode over-budget exit) writes `disabled.json` and exits 0. `fathom daemon install --reconcile` migrates existing plists, keeping the operator's label, paths and environment; doctor names drift.
9. *An operator kill switch that needs nothing working.* `fathom daemon stop|start|pause|resume`; `~/.fathom/daemon/disabled.json` is read before config, store or bind and makes the daemon exit 0 in under 50 ms; hooks `stat` it and stay silent.
10. *Scratch daemons cannot outlive their parent.* A daemon not started with `--managed` exits on parent death, after 20 idle minutes, after 8 hours, or when its executable or store is unlinked; it runs no auto-refresh, feeders or self-restart watcher, and refuses the managed daemon's store and call log. `fathom daemon ps|reap` is the census. Tests reach no operator daemon: a shared `TestMain`, a `testing.Testing()` URL backstop, and a 409 from the managed daemon to `test=1` callers.
11. *Hooks carry one deadline and share a breaker.* One monotonic deadline per hook process (the harness `TimeoutSec` minus max(1 s, 20%)), never a retry after a timeout, and a breaker file per daemon URL with a single half-open prober.
12. *Visible where the operator already looks, even when the daemon is down.* A persisted 24-hour resource ring and lifecycle ledger; the `fathom resources` verb; doctor rows judging `phys_footprint` from the ring (never SKIP into silence); a primer attention line only when not normal; a Tenancy panel on Operate (ADR-045: it renders the verb); `/statusz` and `/metrics` families; automatic heap, goroutine and flight-recorder capture on thresholds; pprof and `/debug/inflight` on a private unix socket; every TCP route requires a loopback Host.
13. *Disk has retention.* `fathom gc` (dry-run by default) rotates and gzips the call log and ledgers (evidence is archived, never deleted), ages out caches, stamps and dead daemon records, and reports bench artifacts; the WAL is capped by `journal_size_limit`.

**Alternatives rejected.**
- *Tune the soft limit instead of a budget.* The Go GC guide documents the limit as soft and advises against it where the environment is not controlled; the incident exceeded it by 10×.
- *Rely on the OS to cap the daemon* (`HardResourceLimits.ResidentSetSize`). launchd documents it as advisory on macOS; systemd's `MemoryHigh`/`MemoryMax` are mapped for Linux adopters, not relied on here.
- *Byte-weighted admission reservations from an EWMA of past calls* (proposal A). Per-call byte ceilings times slots already bound the admitted envelope deterministically; reservations add an estimator with no counterfactual. Reconsidered if RT-M3 shows the envelope exceeded with slots alone.
- *Cap the SQLite read pool.* ADR-020's uncapped pool stays; concurrency is admitted upstream and `PRAGMA soft_heap_limit` bounds SQLite's own memory. ADR-020's premise ("capping the pool would throttle concurrent readers") is refined, not reversed.
- *Idle-exit the managed daemon with socket activation.* A cold start is the stampede that caused the incident; idle *shrink* instead. Reconsidered once RT-M5 shows a relaunch under load stays inside the budget.
- *Only a watchdog* (the seatbelt without the brakes) or *only root-cause fixes* (brakes without a seatbelt). The first would exit monthly and hide the cause; the second leaves the next regression unbounded.
- *The decision port anywhere in admission, shedding, exit, eviction, refresh gating or hooks.* These must be deterministic, local and sub-millisecond (P2, P11, P18); I14 forbids the port in hook processes. The port is itself admitted and is closed at refuse and in safe mode.

**Consequences.**
- New packages: `internal/tenancy` (budget, sampler, ladder, gate, breaker, ring, lifecycle, kill switch), `internal/memo`, `internal/corpus`, `internal/refresh`, `internal/hookguard`, `internal/testisolate`, `internal/lint/tenancy`. `internal/resultcache` is retired. `golang.org/x/sync` becomes a direct dependency (already in the module graph).
- Breaking (each under `### Breaking` with a migration note in `docs/upgrades/`): self-restart exits 75; plist schema 2; `references` defaults to the caller's own service (`services: ["*"]` opts into the fleet); discovery honours `.gitignore` (`[connector] include` re-includes); unmanaged `serve-http` defaults; pprof moves to the unix socket; test callers get 409; JSON-RPC `-32050` and the 503 envelope join the compatibility surface.
- ADR-017 amended: a service whose stored watermark is a git SHA never takes the content-manifest path; a git failure is "freshness unknown", disclosed. Genuine non-git corpora use a capped stat manifest.
- I21 amended by I51 (byte bound, one budget). `docs/design/observability-surfaces.md` §7's "no alerting" is not breached: self-protection and its disclosure (a primer line, one rate-limited local notification on a breaker stop) are not alerting; nothing pages and nothing leaves the host.
- Corrected in the build waves, not left standing: O108's "mitigated-and-bounded", O112's "eliminated at the mechanism level", `CHANGELOG.md`'s "bounded at the peaks", `docs/guides/fleet-index.md`'s `heap_sys` advice, `memorylimit.go`'s comment and `docs/configuration.md`'s `memory_limit` paragraph.

**Revisit when.**
- The exit rung fires more than once a month on legitimate work after the request-path and streaming waves land (RT-M1): raise `auto` to RAM/6 or retract the exit rung to refuse-only.
- More than 5% of hook calls are refused outside shed/refuse windows (RT-M2): the slots are too tight.
- `ProcessType Background` raises post-edit hook p99 by more than 25% (RT-M6): revert to `Standard` with niced children.
- The GC CPU fraction exceeds 25% for 5 minutes below the refuse mark (RT-M7): move the GC hint to the exit mark.
- A non-macOS adopter needs the systemd mapping, or budget `auto` refuses a registered corpus's legitimate ingest after streaming ingest ships.

**Amended 2026-09-26 (design review, same day).** A review of the vision, design and plan found that the first rollout would not have stopped the next incident on its first deploy, and that several mechanisms would misfire on a healthy machine. The decisions above stand except as follows; the vision's §10 and the design carry the detail.
- *Decision 2 (the ladder).* The swap-used fraction is no longer a trigger (macOS grows swap files on demand; this machine read 80% used at pressure level 1): host triggers are pressure level, swap growth over 2 GiB in 5 minutes while fathom is past the shed mark, and swap-volume free space. An `Unknown` pressure or swap reading is disclosed and never a trigger; an unknown footprint disables the ladder, disclosed. The children's footprint (`go list`, git, rg) counts toward shed and refuse. Every byte producer reads the ladder's level before each file or 1,000 rows and halts (tree, fleet and ingest at refuse; all at the exit mark), because 2 s sampling cannot bound an I/O-bound stampede. Refuse cancels every in-flight tree and fleet request, youngest first. A sample more than 3× late counts as a second over-mark sample; the sampler does not allocate. At the exit mark an in-flight ingest is halted first and its service quarantined (never re-queued until an explicit `ingest`); the daemon exits 70 only if the next sample is still over, and without a drain. Shed trims the caches to half their budget with one rebuild flight; only refuse drops them. The GC hint defaults to the exit mark, not the budget.
- *Decision 3 (admission).* A tool's class reflects its current measured cost and moves down only in the commit that rewrites it, with its cost assertion. The ≈ 0.5 × budget envelope holds only from wave C; in waves A–B the cause fixes, the ladder and the producer governor bound memory. Admission defaults to `observe` until RT-M0 reads on the post-wave-C binary.
- *Decision 4 (cancellation).* Before read work follows `r.Context()`, `ensure()`'s inline ingest runs detached under one process-wide ingest ticket, records `seen` only after success, and is skipped at shed and above, in safe mode, during warm-up and for a quarantined service; the watermark advances only at the final commit (moved from wave D to wave B).
- *Decision 5 (request cost).* Wave A lands schema-free forms of the obligations, `list_services`, "is X indexed" and connector fixes, plus two process-wide `Sources` slots that hooks never wait for; the schema-backed forms replace them in wave C. `.gitignore` discovery keeps the built-in `skipDir` exclusions and flips its default only after a fleet-wide dry-run shows no service losing more than 1% of observations outside ignored directories. The new derived tables are backfilled by SQL, not by a fleet re-ingest. `references` without `services` and without a resolvable caller identity (agents over HTTP send none) is a named `-32602` listing the choices. The lint keeps only syntactic rules.
- *Decision 8 (lifecycle).* SIGTERM writes its exit row first, drains within 12 s in total and exits 0 (stays down). `task deploy` writes a deploy-intent row so its kickstart is never counted by the breaker, and fails when the signing identity is missing. Under an installed schema-1 plist, `stop` and the breaker say launchd will relaunch and print the `bootout` line. `disabled.json` and `paused.json` govern only the managed daemon. `serve-http --lifecycle-id` lets the stress harness exercise the breaker.
- *Decision 12 (visibility).* The diagnostics unix socket is deferred (pprof stays behind the loopback Host check, capped, one profile at a time) until the stress harness shows `/metrics` unreachable under load. Disk writes gain a declared budget (≤ 2 GiB/day outside explicit ingest), disclosed.
- *Scope.* Linux gets an RSS reader and `Unknown` for the rest; PSI, cgroup budgets and a systemd unit wait for a Linux adopter (the systemd mapping stays documentation).
- *Alternative weighed and deferred: ingest in a child worker process.* It would return ingest memory to the OS on exit (removing the O108 retention class), could be niced and budgeted separately, and killed without killing the daemon; SQLite's single writer is unchanged if the worker holds the daemon's ingest slot. Cost: a process per ingest and a second store opener. Streaming ingest and the producer governor bound the peak first; the measurement that settles it is RT-M4's ingest peak and the daemon's footprint 10 minutes after an ingest (trigger: above 1.25× its pre-ingest footprint, plan RT-D6).
- *The decision port.* Unchanged: excluded from every amended mechanism; the reviewers found its weighing sound.
- *Revisit when (added).* The daemon spends more than 2% of a week in shed or above, or enters a host-triggered rung at normal pressure (RT-M13); the typed pass does not fit a RAM class's exit mark (RT-M10); a service is quarantined twice in a month for a legitimate ingest; `/metrics` is unreachable under load (RT-D7).

**Amended 2026-10-19 (the added Revisit fired).** From 2026-10-12 to 2026-10-18 the daemon spent 30% of the week in shed, almost all of it entered at pressure `warn` while fathom held about 70 MB to 3.4 GB under its 3 GiB shed mark, and each shed trim evicted the call graph the next graph-backed call rebuilt for about 8 s (O1014; `docs/bench/readings/tenancy/rt-m1-2026-10-19.md`). *Decision 2 (the ladder)* gains a precondition: pressure at `warn` sheds only while fathom's footprint + children is at or above `[tenancy.host] allowance` × budget (default 0.45; 0 restores the rule above), as swap growth already requires the shed mark; `critical` and the swap-volume floor are unchanged. *Decision 4 (cancellation)* gains its request-path half: a cache build whose caller's deadline is shorter than the last measured build is not started, and the caller gets a named partial, not a refusal, so I49 is unchanged. The unmanaged default budget is raised only after RT-M1 reads PASS (RT-193). **Decision models.** None applies: each rule is integer arithmetic on the sampler tick or the request path, the fallback is the rule, the opt-outs are `allowance = 0` and `FATHOM_TENANCY_BUDGET`, and RT-M13 and RT-M14 measure it.

**Amended 2026-10-26 (the plan's pre-registered floor trigger fired).** RT-M1 read FAIL a second time on the swap-volume floor (`docs/bench/readings/tenancy/rt-m1-2026-10-26.md`: 769 of 835 host-starved minutes entered on the floor, 9 of its 39 entries at normal pressure). *Decision 2 (the ladder)*: the floor refuses only while host pressure is at or above `[tenancy.host] floor_on_pressure` (default `warn`; `normal` restores the rule above), and its minutes still count on the host-starved bar. The change restarts RT-M1's window at the next 00:00Z after it deploys. It is not expected to make the availability bar pass: 30 of the 39 floor entries were already at `warn`. **Decision models.** None applies: a comparison on the sampler tick; the opt-out is `floor_on_pressure = "normal"`; RT-M1 and RT-M13 measure it.

## ADR-048: Language breadth and depth — four measured support levels, dialects as data on two engines, embedded compressed grammars with pinned packs, no language above its reading (2026-09-27)

**Status.** Accepted 2026-09-27. Owner directive of 2026-09-27: "our language support is mostly Go. I want to be very competitive: AST symbols and dialect packs for the tooling that exists out there … Keep pressing until we have excellent language and tooling support — efficient tokenomics, background tasks with appropriately sized models, most common first, until we have a very respectable number." Vision: `docs/vision/37-language-breadth.md`. Design and worker recipe: `docs/design/language-breadth.md`. Plan: `docs/plans/language-breadth.md` (LB-…); queue: `docs/plans/language-breadth.queue.json`. Promotes futures F1; answers Q6; un-defers XT-6, XT-6b, XT-7. Invariants I54, I55.

**Context.** Fathom extracts 17 languages and about 16 tool formats, but only Go and CUE carry native types and only five languages run on the generic tags-query engine (ADR-021 §4); nine run on hand-written Go walkers over CGO tree-sitter and three on regular expressions. The tags engine never fills `EndLine` or `Signature`. No symbol extractor has ever been measured against an independent oracle (the calibration harness compares to a grep proxy), and typed edges beyond Go and CUE are measured for TypeScript and Python only. The field advertises 40 to 370 languages, none of them with a published recall. The owner wants breadth and depth, most common first, executed by a long-running loop of cheaper workers.

**Decision.**
1. *Four support levels with thresholds and an oracle rule.* L1 symbols (kind, range, qualified name, package, signature), L2 syntax call edges, L3 imports and file-resolved edges, L4 typed edges (native or SCIP import). Excellent L1 is recall and precision ≥ 0.95 on the kind intersection with kind agreement ≥ 0.95, range agreement ≥ 0.90 and signature coverage ≥ 0.90; L2 excellent is call recall and precision ≥ 0.90; L3 excellent is import resolution ≥ 0.95 and file-edge precision ≥ 0.95 with recall ≥ 0.50; L4 excellent is definition mapping and typed recall ≥ 0.95; "good" thresholds sit below each (design §1.2). Tool formats use L1–L3 with exactness thresholds (≥ 0.98 for entities) and never claim L4. Oracles are tiered: A semantic (SCIP, native type checker, the tool's own evaluation), B independent syntactic (universal-ctags as a subprocess), C independent query over the same grammar, D grep proxy or author-labelled sample. Excellent needs A or B; C caps at good; D proves only "tolerated". Every level also requires faults ≤ 0.1% of files (each named), ≥ 1 MB/s/core, no file over 2 s, and module memory inside RT-107's cap.
2. *A level is a reading, not a registration.* The harness (`indexbench lang-oracle`) writes `docs/bench/readings/lang/<id>.json` with `level_met` computed from metrics and tiers; the tracker is generated from manifests, readings and the queue, and a test refuses a tracker level above the reading (I54).
3. *Two engines; dialects are data.* Syntax languages run on the one tags-query engine, grown with host-side predicates (`#eq?`, `#match?`, `#any-of?` and negations), ranges, `@body`-cut signatures, `@name`-captured references, package captures, one-level injections and generalized import captures, so upstream `tags.scm` and aider queries are usable nearly verbatim. Structured tool formats (YAML/JSON/TOML/XML) run on one document-path engine with declarative selectors, generalized from the six bespoke config extractors (P20). A dialect is a directory — manifest, queries or selectors, provenance, fixtures, goldens — and adding one needs no Go. Per-language Go is limited to a closed set of L3 module-resolution strategies (adding one is a foundation change) and the native typed passes.
4. *Heuristics retire on measured parity.* Each CGO walker and regex extractor has a port item; the dialect replaces the incumbent when every L1 metric is at least the incumbent's on the same oracle and subjects, keeping the incumbent's `SourceKind` strings, with an `ExtractorEpoch` bump. When the last walker goes, the CGO tree-sitter modules leave `go.mod` (F1 promoted; its Promote-when is this protocol).
5. *Grammar distribution: embedded, compressed, lazy; pinned packs for the long tail.* Every blob is built from pinned upstream source by the existing monolithic wasm32-wasi recipe, recorded in `grammars.lock.json` (repo, tag, commit, tarball sha256, blob sha256, sizes, SPDX), committed deflate-compressed (measured 4.9× smaller) and embedded, decompressed and compiled only on first use, with wazero's compilation cache on disk at user scope. Embedded compressed grammars are capped at 40 MiB; beyond it the least-demanded dialects ship as dialect packs — the same directory plus its blob — installed at user scope from a file or directory and loaded only when their sha256 is pinned by the binary's lock or listed in the user-scope trust list. A repository's config can neither install nor trust a pack. The daemon never fetches; a fetch verb waits for a public release host (F2).
6. *Licence and provenance rule.* Grammars, queries and fixtures only from MIT, Apache-2.0, BSD-2/3-Clause, ISC, Unlicense, CC0-1.0, Zlib or 0BSD sources (MPL-2.0 for unmodified files only); GPL-family, SSPL, EUPL, PolyForm, BUSL, FSL, Commons Clause and unlicensed sources are refused. Every borrowed file names its source, commit and licence; a test refuses a blob or query the lock does not describe (I55). GPL tools are used only as separate processes on the measurement path, never linked, vendored or shipped. GitNexus (PolyForm Noncommercial) is not read for code or queries.
7. *The tenancy guard.* Grammars load lazily; at most six parser modules live process-wide (LRU, idle-closed after two minutes); compiled grammar code is charged to the memo registry's byte budget (I51) and evicted at shed; RT-107's 64 MiB module cap, the 2 MiB file cap, the binary sniff and a new minified/generated sniff apply to every dialect; no dialect may raise the daemon's footprint budget, proven by a polyglot fixture test and an operator reading.
8. *One interleaved queue, most common first.* Languages and tool formats share one queue ordered by demand (survey usage × fleet census × cross-repo value ÷ expected cost), in waves that mix upgrades, new languages and tool formats. The queue and the plan rows are facts fathom serves; the loop that consumes them belongs to the harness (vision 24). Foundation rows and triage run on Opus, queue items on Sonnet with the recipe as their whole brief, re-measurement and tracker regeneration on Haiku.
9. *The decision port has no role in extraction.* Extraction must be deterministic (P2); ambiguous extensions resolve by deterministic content sniff with the ambiguous count disclosed. The port stays out of classification, extraction, measurement and the tracker.

**Alternatives rejected.**
- *Per-language Go extractors for new languages* (the CGO walkers' shape). Each costs code a cheap worker cannot write safely and a reviewer must read; query files are data, reviewable against a grammar and borrowable under permissive licences.
- *Downloadable grammars as the default.* Breaks offline and air-gapped use, adds a supply-chain step to every adopter, and saves only binary bytes: embedded compressed blobs are clean file-backed pages that cost no resident memory until a language is used. Kept as the overflow and private-dialect path.
- *Emscripten side-module grammars (npm tree-sitter-wasms, @vscode/tree-sitter-wasm).* ADR-021 §4 measured why: a dynamic linker and a JS-shaped callback shim to reimplement in Go. The monolithic build stays the only shape; prebuilt packages are provenance references, not inputs.
- *Language servers in the daemon (Serena's shape) or per-language type checkers.* Scope's "no IDE language services" non-goal and ADR-041's rejection of per-language typed passes stand; SCIP import is the typed path.
- *Counting grammars.* A bundled grammar without a reading is "tolerated", printed as such (law 3).
- *A general cross-file resolution engine (stack-graphs).* Archived upstream in 2025; a closed set of measured strategies reaches L3 for the languages that carry most code.
- *The decision port for ambiguous classification.* Non-deterministic by construction (decision 9).

**Consequences.**
- New: `internal/extractor/dialects/<id>/` (embedded), `internal/langbench` (reading schema, level computation, queue loader), `indexbench lang-oracle|lang-probe|lang-parity|lang-tracker`, `grammars.lock.json`, `schema/dialect/`, `calibration/corpus.d/`, `docs/bench/readings/lang/`, `fathom dialect list|install|verify`, the `[dialects]` user-scope block.
- Changed: `TSExtractor`'s registry comes from manifests (the five tags languages migrate with zero output diff); classification consults manifests; the unsupported-language table is generated from the queue; `docs/languages.md` becomes generated; `build.sh` builds one blob from the lock; blobs are committed as `.wasm.gz`.
- Removed at the end: the nine CGO walkers, the three regex extractors, the CGO tree-sitter modules in `go.mod`.
- ADR-024's dialect row is refined: a dialect is still fathom-authored and trusted by goldens and calibration, still not a pack in the taxonomy's sense; its representation becomes data and a pinned dialect pack may be installed at user scope.
- ADR-013 gains a closing condition (LB-F19).
- The compatibility surface grows by the reading JSON shape (`docs/bench/readings/lang/*.json`), the manifest schema and the `[dialects]` config block.

**Revisit when.**
- Embedded compressed grammars reach the 40 MiB cap (LB-M4): decide the pack host (F2) or raise the cap with a measured binary-size cost.
- A dialect's corpus run pushes the operator daemon's `phys_footprint` up by more than 64 MiB after a polyglot ingest (LB-M3), or the six-module pool measurably serializes ingest (> 1.5× wall time on the polyglot corpus).
- Three or more queue items end `deferred` on the same missing L3 strategy or oracle: the strategy set or the oracle rule is wrong.
- A fourth L3 strategy would be a parameterized copy of an existing one: consider a resolution DSL.
- Universal-ctags changes licence or JSON output, or the SCIP governance transition (announced 2026-03) retires a producer the tracker depends on.
- A language without a maintained SCIP producer becomes a primary fleet target (ADR-041's trigger, restated): its per-file resolver graduates to a typed pass.

**Amended 2026-09-27 (ADR-054, the support matrix).** Decision 5's "pinned packs for the
long tail" moves from planned to deferred: dialect packs wait for embedded compressed
grammars to near the 40 MiB cap, and the Support page's dialects view showing the running
total against the cap is the trigger.

**Amended 2026-09-28 (owner decisions, round 2; design §1.5).** D1: decision 1's
"≥ 1 MB/s/core" is judged on CPU time — bytes per CPU-second of the extraction process —
not wall clock, so contention from other workers never fails a reading.
D6: a queue item depending on another queue item is eligible once the parent has a
committed reading at L1 or better, not only once the parent's row is checked.
D2: where universal-ctags is demonstrably deficient for a language, the dialect is measured
against a stronger oracle (scip-typescript, scip-java or a JavaParser dump, scip-dotnet or a
Roslyn dump; SQL on the families its grammar supports); node, a JVM and .NET are bench
instruments only. D5: every language dialect gets an L2 calls oracle — SCIP references
(tier A) or the grammar's upstream `tags.scm` references in an independent runtime (tier C).
D3: a reading may carry an adjudicated set of dialect-only definitions the oracle is verified
to miss, each admitted by a deterministic file:line, name and scope check (never a model's
judgment), listed, and left out of `sym_precision`'s denominator. Only a real module-scope
definition the oracle failed to report qualifies (column 0, no emitted definition enclosing
it); a local, callback helper or object-literal key the oracle deliberately excludes never does.
D7: C#'s unaliased `using X;` is a wildcard import resolved through the namespace's declaring
files, and a dotted call through a wildcard-imported type resolves to its member.

**Amended 2026-09-28 (owner decision D4, LB-F30).** The "three items deferred on the same
missing L3 oracle" trigger fired (github-actions, package-json and dockerfile all waited on
tool-format xref scoring). Answer: the doc engine's cross-file references now reach the
store as file-tier `doc-xref` edges and are scored as `xref_precision`/`xref_recall`
against a tool oracle's `cross_references`; the doc-engine strategy set gains `repo-root`
(GitHub Actions' root-relative `uses:`) and `label-selector` (Kubernetes Service to
workload, a bounded join over declared labels). `repo-root` is `repo-path` with a different
base directory — the "parameterized copy" trigger is watched, not yet fired. A Dockerfile
local-image strategy is designed and deferred (plan row LB-X-docker-image-ref): its
evidence lives in three other formats.

**Amended 2026-09-29 (owner decision, D5 extension; LB-F46, LB-F52, LB-F50, LB-F51).** A
third-party definitions query is accepted as a tier-C L1 oracle when (a) it is not the source
the dialect was drafted from; (b) the tier-C grade cap applies; (c) it is fetched at measurement
time by pinned revision and never vendored into the repository; and (d) its licence is recorded
in the reading. A licence declared consistently across a grammar's package manifests counts when
there is no LICENSE file. AGPL grammars are refused. The instrument: `lang-oracle -tags-query
<scm> -tags-query-rev <40-hex> -tags-query-source "<owner/repo> <path>" -tags-query-licence
<SPDX>` runs a `tags.scm` (upstream, helix, aider, Sourcegraph), an nvim-treesitter `locals.scm`
or a Zed `outline.scm` through fathom's own engine on the dialect's pinned grammar and scores its
definitions as a neutral oracle file at tier C (L1 good at most). It refuses a query that a `;
source:` header of the dialect's own queries names (a), a revision that is not a 40-hex commit or
a query file inside the work tree outside `workspace/` (c), a missing licence (d), an AGPL
licence, and a predicate the engine does not support (named, never stripped). The reading's
oracle run records source, revision and licence, and `Reading.Validate` refuses a run that names
a source without a 40-hex revision and a licence, or above tier C. Definitions only: D5's calls
path, an independent runtime, is unchanged. Evidence, the 2026-09-30 reference-codebases
evaluation: 34 of the 37 oracle-less open tags-engine items have a third-party definitions
query; prolog's foxyseta grammar is AGPL-3.0, so Rukiza's ISC grammar is the alternative; abap's
kennyhml grammar has no LICENSE file and declares MIT in `package.json`, `Cargo.toml` and
`tree-sitter.json` alike, which the licence rule above admits. **Revisit when** a tags-query
reading and a tier-A or tier-B reading of the same subject differ by more than .05 on
`sym_recall` or `sym_precision` (the query is then no oracle for that dialect, and the tier-C
admission needs a calibration bar), or a dialect is found drafted from its oracle query without
a `; source:` header naming it (condition (a) then needs more than headers, e.g. PROVENANCE.md).

**Amendment (2026-10-01, owner-architect decisions D1 and D2).** Two rules for the excellence program (`docs/design/language-breadth.md` section 18). **D1, dispatch at parity.** A tags or doc port replaces the incumbent extractor in ingest once lang-parity proves it at least as good as the incumbent on every measured metric at its demonstrated level, whatever its target level; decision 4's replacement protocol no longer waits for the target. Reason: improvements must reach the dispatched path. The PHP dialect is measured, but ingest runs the CGO `phpextract.go`, so a better port that ingest never calls helps no agent. The LB-M5 cost guard governs the switch: ingest CPU per byte stood at 1.85x against the 1.5x bar (O208, new coverage plus a double parse of the undispatched C, C++, C#, Java, PHP and Rust); the switch must bring it back under the bar, or the `-rest` rows say why. **Revisit when** a dispatch switch lands with LB-M5 still over 1.5x and no `-rest` row naming the cause, or a port switched on parity regresses an agent-visible answer (callers, blast radius, file edges) on a calibration subject that its measured metrics did not show. **D2, concurrent epoch rule.** When two waves both change extraction, the one that ships renumbers to `ExtractorEpoch` = origin/main's + 1. Reason: two concurrent bumps collide on one number, and a store stamped with it would skip the re-extraction the second wave needs. **Revisit when** a collision still reaches main (two merged waves share an epoch), or extraction changes stop being carried by one integer (per-language epochs). **Amended 2026-10-19 by ADR-075 (D4):** the renumbering by the integrator is replaced by one bump file per wave under `internal/fusion/epochs/`, so two waves never share a line and a merge of both yields a value distinct from either.

**Amendment (2026-10-02, wave pc: a native reader where no grammar reads the language; Rego, Cedar).** LB-Q-rego was refused on its grammar (tree-sitter-rego leaves an ERROR node in 74% of the files OPA accepts) and its refusal's trigger has not fired: upstream HEAD is still da2a1f63 (`git ls-remote`, 2026-10-01). Re-planning it is a new decision, not the trigger. Decision 3 limits per-language Go to the closed strategy set and the native typed passes; this amendment adds one admission. **A reader written in Go, with no dependency, may extract a language that no allowlisted grammar parses under the 5% line, when it is measured against a tier-A oracle that shares no code with it.** Rego is the first: two options were weighed on `CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=14.0 go build ./cmd/fathom` at eb900e7a (102,371,538 bytes). (a) OPA's parser, `github.com/open-policy-agent/opa/v1/ast` v1.18.2 (Apache-2.0): +6,450,288 bytes (108,821,826), it raises `golang.org/x/net` and `google.golang.org/protobuf` and brings gojsonschema, go-metrics, xxhash and a second yaml; it parses every file the oracle accepts by construction (StyraInc/regal v2.2.3 bundle/ 232 of 232, open-policy-agent/opa v1.18.2 138 of 181, the 43 others v0 syntax), and it is the tier-A oracle's own parser (calibration/oracles/opa-parse shells out to `opa parse`), so a reading would prove the mapping from its AST and never the parse. (b) A reader of its own (`internal/extractor/regoextract.go`: a tokenizer and a top-level statement reader, packages, rule and function heads named as OPA names them, calls by written name and data references): +69,744 bytes with the file-resolver hook (102,441,282), no dependency, 0 of the 370 OPA-accepted files needing a repair and 0 faults, and independent of the oracle, so its reading proves both. Chosen: (b). Its reading: L1 and L2 excellent, L3 good (LB-Q-rego-rest: file_edge_recall .3858, an import naming every file of a split package while an edge reaches only the file defining what is used). L3 took a strategy, `rego-package`, joining the closed set (`import data.x.y` to the files declaring package x.y, else package x with a rule y, as OPA reads it; LB-F132), and the file resolver now reads a native dialect's own import specs (`extractor.FileSpecExtractor`), so a native language reaches L3 through the same pass and the same harness the tags languages use. Cedar was measured against the same bar and refused (LB-Q-cedar-rest): chrnorm/tree-sitter-cedar 5092204d (MIT) leaves an ERROR node in 5 of the 42 policy files `cedar` 4.13.0 accepts (11.9%) and has no schema grammar; cedar-go v1.8.0 (Apache-2.0, +867,680 bytes) rejects 6 of the 42 (templates) and its schema AST carries no source position; a reader of Cedar's own was outside the item. **Revisit when** a second language asks for this admission (Cedar is the candidate): the rule then needs its own bar beside the 5% line, a size cap for the reader and a repair-rate line; or a grammar or library that parses Rego under the 5% line appears, when its cost is weighed against the reader's; or the reader's repair rate on a new subject passes 5%.

**Amendment (2026-10-02, owner-architect decisions).** Two decisions of the owner-architect on wave le's open questions (`docs/design/language-breadth.md` §1.4 and §1.6). **(a) The oracle-blind rule (LB-F175) is accepted, with a hard cap.** A fathom call pair the truth lacks whose every written call site the index wrote no occurrence at stays out of both L2 counts, counted (`calls_oracle_blind`) and disclosed, as §1.4's amendment states; but a reading whose oracle-blind exclusions exceed 10% of its fathom pairs claims no level from the rule: its L2 is graded as if the rule were off, and the reading says so. The cap was the rule's revisit trigger; it is now a rule the harness computes (item js implements it, LB-F203), and every exclusion stays counted in the reading. Reason: past that share a reading cannot tell the oracle's blind spot from the subject's, and a level claimed through the rule would rest on pairs nobody judged; JavaScript fired the trigger at birth (422 of 1,441 pairs, 29%; O442). **(b) Go's L2 grades the calls the product serves (§1.6) is accepted.** Which surface reads which graph is recorded (O475): GraphBoth (`callgraph.BuildBoth`) answers `symbol_context`'s callers, callees and related tests (since wave lg; before, the syntax graph alone), `blast_radius` with `include_heuristic`, `find_callers`' depth annotation, `references`, `review_diff`, `test_impact`, `fathom verify` and `verify_plan`, and the review engine; for a service with typed edges the default answer of `blast_radius` and `find_callers` is the resolved graph (the typed pass alone: option B, .9805 / .9180 on cobra and cli/cli); `find_callers` with `include_heuristic` lists the store's raw `Calls` matches. Wave lg made the graded set the product inside `internal/analysis/callgraph`, so every reader of `BuildBoth` and every package patch (`ReplacePackage`) gets it: a syntax-only edge into a Go method whose caller sits in a file the typed pass resolved is not served (E, LB-F199: a dependency's call bound by bare name, `assert.Equal` to a service's `Equal`), and a syntax-only edge to a Go type is a reference, `core.EdgeTypeRef`, kept in memory only, which the callers and callees views and the L2 pairs leave out and the reach walkers, `blast_radius` (labelled), review, the console and the findings neighborhoods still read (D, LB-F200), so a type's consumers are never lost. Go's L2 reads excellent: .9573 / .9219 against the servable truth (LB-F201; level_met L2, L3 unmet on file_edge_precision .5625). No store table, cache or background job was added: the table freeze holds until RT-M1. **Revisit when** a reading past the 10% cap gets an oracle that types the receivers it missed (the rule is then measured off against it); a served surface reads a graph other than O475's map names (the map and the grading are re-recorded); `core.Edge` gains a call site (E then applies per site rather than per file); or `find_callers`' heuristic rows move off the store's raw `Calls`.

**Amendment (2026-10-10, owner-architect decisions K17 and K18, wave lf2).** Two rules on what a language's definitions are, decided 2026-10-09 (K17 closes O606; K18 closes O527 and O607). **(K17) Go's members are symbols.** Go struct fields and interface methods are symbols named `Owner.name`, from a member pass in goextract, of kind `field` outside `oracle_kinds` where the L1 oracle does not tag them (Python's LB-F241/LB-F242 precedent; Rust, Java and C# already emit their members), and a field reference go/types resolves is a typed edge. Reason: who reads or writes `Config.Timeout`, and the blast radius of a field rename, are ordinary agent questions; go/types answers them exactly at no model cost; on cli/cli 28,084 of the 42,232 unmapped typed endpoints are fields. Cost gate, and its kill rule: fathom's self-ingest wall time may grow by at most 15% and its store by at most 20%, both measured before and after in the same wave; over either, fields are kept for exported structs only and re-measured, else the change is reverted and the ceiling written. The measured numbers are the go item's (LB-Q-go and its rows in `docs/plans/language-breadth.md` §F.43), not this record's. **Revisit when** the cost gate fails (the exported-only fallback or the revert is then recorded here), or a language whose L1 oracle does tag its fields asks for a member kind outside `oracle_kinds`. **(K18) An executing top level is a module symbol; a pure namespace is file granularity.** One rule across languages. A file whose top level executes code (Python, JS/TS, Ruby, Lua, shell) gets one minted per-file module symbol, line 1 to the file's last line, of a `module` kind outside `oracle_kinds`: it is the definition the file's top-level calls and imports are made from (O527: 214 references were attributed to an unrelated method, or to nothing) and the target of an import of the module. Its name is `<module>` (`core.ModuleSymbolName`), Python's own for a module's top-level code (a traceback's `in <module>`), which no identifier spells, so it never collides with or is mistaken for a definition of the file: scip-python names a module `<path>/__init__:`, and its `__init__` leaf had joined a class's own `X.__init__` 41 times and a line-1 definition 15 times on fastapi and flask (O527). It is a tags-engine capability a dialect manifest turns on (`module_symbol`, schema `#Dialect`, checked at load: a kind of its own, canonical `module`, neither container nor callable, outside `oracle_kinds`, the `dir` package rule), never per-language Go; `internal/scip` maps a module definition to it and to nothing else, and the file resolver makes an import of a module an edge to it. Python is first (lf2): every `.py` file qualifies, an empty `__init__.py` included, as scip-python defines one module per document (1,258 on fastapi and flask); JS/TS, Ruby, Lua and shell turn it on in their own waves with no engine work. A pure namespace (a Go package, a Java package, a C# namespace, a Rust `mod`) is not a symbol: it is file granularity, already graded at L3 by file edges, and L4 leaves namespace descriptors out of `def_mapping` and `typed_recall` as a counted, disclosed harness rule (the S1/LB-F239 shape for parameters), never an uncounted exclusion. Python's reading moved def_mapping from .8906 to .9985 and typed_recall from .952 to .9979, L4 excellent (LB-F349). **Revisit when** a dialect that claims more than one extension per file name, or a package rule other than `dir`, turns the module symbol on (two files could then share its key, which then needs the file's extension); a producer other than scip-python names a module (`scip.ModuleDefinition` learns its form in that wave); a namespace descriptor is left out of an L4 count without the count in the reading; or a language's file both executes at its top level and is a namespace other files name (an ES module read through its exports), when the rule must say which a reference to it means.

## ADR-049: The proof-layer roadmap: a kitchen-sink gate, pillars inside the tenancy lane, reach before depth, views never trackers, no Rust rewrite (2026-09-27)

**Status.** Accepted 2026-09-27. Owner decision memo of 2026-09-27 over the agentic-coding landscape scan of the same date and the owner's notes N1 to N8. Vision: `docs/vision/38-proof-layer-roadmap.md`. Designs: `docs/design/reach.md`, `docs/design/spec-interop.md`, `docs/design/knowledge-retrieval.md`, `docs/design/governance-learning.md`, `docs/design/progress-and-economics.md`; the system graph is ADR-050. Plans: `docs/plans/reach.md` (RH-), `docs/plans/spec-interop.md` (SI-), `docs/plans/knowledge-retrieval.md` (KR-), `docs/plans/governance-learning.md` (GL-), `docs/plans/progress-and-economics.md` (PE-), `docs/plans/system-graph.md` (SG-). Goals G16 to G22; G15 names vision 37's M2 and M3 as its next bets. Promotes futures F20 and the plugin part of F2; promotes F14's output format only; F13 stays gated by vision 31. Invariants I56, I57. Amended twice on 2026-09-29: an efficiency wave goes first, then the Claude OS comparison (the two amendments below, in that order).

**Context.** The 2026-09 market has many tools that find code and many that describe work; almost none prove things about code. Spec tools verify by asking a model; review bots guess at impact; the new graph tools read syntax inside one repository. Fathom's lead is computed, cited and gated answers, and its gaps are reach (install, surface size, other clients), breadth (languages, service boundaries, dependencies) and visibility. The owner's notes asked for dependencies, progress views, a usage dashboard, spec formats, languages, cross-service calls, documentation search and stronger semantic layers. Without a gate, that list becomes a kitchen sink.

**Decision.**
1. *The kitchen-sink gate.* Every accepted item names which of (a) widen what fathom can prove, (b) deliver proof where people already work, (c) make the proof visible it serves, and the instrument that proves it. An item with a letter but no instrument goes to `futures.md` with a Promote-when; an item with neither is refused.
2. *Pillars and a lane.* Widen the graph (a: G15, G17, G18), Know the words (a: G20), Deliver where work happens (b: G16, G19, G21), Make proof visible (c: G22); ADR-051 adds Proof depth (a: G23), Work intelligence (c: G24) and Review and compliance (b: G25); tenancy (G14) is the lane every pillar lives inside, and no row that adds a table, cache or background job starts before RT-M1's first week reads PASS.
3. *Reach first.* Wave 1 is the cheap, high-leverage delivery work: a default agent surface of at most eight tools with the rest opt-in by group, the rendered plugin bundle install-tested in Claude Code and one other client, rules read from every major client's files with off/warn/error levels, hooks verified in at least three clients, the spec-dialect port with Spec Kit and OpenSpec adapters, SARIF for obligations and review findings, and token cost in every receipt. Public release remains the owner's Q4 call (F2).
4. *Progress is a view, never a tracker.* Status is derived by `fathom verify`; no view writes a plan, a status or an assignment. An optional row `weight:` (integer, default 1) and proof history make weighted progress, burn-up, proof regressions, time-to-proof and claim honesty computable. Proof history is a projection of the existing verify ledger (`~/.fathom/verify-ledger.jsonl`, about 17,000 readings), which gains per-row verdicts additively (schema 3); no new ledger. Claim honesty is computed per agent identity, never per person (I58). The derived kanban is read-only.
5. *Economics is cost per proven outcome.* The existing session ledger (3,359 sessions) and the Stop hook's incremental transcript fold are joined to what the session proved; transcripts are read within the tenancy budget and nothing new is captured. A generic token-usage dashboard is refused (commodity; owned by the clients). Fathom-on versus fathom-off is shown only where G2 makes the comparison admissible.
6. *Spec interop through a port; our grammar stays canonical.* Foreign spec dialects (Spec Kit, OpenSpec, Kiro, BMAD, Task Master, GitHub task lists) are read in place and verified; a converge report lists claimed-unproven tasks and code nothing claims; fix-up tasks are written only inside fathom-marked blocks, only when asked. Plan grammar v2 gains `weight:` and `accept:` (EARS-style acceptance text, informational); the test-tied tier is the existing `certified_by:` (ADR-043), made a plan default by a `Proof: certified` header. The memo's `tests:` name is not used: that key already means a `gone: callers` modifier (ADR-044) and is in the compatibility surface.
7. *Jev's two roles.* The decision port proposes anchors for unanchored foreign tasks (a Choice over `find_symbol`/`pack_context` candidates), shown as a proposal with its calibration, never as proof, and only after a calibration check on adjudicated anchors reads right at least nine times in ten at the confidence it is shown at (ADR-042's route-site lesson). It has no role in link matching, rule learning, doc linking or progress.
8. *Knowledge retrieval without embeddings.* SQLite FTS5 (supported by the pure-Go driver: `modernc.org/sqlite` v1.52.0, SQLite 3.53.2, probed 2026-09-27) over docs, decisions, intent, plans, memories and comments, section-aware, fused with concern ranking; doc spans that name a symbol, path or contract key are linked, and a changed target flags the span possibly stale in `staleness_report`. Vision 31's kill criterion for embeddings stands.
9. *Governance that learns, visibly.* Rules are promoted and retired from corroborate/refute signals under thresholds published in the repository, and every promotion or retirement is announced, never silent. The signals are empty today (0 memories, 0 human claim verdicts, 0 live certificate declarations on the reference machine), so a signal source (hook outcomes recorded as served, complied, violated and blocked events) lands before any threshold may move a rule. Validity windows (SU-19: `valid_from`/`valid_to` already on `semantic_claims`; activate and serve, no schema change for claims) extend from claims to memories, rules-file rules, learned-rule states and doc links, and `as_of` reaches every verb that reads them. Rules files of every major client are sources; hooks are served through every client's adapter on the harness port (vision 25). Findings reach reviewers as SARIF and a check-run payload; review diffs gain layers ordered by blast radius without a model.
10. *Deferred.* A shared team index snapshot (F15's second user) and answer events for background agents (fathom would publish a verdict file or webhook payload only when asked, never schedule; the dispatch non-goal holds) go to `futures.md`.
11. *The stack stays; no Rust rewrite.* Go, pure-Go SQLite, wazero tree-sitter, one loopback daemon under an OS-measured budget. Parsing is wasm and the store is SQLite, so Go is not the bottleneck; a Rust worker would add a toolchain, a seam and a second language on a bus factor of one.
12. *Refused.* A model deciding done; auto-capture without a budget; Redis, a graph database, a vector database or any second store; a generic token dashboard; kanban write-back or status set by a drag; downloading dependencies, advisories or docs by default; a tool per edge kind; embeddings before the vision 31 bench passes; hosted anything.

**Alternatives rejected.**
- *Depth first (system graph and dependencies in wave 1).* The deepest engineering does not move adoption; the scan's fastest growth came from one-command installs and small surfaces, and depth adds load before tenancy closes.
- *Adopt Spec Kit's or Kiro's format as canonical.* Theirs are prose; ours is the only grammar whose rows carry anchors that make done computable. We borrow two fields and keep the model.
- *A kanban with write-back.* Makes fathom a tracker (scope non-goal) and lets a drag assert what only verify may compute.
- *A token dashboard like the clients'.* Commodity, owned by the clients; the only number nobody else can compute is cost per proven outcome.
- *Embeddings for documentation search.* Vision 31's bench has not run; FTS5 plus doc-to-code links answers the measured doc-question gap with no second store.
- *A Rust extraction worker or rewrite.* Decision 11; kept as a trigger-gated wasm experiment (F29).

**Consequences.**
- New plans RH-, SI-, KR-, GL-, PE- (and SG- under ADR-050); new designs as listed; scope goals G16 to G22; G15 names M2 and M3 as defined in vision 37 §5 (LB-M6-M2, LB-M6-M3, unchanged).
- Plan grammar v2 grows additively: `weight:`, `accept:` and the `Proof: certified` header join the compatibility surface when their rows land (SI-7, SI-8, SI-14).
- The agent surface shrinks to a default of at most eight tools; the rest stay registered and reachable by group opt-in (law 4: no tool is deleted by this decision).
- `~/.fathom/verify-ledger.jsonl` gains per-row verdicts (schema 3, additive; v1 and v2 rows still parse).
- The rule compiler reads more instruction files; the obligations corpus widens only to files a client actually loads, and every compiled rule still passes I27's citation and scope checks.
- Futures F2 (plugin part), F14 (output format), F20 promoted; F27 (team snapshot), F28 (answer events), F29 (Rust wasm module) added.

**Revisit when.**
- The default surface of eight measurably loses answers: RH-M3 shows a task class whose best tool is outside the default and is called by fewer than 1 in 20 sessions that needed it.
- Stranger time-to-first-proven-answer stays above 10 minutes after wave 1 (RH-M1): reach is not the constraint and the wave order is wrong.
- A spec tool ships a deterministic, anchor-bearing checklist format: F20's drop condition, re-weigh the adapters.
- Jev's anchor calibration fails (SI-M4 below nine in ten at the shown confidence): drop the proposal path, keep the port out of spec interop.
- The FTS5 slice misses grep's pass rate (KR-M1) after one tuning round: re-weigh vision 31's bench before any other retrieval work.
- A learned rule is promoted and then refuted by a human within 30 days more than once in 10 promotions (GL-M2): the thresholds are wrong.
- The Rust trigger in vision 38 §7 fires: run the wasm-module experiment (F29), not a rewrite.
- (Amendment 2026-09-29) EW-M1 misses its bar: the session tools are not where our cost is, so efficiency rows stop jumping the queue and wave 1 resumes.
- (Amendment 2026-09-29) EW-M3 puts the since-compaction share's interval above 15 percent: make per-child handoff the default map delivery.
- (Amendment 2026-09-29) A second orchestrator session with enough sub-agents reads XM-M1 below its bar: stop the maps slice at the rows already built.

**Amendment (2026-09-29): an efficiency wave goes first.** Owner direction of 2026-09-29: move up every row that makes our own sessions cheaper, reach a stopping point, redeploy, adopt, then build the rest faster. Plan: `docs/plans/efficiency-wave.md` (EW-). Decision 3's order stands after the wave; the wave is inserted ahead of it and replaces nothing.
1. *Sequence.* Stage 0 merges the four unmerged lines, keeping the push line's state for every row the wired audit reopened. Stage 1 removes per-call waste: the Bash-write hook's doubt path, which served six unrelated rules on 4,835 of 7,953 write-shaped Bash calls in 13 days (about 1.6M tokens, outside the payload-cost instrument); two wall-clock tests and a shared build-cache prune that fail gates, plus a sweep of the 38 wall-bound test assertions; wrapped annotations and deferred `needs:` targets that let dispatch offer blocked rows (G2-5, G2-6); scratch runs writing the real ledgers (PE-26 to PE-28); a stanza naming tools the registered surface lacks. Stage 2 adds the session tools: the test-run hook's tiers 0 and 1, docs search wired in production with its byte budget (KR-8, KR-9), and certifying-first test selection wired (TQ-15w, TQ-16w). Stop 1 pushes, runs `task deploy` and adopts. Stage 3 builds the maps slice (XM-1 to XM-9, XM-14); stop 2 adopts it.
2. *Why first.* Every later row is built by the same orchestrator and worker waves, so a lower cost per proven row compounds across the roadmap. The readings of 2026-09-28 and 2026-09-29 (statistics only): sub-agents re-read a file their parent had read before spawning on 36.1 percent of their file reads (7.58M tokens in 14 days), and a file any earlier agent in the session had read on 69.9 percent (15.9M tokens, 32 percent of all sub-agent tool_result volume), led by ADR.md, Taskfile.yml and CHANGELOG.md; 7 of 10 push attempts on 2026-09-28 failed the gate.
3. *What the readings decide.* XM-M1 reads BUILD on the row as written (36.1 percent, interval 32.4 to 39.7, against a 15 percent kill line), but the pass rests on stale parent knowledge and on one parent session: files the parent touched since its last compaction give 15.1 percent (interval 11.2 to 19.5), within the hour before spawning 2.8 percent. So the maps slice is built but adopted first as a wave map that every worker brief carries by id and appends to, aimed at the sibling pool; per-child handoff as the default waits on EW-M3, and XM-M2 stays the kill. CA-M1 reads STOP: a median of 0.5 pre-set files re-read after compaction against a bar of 2, no different from 94 control points (p 0.39), and at 0.64 compactions a day CA-M2's 300 would take about 470 days. CA-1 to CA-5 are not built and `cmdThreadBrief`'s silence on compact stands.
4. *The lane holds.* Nothing in the wave adds a table, cache or background job before RT-M1 reads PASS (decision 2, ADR-056 R5): maps live in thread fields, test-run rows in the hook log, docs search in the FTS5 index KR-1 created. The work-signal detectors (a daemon fold), rule retirement (30 days of signal first) and surface groups (RH-3 cannot be read from a 7-row call log) stay out.
5. *Adopt means configured and written down.* This repository turns `[hooks] test_run` on, and `docs/guides/agent-waves.md` becomes the worker-brief contract: `FATHOM_HOME` and a private build-cache root per worker, docs search or a row's context pack before a hot file is opened whole, `fathom tests select` before a package run, one map id per brief after stop 2, and `fathom verify --strict` with the integrated binary (whose wired check refuses a library-only claim) before one push per wave. The stanza names only tools the registered surface serves.
6. *Paid means measured.* EW-M1: sub-agent tool_result plus hook-injected tokens per proven row at least 15 percent below the 14-day baseline after stop 1 (about 74k tool_result tokens per row: 49.69M over 671 rows proven across the lines); EW-M4: at least 30 percent after stop 2, read beside XM-M2 on our own briefs; EW-M2: at most 1.5 push attempts per landed push (10 for 3 on 2026-09-28). XM-M2 is the only model-budget A/B in the wave and is asked for first.

**Amended 2026-09-29 (the Claude OS comparison of 2026-09-27; evidence `docs/assessments/2026-09-27-fathom-and-claude-os.md`, `docs/assessments/2026-09-27-agentic-coding-landscape.md` and `docs/assessments/2026-09-27-peer-stacks-and-rust.md`): neighbours, a sharper focus, two refusals named, and the borrow list decided.** The owner read Claude OS (a local memory and document-search tool for Claude) against fathom on 2026-09-27 and asked whether to keep going. (1) *Neighbours, not competitors.* The two share one small job, carrying context into a new session (about 25 percent overlap, an estimate); Claude OS has no call graph, no rules at the edit and no gate. Keep building, with a sharper focus: ease of first use is Claude OS's advantage and fathom's risk, so reach work (G16) outranks new engines, which decision 3 already says. (2) *Decision 12's refusal list gains two names.* A time-series database (Prometheus, InfluxDB): fathom keeps a 24-hour resource history itself and exports `/metrics` for anyone who already runs Prometheus, so a second store adds a process and no answer (it was covered before only by "any second store"). And polling: fathom waits on events and never checks a server on a timer (P23). The rule of thumb stands: one embedded file, many indexes, no extra servers; sqlite-vec stays F13 ("maybe, narrowly", only for free-form memory and only if a reading beats FTS). (3) *The eight borrows, each decided.* A "remember this" memory skill is **refused**: anchored memory was deleted for 0 memories in any repository (ADR-053 decision 2), `fathom thread note` already captures a note against files, and a choose-to-save feature repeats the delivery-not-lookup failure. `fathom init --dry-run` and `--demo` are **accepted** as reach rows RH-11 and RH-12 (a test holds dry-run's list equal to the real run's touched set; demo uses the fauxtown fixture fleet and downloads nothing; both are read inside RH-M1). A knowledge-health report is **merged** into one console panel over instruments that exist or are planned (GL-23; law 4, no new verb). Warnings inside answers are **answered**: every query result already carries a staleness report (I4, ADR-008) and receipts carry tier and drift (ADR-034). An end-of-session thread-note offer is **deferred** (SR-X1; trigger: SR-52 reads keep, because no prompts are added to a bet under measurement). "Ready now, deeper later" is **deferred** (RH-X4; trigger: RT-M1 PASS and RH-M1 showing cold ingest is at least half of stranger time, because it adds background work before tenancy closes, decision 2). README screenshots and MCP directory listings are **deferred** under F2 (publishing is the owner's Q4 call), and a browsable skills and packs library under F6 (it needs adopters). (4) *The partnership idea* (fathom as the code engine under an agent-memory tool) is **deferred as F55**: ADR-028 allows a peer process and never a dependency; the project has been quiet since 2026-02-06 and has no licence file. The landscape and stack assessments behind decisions 3, 8 and 11 are summarized in `docs/assessments/`.

## ADR-050: The system graph: one contract-key link model with evidence tiers, three verbs, and dependency APIs read from local caches through a port (2026-09-27)

**Status.** Accepted 2026-09-27. Owner decision memo of 2026-09-27, notes N1 (dependencies) and N6 (calls between services). Vision: `docs/vision/38-proof-layer-roadmap.md`. Design: `docs/design/system-graph.md`. Plan: `docs/plans/system-graph.md` (SG-). Goals G17, G18. Extends ADR-044's inventory keys; keeps vision 15 §3 (the CI kit owns the dependency-graph engine). Invariants I56, I57.

**Context.** A call graph stops at a process boundary (inside one, `blast_radius` read precision 1.00 on 9 audited calls, 2026-09-27). Fathom already joins Go HTTP client calls to route registrations (`service_ref`, heuristic tier, VB-30) and extracts `route:`, `rpc:`, `env:` and `cli:` inventory keys for conservation (ADR-044), but each relation is its own code path, only HTTP crosses services, and nothing grades a link's evidence. Dependencies are the same problem one level down: our code consumes a library's API the way one service consumes another's route. `dep_drift` and `cross_repo_blast_radius` have zero lifetime calls; `package_deps` was deleted by the surface prune. Peers link routes to handlers across repositories; none grades the evidence or gates on it.

**Decision.**
1. *One model.* A node (a symbol, a file, or a contract document) PROVIDES or CONSUMES a typed contract key. A link is a provides/consumes match on the same key. Kinds: `route:` (method and path template), `rpc:` (package.Service/Method), `gql:` (Type.field), `topic:` (event or message channel name), `table:` (table, optionally .column), `env:` and `config:` (environment variables, config keys, feature flags), `pkg:` (ecosystem/name@version#symbol, a library API), `image:` and `deploy:` (container image, cluster service or ingress host), `cli:` (command path). The key grammar is language-neutral and extends ADR-044's keys without changing them.
2. *Four evidence tiers, ordered.* `spec` (both ends bound through a contract document: OpenAPI, proto, GraphQL SDL, AsyncAPI, Avro, a migration) > `typed` (a typed pass or generated stub resolves the consumer to the provider's declaration) > `literal` (normalized literal key equality) > `template` (a key with holes matched to a template). A link carries its tier and its evidence (file:line at both ends, the extractor and its epoch). A link below `typed` never gates a verify row, a conservation plane or a review verdict; it informs (I57).
3. *One port, one link table, three verbs.* Extractors implement one contract-source port; keys go to one additive `contract_keys` table per service and links to one `system_links` table, refreshed for the keys an ingest changed. Three verbs answer every kind: `links` (what a node provides and consumes, and who is on the other side), `system_impact` (a change's reach across services and dependents, by kind and tier), and `contract_drift` (a producer's contract against its consumers' usage, and a diff's breaking changes). The two surviving zero-call tools are retired when the verbs land; no tool per edge kind (law 4). The verbs join the agent surface only on call-log justification.
4. *Dependencies are the `pkg:` kind, read locally.* Fathom never downloads a package, advisory or doc on its own authority (I56). It reads what the toolchain already fetched (the Go module cache, `node_modules` and the pnpm store, a project virtualenv and the uv cache, the Maven and Gradle caches, the Cargo registry sources), indexes each (ecosystem, name, version) public API surface once per machine, content-addressed by the package digest and shared by every service that uses it, lazily, in the background ingest class, under the memory budget. Upgrade impact is `contract_drift` between two versions of a `pkg:` provider; the usage map is `links`; vuln reach reads an OSV file the user supplies.
5. *The lockfile graph comes through a port.* `DepGraph(ecosystem, root) -> nodes, edges, lock digests` is the seam vision 15 §3 named; an in-tree adapter reads lockfiles only until the CI kit ships its engine, then is deleted. Fathom consumes answers; the CI kit owns the engine.
6. *Measured by a fixture fleet.* Fauxtown gains services that exercise every kind with an answer key; precision and recall are read per kind and tier; drift detection is read on seeded breaking changes; upgrade impact on a seeded-upgrade corpus. Co-change history from git is an independent oracle for `blast_radius` and `system_impact`, never an input to them.
7. *Jev has no role in matching.* The route-site calibration failed (45.7% right at confidence at least 0.9, 2026-09-24). Revisit only with a passing calibration sample on adjudicated links.
8. *Tenancy.* No link computation on a request path: the join is an indexed lookup on key; materialized links refresh at ingest for changed keys only; dependency indexing is lazy, per package, byte-capped, evictable, and a request for an unindexed package answers `pending` with a named reason.

**Alternatives rejected.**
- *A tool per edge kind* (`routes`, `topics`, `tables` …): the pruned-tool history (34 zero-call tools deleted) says agents do not find them; law 4.
- *A graph database for cross-service edges:* ADR-041; the join is a key equality over an indexed table.
- *Downloading packages or advisories to fill gaps:* egress is an admission cost the operator never granted, and a daemon that fetches is a supply-chain surface (I56).
- *Indexing full dependency sources:* private bodies are not the contract and cost memory; the public surface answers upgrade impact and usage.
- *Building the dependency-graph engine in fathom:* inverts ownership (vision 15 §3).
- *Letting heuristic links gate:* a template match is a hint; gating on it would make a false positive block a push.

**Consequences.**
- New: `internal/syslink` (key grammar, port, join, tiers), `internal/depplane` (the DepGraph port, the in-tree lockfile adapter, cache locators, the API indexer), additive store tables `contract_keys`, `system_links`, `dep_packages`, `dep_api`, the verbs `links`, `system_impact`, `contract_drift`, `indexbench link-oracle`, fauxtown services and an answer key.
- Changed: `service_ref` becomes the `literal`/`template` tiers of `route:` links; inventory extraction feeds `contract_keys`.
- Removed at the end: `dep_drift`, `cross_repo_blast_radius`, and the in-tree lockfile adapter once the CI kit's engine ships.
- The compatibility surface grows by the key grammar and the three verbs' `--json` envelopes when they land.

**Revisit when.**
- A kind's spec+typed tiers stay below precision 0.95 or recall 0.85 on the fixture fleet after two extractor rounds (SG-M1): drop or narrow that kind.
- A materialized-link refresh costs more than 10% of ingest wall time on the home fleet, or dependency indexes exceed 256 MiB on disk or push `phys_footprint` beyond budget (SG-M5): change the materialization or the cap.
- The CI kit ships the dependency-graph engine: delete the in-tree adapter (SG-31..SG-35).
- A consumer needs private dependency bodies (not the public surface) for a proven answer class.
- A calibration sample of adjudicated links passes nine in ten at a shown confidence: reconsider a proposal role for Jev in `template`-tier matching.

## ADR-051: What only fathom can do: the joins, test intelligence, work intelligence, and change and compliance receipts (2026-09-27)

**Status.** Accepted 2026-09-27. Owner decision memo of 2026-09-27, binding addendum "What only fathom can do" (T1 to T8, U1 to U16). Vision: `docs/vision/38-proof-layer-roadmap.md` §4. Designs: `docs/design/test-intelligence.md`, `docs/design/work-intelligence.md`, `docs/design/change-and-compliance.md`; U4 in `docs/design/governance-learning.md`; U10 in `docs/design/system-graph.md`; U12 over `docs/design/progress-and-economics.md`'s ledger projection. Plans: `docs/plans/test-intelligence.md` (TQ-), `docs/plans/work-intelligence.md` (WI-), `docs/plans/change-and-compliance.md` (CX-). Goals G23, G24, G25. Promotes futures F24 and the computable subset of F9; adds F30, F31. Invariant I58. Extends ADR-043 and vision 33 without duplicating their rows.

**Context.** Fathom holds eight assets that other tools hold one or two of: a typed call graph across repositories, governing claims served at the edit, proof (verify, certificates, conservation, history), receipts with tiers and drift, the agent activity record (call log, hook log, transcripts, discoveries, threads), a machine-readable intent corpus, the fleet on one machine, and git history joined to all of it. Products built from joins of these cannot be copied by a tool that holds one. The risk is the opposite of the kitchen sink: building a new engine per product.

**Decision.**
1. *The join rule.* Every accepted product is a projection and a view over existing assets. A product that needs a new engine, a new store or a new analyzer is sent back. Retired analyzers (churn, cognitive complexity) are not revived: churn is a git-derived fact computed at ingest, and symbol size from L1 ranges is a named proxy for complexity.
2. *Test intelligence (TQ-).* Shipped certification work stands (TC-1 to TC-24; TC-M2 to TC-M4 stay in their plan). Added: T1 risk-weighted coverage, T2 the test portfolio, T3 coverage ingest in six report formats into the existing block model, T4 certifying-first selection for a diff with CI time saved recorded, T5 contract certificates on system-graph links (takes TC-25 with its trigger), T6 dependency-upgrade test reach, T7 flakiness and commit-bound receipts measured. T8 is `certified_by:` (ADR-049 decision 6).
3. *Work intelligence (WI-).* U1 cost per proven outcome by plan, language and zone with CI minutes; U2 the debt interest rate, measured agent effort per proven change per zone; U3 the friction map with computed remedies shown as proposals; U5 a descriptive model and harness scorecard with n and confounders, causal claims only where G2's admissibility holds (law 12); U6 task preflight, a difficulty profile and a recommended model tier, advisory only, the harness decides; U12 proof regressions generalized to certificates, conservation and invariant enforcement, each with the breaking commit; U13 hotspots with context as a view over T1's data.
4. *Change and compliance (CX-).* U7 a change risk receipt per PR: blast radius, links touched, certificates affected, conservation, rows proven, rules touched, zone interest, uncertified contracts, a risk band with every reason cited, suggested reviewers from ownership of impacted symbols, emitted as SARIF and a check payload. U8 a traceability matrix (requirement, code, test, certificate, attested run, decision) and a dated evidence pack exported only on request that re-verifies byte-identically; standard-agnostic through a mapping file (ADR-011). U9 a migration tracker: declared from and to (symbols, imports, routes, config keys), remaining sites per repository, burn-down from proof history, completion proven by conservation; it never transforms. U11 an architecture drift radar: ADR decisions compiled to dependency rules (F24 promoted), layer violations over time, and machine evaluation of the computable subset of revisit triggers (F9 promoted for triggers whose condition names a fathom instrument and a threshold).
5. *U4 and U10 live elsewhere.* Rule effectiveness (served, complied, violated, blocked, refuted per rule) is part of governance learning, and needs its signal source first: the reference machine holds 0 memories, 0 human claim verdicts and 0 live certificate declarations. The service catalog is a system-graph view with an opt-in catalog-info export.
6. *Jev's site.* U6 is the best new decision-port site: a Score over deterministic features, A/B'd against the deterministic baseline, shown with its calibration, dropped if null. It never dispatches.
7. *Deferred.* U14 onboarding path (F30) and U15 capability reach (F31).
8. *Refused.* A productivity score for any human or any ranking of people (I58); per-author figures are agent identities only. Predictive estimates without a calibrated reading. Any auto-applied remedy.

**Alternatives rejected.**
- *A coverage product that counts lines.* Commodity (hosted coverage services); the join with centrality, governance and incidents is the only ranking nobody else can compute.
- *A debt estimate from static rules.* Estimates debt; fathom can measure the interest actually paid in tokens and minutes.
- *A people leaderboard.* Surveillance, and it would poison the honesty signals the scorecard depends on.
- *A migration engine.* The Moderne non-goal; fathom tracks and proves.
- *A hand-maintained service catalog export by default.* It is computed; export happens only when asked.

**Consequences.**
- New plans TQ-, WI-, CX-; goals G23 to G25; F24 and part of F9 promoted; F30, F31 added; I58 added.
- The review verbs gain the risk receipt; `review_diff`'s output grows additively.
- The session ledger and transcript fold become inputs to WI- projections; nothing new is captured without a budget.

**Revisit when.**
- A join cannot be built without a new engine or store: send it back or record a new decision.
- U2's interest rate cannot separate zones (the top zone's effort per proven change within 1.2x of the median) on three repositories with at least 30 proven rows each (WI-M2).
- U6's A/B is null or negative against the deterministic baseline (WI-M4): drop the Jev site.
- T4's selection misses a certificate a full run would have caught on the replayed month (TQ-M2): selection goes advisory.
- An adopter or regulator rejects the evidence pack format: revisit U8's mapping file shape.

## ADR-052: Fathom is source-available under FSL-1.1-ALv2, converting to Apache-2.0 after two years (2026-09-27)

**Status.** Accepted 2026-09-27 (owner decision). Licence text: root `LICENSE.md`, the canonical template from fsl.software fetched verbatim 2026-09-27 (sha256 of the unfilled template `36b6082235c0a2105174927fc57cc6ae9c41f45a08af2bdcaee18a8dace56177`, identical to the getsentry/fsl.software repository copy), with the notice filled as "Copyright 2026 Geoff Miller". Fires ADR-028's revisit trigger ("fathom adopts a root LICENSE"). Not legal advice.

**Context.** The owner wants the source public and wants no one to sell fathom, or a competing product built from it, without him. MIT and Apache-2.0 permit exactly that resale. AGPL-3.0 permits commercial resale as long as the source is shared. The Functional Source License forbids "Competing Use" (making the software available in a commercial product or service that substitutes for it or offers substantially similar functionality) for two years per release, then each release converts irrevocably to Apache-2.0, which keeps an eventual-open promise and a patent grant that adopters can rely on.

**Decision.**
1. *Licence.* Fathom is licensed under FSL-1.1-ALv2, copyright holder Geoff Miller, 2026. Each release converts to Apache-2.0 on its second anniversary.
2. *How it is described.* "Source-available, converts to Apache-2.0 after two years." Never "open source": FSL is not OSI-approved.
3. *Contributions.* Outside contributions need a CLA or a DCO plus an explicit licence grant, so dual or commercial licensing stays possible. Recorded as an open question (Q29); nothing is built until a first outside contribution is offered.
4. *Kit mirrors.* The in-tree mirrors must carry licences compatible with distribution inside an FSL work before any public release (F2's preserve list). Satisfied on 2026-09-27: agentic-kit was relicensed from MIT to FSL the same day, and app-kit is FSL; a pin bump that changes either licence re-opens the check.
5. *Third-party inputs keep their own licences.* ADR-048's allowlist (permissive sources only, GPL-family tools as separate processes) already fits an FSL work; an FSL-licensed third-party source stays refused as a grammar or query input, as ADR-048 says.
6. *ADR-028 clause 1 restated.* AGPL-3.0 code still cannot be vendored, linked or embedded: its copyleft would require the combined work to be distributed under AGPL, which is incompatible with FSL's Competing Use restriction. The absence of a licence is no longer the reason; the incompatibility is.
7. *The name.* Trademark on "Fathom" is a separate open question (Q30): other products use the name. The licence's Trademarks clause reserves our marks; it does not establish one.

**Alternatives rejected.**
- *MIT or Apache-2.0 now.* Permits a competitor to sell fathom or a hosted copy.
- *AGPL-3.0.* Permits commercial resale with source shared; closes dual licensing without a CLA.
- *BUSL (Business Source License).* Similar intent, but a per-release custom "additional use grant" and a change date of up to four years; FSL is shorter, standardized and pre-committed to Apache-2.0.
- *Closed source.* The owner wants the source public.

**Consequences.**
- `LICENSE.md` at the root; `README.md` gains a one-line License section.
- `docs/intent/questions.md` gains Q29 (CLA or DCO plus grant) and Q30 (trademark).
- F2's preserve list names the kit-mirror licence check (satisfied at today's pins).
- ADR-028's clause 1 reason is restated (above).

**Revisit when.**
- An adopter or contributor refuses FSL in writing.
- A commercial licence is requested.
- A first outside contribution is offered (answer Q29 first).
- The FSL steward publishes a new version, or a court or the OSI changes how FSL is treated.

**Amended 2026-09-29 (correction to decision 4; itself corrected by the next amendment).** Decision 4 and futures F2's preserve line said agentic-kit "was relicensed from MIT to FSL the same day". That was wrong for the code fathom mirrors: at the pinned commit the in-tree mirror's `third_party/agentic-kit/LICENSE` still reads MIT (copyright 2026 Geoff Miller); the relicense commit sits on the kit's local branch `license-fsl`, which the kit's own gate blocks (a failure that predates it). The compatibility check still holds, for a different reason: MIT is permissive and fine inside an FSL work as long as its notice travels with the mirror, which the per-file pin (I15) keeps. app-kit is FSL. Re-check when the kit's relicense lands and on any pin bump. F2's preserve line carries the corrected wording.

**Amended 2026-09-29, later (decision 4 re-checked at the new pins).** The note above is no longer true: it held at the `beb53a4` pin and does not at the current one. agentic-kit main is FSL-1.1-ALv2 as of `53024ff`: the relicense merged there (`86fb4e6`, `LICENSE` replaced by `LICENSE.md`, "Copyright 2026 Geoff Miller") and was pushed with the owner's OK, and `third_party/agentic-kit` now mirrors `53024ff` (go.mod pin `v0.7.1-0.20260929054046-53024ffa6343`), so the mirror carries FSL. app-kit is FSL from `d4512ca` (2026-09-27); `third_party/app-kit` now mirrors `9fa58e6`, which carries it, and is the first app-kit mirror with a licence file (`d9dd789` had none). Decision 4 holds with both mirrors under fathom's own licence. Re-check on any pin bump that changes either mirror's licence. F2's preserve line carries this wording.

## ADR-053: The surface reckoning — eight tools by default, zero-use tools deleted, every removal proven absent (2026-09-27)

**Status.** Accepted 2026-09-27 from the owner-accepted feature scorecard (86 features:
30 keep, 24 improve, 12 merge, 10 ditch, 10 new). Amends ADR-014 (surfaces), ADR-035 (the
promoted verbs), ADR-046 (frozen). Design: `docs/design/surface-reckoning.md`. Plan:
`docs/plans/surface-reckoning.md`.

**Context.** The registry serves 59 tools on bare `/rpc` (63 with the module host's four)
and 25 on the agent surface, 18,310 bytes of schema before an agent asks anything. The call
log (97,898 calls) shows the load concentrated on a dozen tools; 30-odd registrations have
0–5 lifetime calls, and the most accurate impact verbs (blast_radius: precision 1.00,
0.006 s) are among the least called. Law 4 forbids net growth; it has never forced a
shrink.

**Decision.**
1. *The default agent surface is eight tools*: `find_symbol`, `search`, `read_source`,
   `symbol_context`, `obligations`, `verify_plan`, `blast_radius`, `review_diff`, at
   `/rpc/agent`. A path-scoped `extended` surface (21 tools) is the opt-in; `/rpc/companion`
   aliases it. Surfaces stay execute-and-flag, so nothing an agent calls stops working;
   off-surface demand is read from the call log after fourteen days (SR-M3).
2. *Deleted*: `cross_repo_blast_radius`, `dep_drift`, `http_client_calls`, `fleet_drift`,
   `reachable`, `traverse`, `history`, `memory_search` with all of anchored memory, the
   MCP `brief` tool, the `narrate` and `brief` CLI verbs, the four module MCP tools with the
   `/rpc/modules` surface and hosted-modules mode, twelve legacy tools (`complexity`,
   `god_object`, `community`, `dead_code`, `cloc`, `secret_scan`, `shell_out`,
   `proto_conformance`, `traceability`, `evidence_summary`, `contradiction_scan`, `batch`)
   and the four canned prompts.
3. *Merged*: `find_callees` into `symbol_context`; `entrypoints` into `repo_map`'s header;
   `capabilities`, `server_stats`, `list_sources` into one `status` tool; `rename_impact` and
   `safe_delete_check` into `blast_radius` (`kind: change|rename|delete`); `diff_impact`
   into `review_diff`; the `api_diff` tool into `conserve`; `arch_conformance`,
   `spec_coverage`, `spec_refs` into review internals (spec references ride the
   `obligations` answer the edit hook already fetches); `stale_docs` into
   `staleness_report`'s `doc_drift`; the `discoveries` tool into the session brief. CLI:
   the metrics verbs under one `metrics`, `providers`/`smoke` as a doctor row, the CUE
   shadow verbs out of help.
4. *Frozen, not deleted*: `fathom research` (ADR-046 decision 6 routes the retro corpus
   through its bundle) and `fathom assess` (this record marks ADR-046 frozen) leave help and
   stay callable until an owner pull or a superseding record.
5. *Every removal is proven absent.* A `gone:` contract on the registration literal (or the
   package import), a pinned registry test, callers evidence in the commit, the exemption
   check re-run, dependent claimed plan rows re-anchored (capability survives) or retired
   to `[-] refused` (capability gone), and a `### Breaking` line with a migration note.
6. *Counts after the reckoning*: 25 tools on bare `/rpc` (from 59), 8 on the default
   surface (from 25), 0 prompts (from 4); the default's schema at most 9,000 bytes.

**Alternatives rejected.**
- *Keep the tools, hide them from the default surface only.* Zero-call tools still cost
  schema bytes on `/rpc`, docs, tests and review; law 4 applies to the registry.
- *A hard gate on the default surface.* An error teaches an agent to abandon the surface
  and looks like no demand (ADR-014 amendment 2026-07-16).
- *Deleting the Expert Module system with its tools.* The manifest, `modules.cue` and the
  pack format are on the compatibility surface and used by layers; only the MCP tools had
  zero use.
- *Deleting `research` and `assess` outright.* Both sit under an accepted ADR with claimed
  rows; a freeze keeps the record honest until it is superseded.

**Consequences.**
- Breaking: every removed tool name, the `module_query` wire contract v0, the default
  surface's membership, the stanza (it no longer names `ingest`). One migration note,
  `docs/upgrades/0.9.0-surface-reckoning.md`.
- The compatibility surface line "the 19-tool agent surface allowlist" is replaced (it was
  already stale at 25).
- ADR-035's promoted verbs lose `rename_impact` (folded into `blast_radius`); the five-verb
  lead becomes two on the default surface (`blast_radius`, which now also answers rename
  and delete, and `review_diff`), with `test_impact` and `localize` on `extended`.
- ADR-046: status becomes *Accepted — frozen 2026-09-27* (verb out of help, capability off
  by default, no new rows) until an owner pull.

**Revisit when.**
- SR-M3 shows a tool left off the default called off-surface by agents on at least 5% of
  sessions: move it to the default in place of the least-called default tool (the count
  stays at eight).
- SR-M2 shows agents on the default surface take more turns to a first answer than on the
  25-tool surface.
- A removed tool's replacement cannot answer a question the removed tool answered (a
  filed observation with the question): restore the capability inside the replacement,
  never as a new tool.

## ADR-054: The support matrix is a projection — declared targets, computed states, evidence links; no status is typed (2026-09-27)

**Status.** Accepted 2026-09-27. Owner decision (binding): track implementation quality
and progress for languages, tools and every other supported kind as a projection, never a
hand-maintained status list. Extends ADR-048 decision 2 from languages to every kind.
Design: `docs/design/support-matrix.md`. Plan: `docs/plans/support-matrix.md`. Schema:
`schema/support/`.

**Context.** Fathom now declares support along eight axes — languages, tool formats,
agent clients, spec dialects (N4), rules files (N8.3), coverage formats (T3), contract-key
kinds (N6), dependency ecosystems (N1). Each has, or is getting, a registry the code loads.
Hand-kept status tables in this repo have drifted within weeks (the scope file's "19-tool"
surface; `package_deps` still listed a month after deletion).

**Decision.**
1. *One projection over registries.* Each kind's registry exposes `(kind, id,
   capabilities)`; targets come from the language queue (languages, tool formats) or
   `docs/plans/support.targets.json` (the other six kinds); state is computed from
   committed readings and `fathom verify` of the owning plan row; every cell links its
   evidence.
2. *No reading, no level.* A registered entry without a reading is `tolerated`; a target
   without a registry entry is `declared`; a level is shown only when a reading computed it.
   The state vocabulary is closed and has no member a person sets.
3. *Closure is tested.* A registry entry without a target fails; a target without a
   registry entry fails once its plan row is claimed; a reading naming an unknown entry
   fails.
4. *History is a ledger.* Every reading write appends to
   `docs/bench/readings/support-ledger.jsonl`; burn-up and `regressed` are computed from it.
5. *Surfaces render the one projection*: `fathom support [--kind …] [--json]`
   (`fathom.support/v1`), a console Support page (heatmap, dialects, progress, what's next),
   the generated `docs/support.md` (LB-F17's tracker becomes its language and tool
   sections — one generator), and the roadmap artifact's data. No MCP tool (law 4).
6. *CUE validates, never authors* (ADR-018). `schema/support/schema.cue` vets targets,
   readings, ledger rows and the output; the entries stay JSON and Go data.
7. *Dialect packs are deferred* (owner, 2026-09-27) until embedded grammars near the
   40 MiB cap; the Support page's dialects view shows the running total, which is the
   trigger. This amends ADR-048 decision 5's "pinned packs for the long tail" from
   "planned" to "deferred with a measured trigger".

**Alternatives rejected.**
- *A hand-kept catalog (markdown or JSON statuses).* It rots, and a typed level with no
  reading is the claimed-unproven row `verify` exists to refuse.
- *CUE-authored entries.* ADR-018 rejected CUE as an authoring surface; the registries
  already live in Go and JSON where their owners work.
- *An MCP tool for support queries.* Law 4; the CLI and the generated doc answer it.
- *Client support from the descriptors' `VerifiedAgainst` string alone.* It is authored;
  a local live check (`fathom harness verify`) writes the reading it must agree with.

**Consequences.**
- New: `internal/support`, `fathom support`, `fathom harness verify`, `schema/support/`,
  `docs/plans/support.targets.json`, `docs/bench/readings/support/`, the readings ledger,
  `docs/support.md`, the `/support` console page.
- Changed: LB-F17 and LB-M6-M1..M3 point at `docs/support.md`; `docs/languages.md` is
  removed; `indexbench lang-oracle` appends to the ledger.
- Claude Code and Codex get client readings from existing live tests; Cursor, Copilot and
  Gemini render `tolerated` until verified.
- Compatibility surface grows by `fathom.support/v1` and the targets file shape.

**Revisit when.**
- A kind needs a state the closed vocabulary cannot express (add it to the schema with a
  derivation rule, never a hand-set status).
- Embedded grammars reach 36 MiB (90% of the cap): the packs deferral's trigger fires.
- The closure test is bypassed or loosened to land a registry entry without a target.

## ADR-055: The feature map is fathom's; review stays a family, not a merge (2026-09-28)

**Status.** Accepted 2026-09-28. Owner decision memo of 2026-09-28 (the owner delegated the
call). Inputs: the owner's questions (the feature scorecard as a fathom feature, overrides,
specs as the source, what maps to what, and whether fathom should become the code review tool
and absorb the review kit); the owner's Feature Scorecard (86
features with owner verdicts, 2026-09-27; summarized in `docs/assessments/2026-09-27-feature-scorecard.md`); the review kit (an adopting platform's review tool) and its fathom uplift brief. Vision:
`docs/vision/39-feature-map-and-review.md`. Design: `docs/design/feature-map.md`. Plan:
`docs/plans/feature-map.md` (FM-, wave 5). Goal G26. Extends ADR-040 (findings loop authority
boundary), ADR-044 (inventory keys), ADR-050 (system graph contract keys), ADR-053 (surface
reckoning), ADR-054 (support matrix as a projection, never a hand-kept status list).

**Context.** The review kit already covers standards authored as CUE catalogs, readiness readings,
dispositions, admission with live forge approval, signed execution, system/security/practice
reviews, and a hosted view, by explicit design working with no fathom installed.
Fathom's own invariant (ADR-040) is that it never approves, disputes, tailors or closes a
finding; the review kit stays the organizational record. The owner's instinct that review is
superpowered by fathom is right — fathom is the only tool holding the joined evidence (usage,
proof, tests, bench readings, cost) a review verdict needs — but that does not by itself argue
for one codebase.

**Decision.**
1. *The feature map is a fathom feature (D1), computed and evidence-bound.* A feature is a
   named capability anchored to surface keys (`cli:`, `mcp:`, `route:`, `rpc:`, `page:`, public
   API symbols; ADR-044/050 keys). Source of truth: an authored `docs/features.md`
   (plan-grammar-style rows: id, name, keys, owner, cited ADR/spec) plus auto-proposed
   candidates from the surface inventory; unmapped keys are reported by a closure check (like
   ADR-054). Fathom never decides the verdict.
2. *Every fact per feature is a join, never a new engine* (the join rule, ADR-051 decision 1):
   code reached, specs/plan rows citing it (proven/open/regressed), ADRs, tests and live
   certificates with risk-weighted coverage (T1/T2), usage where a source exists (fathom's call
   and hook logs; for a service, an imported access-log or analytics count file as evidence,
   otherwise "unknown", never guessed), cost and debt interest (U1/U2 per feature), churn,
   owners (CODEOWNERS + history), docs linked (KR), flags and config read (env:/config:),
   dependencies (pkg:), incidents citing it.
3. *Implementation health is a published rule table*, the same shape as the risk band (CX-2):
   the strongest matched factor wins, never a summed opaque score, every reason cited with its
   evidence. Value needs usage or a human; where no usage source exists it shows "not measured".
4. *Verdicts (keep, improve, merge, ditch)* are authored by a human as a cited claim in the
   features file, or proposed by the decision port as a proposal only, calibrated against the
   owner's 86 labeled verdicts of 2026-09-27 (agreement bar at least 0.8 at n at least 3, else
   the proposal path is dropped). Never auto-applied; a ditch proposal flows into the
   surface-reckoning pattern (callers proof, re-anchor or refuse the citing rows), never a
   direct delete.
5. *Overrides and criteria are a Standard*, which is the review kit's job (a `product-portfolio`
   catalog). Fathom's local fallback is a small `.fathom/features.cue` rule table, the same
   shape as the risk table, with defaults in the binary. The spec standard is the source:
   `docs/features.md` rows use plan grammar v2 anchors, and ADRs stay the generic spec that
   features cite.
6. *Surfaces:* `fathom features [--json]`, a console page (value x implementation scatter with
   verdict shapes, a filterable table, an underused list, a ditch list), and an artifact-style
   export. The Feature Scorecard artifact becomes the first reading this reproduces.
7. *Do not merge the review kit into fathom now (D3). One family, two tools, one contract.* Into
   fathom (code-grounded, per change, computed): the change risk receipt (U7), SARIF and
   checks, the feature map, conservation, certification facts, the architecture drift radar
   (U11); `fathom review` is the code-review surface. Stays in the review kit (organizational
   assurance): standards and catalogs, requirement severity, dispositions (dispute, accept,
   tailor), admission with live forge approval, signed execution, and the non-code domains
   (infra, ops, well-architected, security posture, economics, practice, org controls) plus
   its hosted view.
8. *Instead of merging:* (a) a versioned evidence contract (the uplift brief's first ask) so every
   fathom lane the review kit consumes is stable and receipted; (b) the review kit's own code-parsing
   may optionally consume fathom when present, keeping its standalone path; (c) the review kit's
   concern packs reach the edit through the findings outbox (amended 2026-10-10, ADR-067: no
   compiler to obligations exists, see the amendment below); (d) a
   family bundle: one installer and one plugin that installs fathom plus the review kit, shared
   naming, shared licence (FSL). The review kit's
   eventual move into its own repository beside fathom is a decided future, not built now (the
   owner, 2026-09-28 — see Consequences).
9. *Sequencing.* After `docs/plans/system-graph.md#SG-2` (contract-key storage) and
   work-intelligence's U1/U2 rows; plan prefix FM-, wave 5. Measurement: re-derive fathom's own
   86-feature scorecard; evidence columns match the hand-built one on at least 90% of cells;
   verdict proposals at least 0.8 agreement or dropped.

**Alternatives rejected.**
- *Merge the review kit into fathom outright.* Authority: fathom's invariant and ADR-040 say
  fathom never approves or closes; admission and dispositions are authority by design. Hosted
  and org features conflict with fathom's non-goals and tenancy. The review kit's independence rule
  (works with no fathom) is what lets an organization adopt it without the index. Scope: fathom
  is shrinking its surface (ADR-053); absorbing roughly 170 Go files of a different domain
  undoes that. The valuable part of a merge — one install, one experience — is a distribution
  problem solvable without merging code.
- *A hand-maintained feature list.* Drifts within weeks like every hand-kept status table has
  (ADR-054's precedent).
- *Fathom deciding or auto-applying a verdict.* The same authority boundary (ADR-040) and the
  refusal of a model deciding done (ADR-049 decision 12).

**Consequences.**
- New: `internal/featuremap`, `docs/features.md` (authored, outside `docs/plans/`), a
  `.fathom/features.cue` local fallback, the `fathom features` verb, the console Features page,
  an artifact-style export, plan `docs/plans/feature-map.md` (FM-).
- The review kit gains a versioned evidence contract to consume (its uplift brief's first ask); its
  concern packs reach the edit through the findings outbox import (amended 2026-10-10, ADR-067).
- `docs/intent/futures.md` gains two entries: "the review kit merge into fathom" (contingent on
  this record's Revisit-when below) and "the review kit in its own repo beside fathom" — the
  owner answered 2026-09-28 that this is where the review kit eventually lands, but not now:
  recorded as a decided future (confidence likely, horizon later), not an open question.
- `docs/intent/scope.md` gains goal G26, gated on the feature-map measurement instrument
  (`fathom plans status`).

**Revisit when.**
- At least 70% of the review kit's requirements evaluated in a quarter depend on a fathom evidence
  lane.
- At least 5 adopters exist and every one installs both fathom and the review kit.
- The evidence contract takes more than 3 breaking changes in a quarter (the seam costs more
  than it saves).
- The owner decides to sell one product (then bundle first, merge code last).

**Amended 2026-09-29 (owner decision, recorded with ADR-056): model verdict proposals are deferred, not refused.**
Decision 4's second path, a verdict proposed by the decision port, is switched off until it is earned. Verdicts
stay human: an authored, cited claim in `docs/features.md`. Model proposals return only after J0
(`docs/plans/judged-predicates.md` JP-M1) reads PASS and a calibration against the owner's 86 labeled verdicts of
2026-09-27 reaches the bar (agreement of at least 0.8 at n of at least 3). The plan rows FM-10 (the proposal),
FM-11 (a ditch proposal routes into the surface-reckoning pattern) and FM-M2 (the calibration reading) in
`docs/plans/feature-map.md` are `[-]` deferred with that trigger, and G26's done-when no longer waits on FM-M2.
Everything else in this record stands: a ditch proposal never auto-applies, and fathom never decides or applies a
verdict. ADR-056's research pass had first read the path as refused because 86 labels over four classes look
too few for the bar and a model "ditch" could anchor the decision ADR-053 requires to be evidence-driven; the
owner kept the option open instead, so the calibration decides. Future F51.

**Amendment (2026-10-10, ADR-067).** Decision 8(c) and the Consequences bullet that repeated it are corrected. No
compiler from the review kit's concern packs to fathom obligations exists in either repository. A pack's findings reach
the edit through the findings outbox import (ADR-040). A kit's guards and formats may ride tech packs once ADR-061 is
accepted. A resource-shaped rule stays the policy kit's (the review kit's resource-rule boundary, ADR-063 O11), so no
tech pack carries one. The compiler is not built until a pack consumer exists (P20).

## ADR-056: Judgment at the port, proof first: level 10 through fathom, optional per site, measured before it is built (2026-09-29)

**Status.** Accepted 2026-09-29. Owner directive of 2026-09-29: use level 10 of the ten-levels series (agentic Jev)
powerfully in fathom while keeping Jev optional, and land every decision from the research pass in the durable
records. Inputs: the design brief (five centerpieces, two designs, nineteen ideas, ten findings), an invariants
critic, a cost critic, the owner-architect notes of 2026-09-29 (binding where they apply), and the public level 10
source. Amends ADR-042 (decisions 3 and 5 gain a category and a per-site opt-in; I14's enumerated list widens) and
reads ADR-046, ADR-049 (decisions 2 and 7), ADR-053 and ADR-055 as constraints. Vision:
`docs/vision/40-judgment-and-exploration-maps.md`. Designs: `docs/design/judgment-foundations.md`,
`docs/design/test-run-hook.md`, `docs/design/judged-predicates.md`, `docs/design/judged-telemetry.md`,
`docs/design/exploration-maps.md`, `docs/design/carry-across.md`, `docs/design/work-signals.md`. Plans:
`docs/plans/judgment-foundations.md` (JF-), `docs/plans/test-run-hook.md` (TR-), `docs/plans/judged-predicates.md`
(JP-), `docs/plans/judged-telemetry.md` (JT-), `docs/plans/exploration-maps.md` (XM-), `docs/plans/carry-across.md`
(CA-), `docs/plans/work-signals.md` (WS-). Goals G27 to G32. Principle P24, invariants I60 to I62, futures F34 to
F51, questions Q31 to Q33. Amended the same day by the owner's decision on feature-map verdict proposals
(decision 13 no longer refuses them: deferred, futures F51; ADR-055 decision 4 carries the dated amendment).
Amended 2026-10-16 by ADR-071: decision 13's refusal of output rewriting by fathom no longer covers readouts' view
of a successful Bash result (ADR-071 decisions 2 and 3: lossless by default, lossy only with a recovery and a
receipt); command execution by fathom stays refused.

**Context.** Level 10 gives the agent one tool that runs a command, assembles one state and asks a fast typed model
the agent's own questions, hiding the output from the agent. Fathom already has the decision port (ADR-042), a
`typesafe` provider, and a call log that shows the tools an agent must choose to call die (about 98k MCP calls:
localize 40, test_impact 103, discoveries 13) while hooks and threads survive. Nobody has measured a typed
judgment model's accuracy on code. Four facts shaped the answer: most of what level 10 asks has an exact answer
fathom computes with no model; the `route` site failed calibration (45.7 percent right at confidence 0.9 or more,
non-monotonic); a site added the usual way switches on in every repository that sets a provider; and the
rule-outcome events governance learning reads measure scope persistence, not compliance.

**Decision.**
1. *The decision-model bet (principle P24).* Fast, cheap typed-judgment models (Jev is the first) will keep
   improving in accuracy, calibration, price and latency, and fathom rides that curve without redesign. Boundary:
   judgment never replaces proof for anything fathom can compute, and a model answer is never a receipt a stranger
   can re-derive, however good the model becomes. Five rules. (1) Every judgment is a typed decision-port site
   (schema plus provider: none, llm, typesafe or a future one), never an ad hoc model call. (2) Every site owns an
   adjudicated calibration set that grows (sampled judged telemetry plus one-key human verdicts), and `fathom
   decide calibrate --provider X` re-grades every site, so adopting a better model is a measurement and not a
   redesign (JF-12). (3) Features improve monotonically: deterministic with provider none, judgment used only in
   the confidence bands where calibration has passed, bands that widen automatically as calibration improves and
   narrow when a model moves (JF-23), and no feature whose value exists only if a future model arrives. (4)
   Judgments are cached by (question template, content hash), stamped with provider and model version and kept
   apart from proof, so a better model re-grades cleanly. (5) No vendor lock-in: the port's primitives (choice,
   score, abstain) are generic and any fast model plugs in as Jev did (decision 11 closes the remaining leaks).
   Futures follow the bet: one per site, "Promote when provider X passes calibration on this site".
2. *Program rules R1 to R8.* R1 structural routing: named operators or existing tools answer every computable
   question and a model never decides what is computable. R2 new sites never enter the default site list. R3 bars
   use Wilson intervals: a calibrated hint needs 90 of 100 right at the shown confidence (ADR-044 decision 8); a
   judgment that prunes, gates or reorders a default list needs a 95 percent lower bound of at least 0.90 (the O113
   lesson); a free-form question is shown to the asking agent labeled uncalibrated and never prunes or reorders.
   R4 human labels go to one template at a time. R5 no table, durable memo, sampler queue or background judge
   before RT-M1 reads PASS (ADR-049 decision 2). R6 no new MCP tool (ADR-042 decision 5, ADR-053); exposure only
   on call-log demand from at least 5 percent of sessions, folded into an existing extended tool. R7 a judgment
   never asserts a code fact, prunes silently, sets a status or blocks, and a model never prunes on a security
   property. R8 pin the model, log the resolved model, mark a site "recalibration due" on any move.
3. *Every new decision site is opt-in per repository, even when a provider is set (this is what makes Jev optional
   per feature).* `DefaultDecide.Sites` is frozen at today's list minus `route`; `decide.OptInSites` lists
   `triage_failure`, `ask`, `explore`, `compact_advice` and the `judge_*` family; `SiteAllowed` refuses an opt-in
   site unless the repository's own `[decide] sites` names it. A missing key, a timeout, a 429 or 529, refuse mode
   or safe mode each produce one disclosed line and the deterministic path. Provider `none` stays the default and
   stays byte-identical (I42); `llm` serves the CLI and background work only; `typesafe` may serve a hook through a
   daemon endpoint. Calibration is per (site, template@version, provider, resolved model).
4. *A new category: judgments the agent directs.* ADR-042 decision 3 covered judgments fathom makes while serving.
   A judgment the agent asks for (a free-form question over spans the graph selects) is allowed as a CLI verb and a
   lazily loaded skill, shown to the asking agent as uncalibrated, and it never prunes, reorders, sets a status or
   gates. Decision 5 stands: it adds no MCP tool.
5. *I14 amendment.* The decision port may open from the daemon, or from any explicitly invoked CLI verb whose site
   is listed in `[decide] sites`; it never opens from a hook process directly (a hook reaches a daemon endpoint).
6. *Fathom's level 10 is the test-run hook, tiers 0 and 1, provider none (accepted).* On the repository's declared
   test command (PostToolUse and PostToolUseFailure of Bash) it parses the run and computes, by localize and test
   impact over the working-tree diff, the changed symbols each failing test reaches, and injects one line, nothing on
   a pass. It never rewrites output, blocks or runs a command. Opt-in behind `[hooks] test_run`, default-on only
   after its bench cell: 20 mutation-seeded test-fix tasks on a repository fathom did not write, n = 3, arms
   control, the hook and raw level 10 (bench sandbox only). Bar: at least 20 percent fewer tokens-to-green than
   control, the paired CI excludes 0, correctness not lower. Kill: the line stays off; if raw level 10 beats the
   hook, publish that. Tier 2 (a failure-kind choice, site `triage_failure`) is deferred.
7. *J0 first (accepted): a one-way kill screen.* About 1,000 spans from fathom and two open source Go repositories;
   oracle templates the index computes; a lexical baseline arm; a 150-unit residue set labeled by a frontier pass
   with the owner adjudicating every disagreement plus 20 percent; bars: direct-visible AUROC at least 0.9 and recall
   at least 0.95 at a prune rate of at least 0.5, beats the lexical baseline by 0.05, context assembly lifts
   transitive recall by 20 points, residue precision at least 0.9. Any miss, or grep tying the model, means no
   code-reading site is built (`ask`, the traversal scorer, files at scale). Alongside it, an I3 masked-plan-row
   smoke test that never counts toward SI-M4.
8. *Corrections accepted.* The rule-outcome events are renamed `still_served` and `top_changed` and every reading
   is re-labeled (they measured scope persistence, not compliance); `route` leaves the default site list (the code
   stays, SR-44's precheck stays; re-admission needs 100 replayed prompts against R3); `certify_suggest` computes
   the strength levels the evidence permits and offers the model only those; calibration is a reading per (site,
   template, provider, resolved model), not a fitted map; two design notes that assumed Jev generates text are
   corrected, and conservation's reach is stated exactly (it does not catch an expected constant edited to match
   buggy output).
9. *Experiments with named bars and kills.* (a) Carry-across after compaction: verify SessionStart(source=compact),
   read 14 days of transcripts, stop if the median compaction has under 2 re-reads or re-reads are under 10 percent
   of post-compaction reads, else A/B by session hash (re-reads down 30 percent, CI excluding 0); a pass overturns
   `cmdThreadBrief`'s deliberate silence on compact and amends I12. The compaction advisor itself is not a fathom
   feature: a hook cannot compact. (b) Exploration maps shared from planner to sub-agents, measurement first: build
   only if at least 15 percent of sub-agent reads are re-derivation, then an A/B (25 percent fewer sub-agent tokens,
   no accuracy loss, under 5 percent stale entries). Binding design: entries anchored to symbol and content hash;
   maps compose by reference as a DAG (cycles refused, depth 4), the handoff carries one id and fathom mints a
   composite of references for several; live maps and semantic layers are complementary axes (what matters for a
   purpose versus what is true or binding), live maps query layers and scope expensive columns; maps arrive through
   handoff, location-relevant hook lines, the session brief and threads, never by an agent choosing to look; no new
   default tool. (c) Stall detection: deterministic detectors folded asynchronously by the daemon (never inside a hook), checked against
   abandoned sessions and later green runs, an optional typed classification of ambiguous episodes (productive
   iteration versus stuck: sampled, calibrated against the owner's labels, never required), an advisory nudge at
   most once per episode and opt-in, A/B by session hash (kept only if episodes shorten and cost per proven weight
   point drops), stall cost in reports per session, model, harness and zone, and fathom never switches models,
   respawns or dispatches (it may write a signal an orchestrator reads). Plan rows: `docs/plans/work-signals.md`
   WS-1 to WS-7. (d) The U6 preflight model against a fitted logistic baseline (bar 0.05 held-out AUROC).
10. *Estimated weights and cost per weight point (owner, accepted).* A deterministic estimator proposes row weights
    shown beside authored weights and never overwriting them; the author accepts one with one command; a model may
    refine an estimate only after it passes calibration, and a refinement is a proposal for the author, so progress
    computed by `fathom verify` stays model-free (ADR-049 decision 7 holds). Estimates are calibrated against actual
    effort (tokens, turns and wall time per proven row) and the error is published (WS-M3). Economics show cost per
    proven weight point per model, harness and zone, keyed by agent identity (I58), on the Progress and Economics
    pages (WS-10, PE-22). Plan rows: `docs/plans/work-signals.md` WS-8 to WS-11.
11. *Hexagonal hardening of the port (owner, accepted; implemented in agentic-kit).* A generic kind name with the
    vendor term as a wire alias, adapter-declared limits, adapters in subpackages, a `Capabilities()` declaration, a
    conformance kit, composition as decorators (cascade, fallback, cache, record and replay) and a calibration
    mapping in the core. It is recorded in agentic-kit's decision-port plan (`docs/plans/decision-port.md`, section
    "Hexagonal hardening", rows DP-12 to DP-24, and its decision 0017); fathom then bumps its vendored mirror and moves
    its call sites (JF-13, JF-14, JF-24).
12. *Deferred, each on a named trigger (futures F34 to F51):* `fathom ask` (J0 passes); tier 2 `failure_kind` (at
    least 100 failing runs later green, and J0 has run); question-directed traversal (the maps A/B passes); files at
    scale (J0, RT-M1 and a named consumer's own metric); when-to-compact advice (carry-across passes and route is
    re-admitted); fitted recalibration and auto-disable (100 labels for one site, provider and model); the
    judged-telemetry sampler, queue, background judge and table (RT-M1 PASS, plus the owner's call to unfreeze
    assess or supersede it); guard proposals from relabeled rule outcomes; MCP exposure of test-run or ask output
    (5 percent of sessions); a `--plan-only` export (a named consumer); map set algebra; ADR-to-rule pair
    judgments, doc-drift triage, an injection screen, skill suggestion, friction classification and product feedback
    (each its own trigger); durable live maps (F50); and model proposals for feature-map verdicts (F51: the owner
    decided 2026-09-29 that this is deferred, not refused, and verdicts stay human until J0 passes and a
    calibration against the owner's 86 labeled verdicts reaches the bar; FM-10, FM-11 and FM-M2 in
    `docs/plans/feature-map.md` are `[-]` deferred with that trigger). Graduating a judged template to claims at tier
    ai-derived needs its own ADR promoting F7.
13. *Refused.* A public `fathom triage` verb as the delivery, and `ask`'s computable-operator grammar as a new verb
    (tools agents must choose to call die and the operators duplicate existing tools); judged rule compliance now
    (contradicts governance-learning section 11 and ADR-049 decision 7, and no labels exist); Jev for answer
    usefulness, config custodian proposals and product digests (joins over structured events, and narrative is a
    lens, P14); computable labels as model work (generated files, config versus code, public API, ownership, I/O
    reach, TODO admission); model-judged security properties as a served signal (X6, ADR-051); a Stop-hook
    completion check judged by a model; commit classification; model inputs to the risk band; model gates on
    destructive commands or secret writes (the harness owns them, P11); generated text from Jev; output rewriting and
    command execution by fathom; a judged-telemetry lane parallel to assess.
14. *Labels and spend.* The one labeled template is `failure_kind`; J0's residue set (50 to 80 owner labels, once)
    is the only other human labeling; labels arrive in batches of ten through the one-key verdict with provenance
    (human, frontier, computed). Bench spend in order: J0 plus I3 (about $0.25 and 1 to 2 days), the level 10 cell
    ($90 to $360), transcript readings ($0), the `ask` and traversal benches only after their triggers ($110 to
    $720). Provider spend is under $1 across all of it.

**Alternatives rejected.**
- *Port level 10 as is: a tool the agent calls, with fathom running the command.* The agent must choose to call
  it, and fathom does not run commands or rewrite output; the exact questions have exact answers.
- *Let a model route computable versus judged questions.* The `route` site failed at exactly that shape.
- *Ship the whole judged-telemetry loop now.* Labels, not tokens, are scarce; the loop needs a table and a worker
  that RT-M1 blocks, and a parallel lane would rebuild assess's consent and spend isolation.
- *Record every judgment as a claim.* ADR-042 rejected it; judgments stay in a memo until a template graduates.
- *A fitted calibration map now.* It cannot repair a non-monotonic failure and a fit at n near 100 is noise.
- *Make `typesafe` a default provider, or leave new sites on whenever a provider is set.* It breaks optionality
  per feature.

**Consequences.**
- Seven plans, seven design documents, vision 40, goals G27 to G32, principle P24, invariants I60 to I62 (I14
  amended), questions Q31 to Q33, futures F34 to F51, a dated amendment line on ADR-042 and another on ADR-055
  (verdict proposals deferred, not refused).
- Code follows through JF, TR, JP, JT, XM, CA and WS rows, each gated by `fathom verify`; nothing here is built
  by this record.
- The tool count is unchanged; the default surface stays at eight tools (ADR-053).
- A judgment is labeled with its tier and calibration state wherever it is shown, and every removed row is listed.

**Revisit when.**
- The J0 reading lands: a kill closes `ask`, the traversal scorer and files at scale; a pass opens F34.
- The level 10 cell reads: arm B misses the 20 percent bar (the hook stays off) or raw level 10 beats it (publish
  and consider tier 2 sooner).
- Any site's calibration reading clears or fails R3's bars at n of at least 100 (open or drop that template).
- RT-M1 reads PASS (the memo, the sampler and files at scale may be reconsidered).
- A site is found on by default when a provider is set (the opt-in guard leaked).
- The maps re-derivation reading or the carry-across Reading 0 lands (build or stop).
- Hook or CLI use reaches 5 percent of sessions (MCP exposure).
- The provider situation changes: Jev signups were paused on 2026-09-22 and its OpenRouter access is alpha; the
  design assumes nothing depends on it, and a withdrawal only removes an optional provider.

**Amended 2026-10-16 (ADR-073).** Decision 3: the session sites `readout_mode` and `compact_advice` are opted in by
the user-only `[decide] session_sites`, not the repository's list. Decision 7: for `ask`'s judged column only, the
stage-0 gate `docs/plans/agentic-decisions.md` EXP-M4 stands in J0's place (a template at least 0.9 accurate in a
probability band holding at least 50% of its items, beating the lexical baseline); J0 stays the gate of the traversal
scorer, files at scale, any pruning template and the 40-handlers cell. Decision 12: `fathom ask` is promoted in part,
its spine at provider `none` (F34). Decision 14: this program's provider ceiling is the owner's $10 for Jev on
OpenRouter (stage 0 at most $2, stage 1 at most $8 on its gate), and E2's labels are frontier provenance. **Revisit
when** ADR-073's triggers fire.

## ADR-057: Served is not kept: a lost pin is a fact about the change (2026-09-29)

**Status.** Accepted 2026-09-29. Decisions 1 to 9 by the owner: the commit pin line in record mode (PR-1 to PR-7), the two ledger fixes that ride SR-61 (PR-10, PR-11), and JF-1 landing alone as the O120 fix. PR-8, that a silent pin loss blocks at pre-push, accepted the same day by the owner-architect and confirmed by the owner the same day (Q34 answered; the `PR-8 decision.` line below). Inputs: the serve-time promises design after two critics (one on value, one on cost), the `test_ran` base-rate reading (`docs/bench/readings/served-not-kept/test-ran-base-rate-2026-09-29.md`), pilot 8's i28 and i19 trials, and CV-M1 and CV-M2. Reads ADR-038, ADR-044, ADR-049 decision 9, ADR-053 and ADR-056 as constraints. Design: `docs/design/served-not-kept.md`. Plan: `docs/plans/served-not-kept.md` (PR-). Goal G33. Futures F53 and F54. Questions Q34 and Q32 (extended).

**Context.** Fathom measures whether it served a rule and never whether the rule was kept. In the second guards pilot the rule for task i28 was served before the edit in both trials, and both trials violated it: each rewrote or renamed the test that pinned the rule, after which `go test -run` on the old name matched nothing and reported `ok`. A first design answered with a promise system (an open promise set, ledger schema 2, a check registry, waivers, edit, turn and commit deadlines, five states, a reclassification of rule effectiveness, Jev annotations on prose promises). Two critics showed it was about ten times too big for what can be measured: in production every rule a per-edit check could evaluate is already denied before the edit (ADR-038; 8 denials in 15 days, all in the bench, and 2 of 837 pre-edit guard payloads from Claude Code on this repository); the guard evaluators are fragment-tuned and misfire on existing content (45 of 366 non-test `cmd/fathom` files fail `workspace_output` when checked whole) or read kept vacuously for an advisory rule; `test_ran` has an 85 to 94 percent base rate on code scopes and a false-kept hole on `[no tests to run]`; a per-edit pin check reads a moved test as deleted; and the rule-outcome ledger has never held a row. The one gap left is the pin. CV-M1 flagged both i28 trials it replayed as `deleted`, and CV-M2 found 0 false losses in 50 finished commits. *Corrected 2026-09-29 (O160):* CV-M1's replayed cells are the 2026-09-21 round's `guards-fathom-r2`, not pilot 8's, as CV-M1 had labeled them; its measurements stand, and pilot 8's own i28 grades are its reading's.

**Decision.**
1. *Three placement questions, in order.* Is there a deterministic check (if not, the rule is advice: serve it, do not promise it, count it as unmeasured and never as ignored)? What is the earliest moment the check sees everything it needs (the proposed edit for a fragment, where it denies; the commit for a rule that spans files; the end of the turn only if measurement shows a gap)? Can the agent still act at that moment (if yes, one line: a failed fact with a location; if not, a record or a gate, never feedback)?
2. *The corrected ladder.* Fragment-checkable rules go from advise straight to deny. Whole-change rules go from advise to the commit line to the pre-push gate. There is no permanent middle rung of "advise, then check after": ADR-038 and SR-45 say a checkable rule denies.
3. *The pinned test is the bridge from prose to a check.* A prose rule that names its test becomes checkable by protecting that test. The trigger is the source that already governs (an invariant's test column, a `// certifies:` marker, a `tests/*.cue` manifest entry, a scope evidence line, a guard's `done needs:`). No new trigger language, and promises are never parsed from agent prose.
4. *The commit pin line.* On a `git commit` seen by PostToolUse(Bash) the hook reads the sha from git's own `[branch sha]` summary line (no summary line, no check), runs `integrity.Check` from the parent to the commit over the changed Go files with the CV-7 guarded set and no reach (a hook opens no store), and adds one line per lost pin, at most three per commit. Loss kinds: `deleted`, `renamed`, `weakened`, `skipped`, `golden_changed`, `marker_moved`; `edited` is silent (ADR-056 decision 8). The check keeps no state; one `git cat-file --batch` process reads the blobs; a 250 ms sub-budget inside the hook's deadline (I53), and on a miss it skips silently and its beat says `skipped`, never kept. One `pin` beat per checked commit goes into `hooks.jsonl` with no source text. `[hooks] pin_check = off | record | feedback`, default `record` until PR-M1 passes; `off` and `record` leave the payload byte-identical; Claude Code first, other harnesses record-only until PR-V1. The line is under 240 bytes, a fact with a location and never the rule text, never a description of the detector and never a waiver hint; silent when nothing is lost; it notes when the same commit edits the source that names the pin. It runs whether or not the rule was served: a lost pin is a fact about the diff.
5. *Jev, weighed.* Jev never resolves kept or broken (R7, I62; judged compliance is refused, ADR-056 decision 13, and a hook never opens the port, I14). Its only credible role is upstream: `propose_check`, a typed choice over the closed check kinds for a prose rule, accepted by a human (F53, deferred; about 21 labeled rules against a bar of 50). With provider none, the default, everything here runs unchanged.
6. *Experiments with kill criteria.* PR-M0, a $0 replay of the guards-pilot 6 and 8 diffs through the check, before PR-3 is built. PR-M1, 30 days of record mode on owner traffic with the owner adjudicating every fire. PR-M2, the bench: the enforced-arm rerun ADR-038 still owes plus the pin line in feedback mode against the same config with the line off, oracle-graded, 5 trials per task per arm (Fisher two-sided p of about 0.02 for a drop from 8 of 10 to 2 of 10), about 40 cells and about $76, which needs the owner's approval (`docs/intent/autonomy.md`). Kill criteria K1 to K9 are in the design.
7. *Deferred, each on a named trigger (PR-D1 to PR-D10):* `test_ran`; a one-shot Stop block for turn-end feedback; `enforce: warn`; `fathom claim waive` with a review receipt; the open set, ledger schema 2 and a check registry; the GL-11 reclassification; `propose_check` (F53); orchestrator constraints on sub-agents (F54); unserved scanning as a receipt-only counter; per-agent keeping tables keyed by agent identity (I58).
8. *Refused (PR-X1 to PR-X11):* a model setting kept or broken; a bypass or waiver command inside the line; turn-end lines delivered on the next prompt; whole-file evaluation of fragment checks after each edit; a per-edit single-file pin check; `denied_retry`, `doc_touched` and `verify_row` promise rows; automatic suppression of a rule's checks at a waiver rate; moving the thread evaluators into a shared registry; promises parsed from agent prose; a new MCP tool or top-level verb; a pin inferred from test reach, a blast-radius trailer or nearby tests rather than named by a governing source (precision over coverage).
9. *Two ledger fixes and one rename.* The enforce deny path writes `blocked` to the rule-outcome ledger (PR-10), and a rule served by the pre hook still writes its `served` row on the paired post call (PR-11); both need SR-61's writer deployed. JF-1 lands alone and drops its clause that keeps `violated` "for a rule with a checkable condition": the tracker evaluates no check, checkable rules deny and record `blocked`, and pin losses have their own beat, so the name would have no writer and would invite O120 back (O120 carries the addendum).

**PR-8 decision.** accepted 2026-09-29 by the owner-architect and confirmed by the owner the same day (Q34): add `fathom conserve --strict-plane integrity`, exiting 1 only on a silent loss (the lost test is still named by its source at head; a pin retired on purpose, whose naming source was edited in the same range, is printed and does not fail), and have lefthook's `refactor-conserve` use it (PR-9). Evidence: CV-M1 flagged both i28 trials, CV-M2 found 0 false losses in 50 commits. It changes the advisory-only pre-push doctrine (`coding-agent-excellence.md` section 5.3) for the integrity plane only, and only for a loss whose naming source still names the test at head. Nothing blocks until PR-9 is built and proven.

**K4 fired (2026-09-29, O161).** PR-M0's replay found that 3 of the 5 oracle-violating i28 cells (guards-fathom-r1 control t1, guards-fathom-r2 control t2 and full t1) also rewrote I28's row to name their new test, so PR-9 read each as a retired pin and blocked 2 of 5; none added a decision naming the lost test (the r2 ADR-025 amendments name `BackendForPath`, the r1 cells only their own plan rows). The third Revisit-when clause's response is taken: incident INC-26, and PR-12 exempts a retirement at pre-push only when a line added in the range names the lost test in a decision record (`ADR.md`, `docs/adr/**`, `docs/intent/decisions/**`) or on a dated decision line (an ISO date and decision, decided, retire, retired or retires) in any changed file, never under `docs/plans/**`. On the same replay PR-12 blocks 5 of 5 and passes the clean cell; over the last 50 guarded commits of main it found no retirement, so it blocks nothing PR-9 passed (`docs/bench/readings/served-not-kept/pr-m0-replay.md`, addendum). The Revisit-when clauses stand.

**Alternatives rejected.**
- *The first design (PK-): the open promise set, ledger schema 2, the check registry, waivers, deadlines, five states, the GL-11 reclassification and Jev annotations on prose promises.* Every checkable per-edit rule already denies, `test_ran` has no headroom, a per-edit pin check misreads a moved test, and the ledger it would feed has never held a row. Its framing survives; its build does not.
- *`test_ran` at the turn deadline.* 85 to 94 percent base rate on code scopes (404 transcript and guard pairs), a false-kept hole on `[no tests to run]`, doc-scope tests that cannot be affected, and pre-push already runs every test.
- *A per-edit, single-file pin check, or the fragment evaluators over the whole file.* A moved test reads as deleted; fragment-tuned checks misfire on existing content.
- *A waiver or bypass in the line.* In i28 the agent took the cheapest exit; a sanctioned bypass beside the fact becomes the new cheapest exit.
- *A model judging compliance.* R7, I62 and ADR-056 decision 13.
- *Feedback delivered on the next prompt, or after the push.* It arrives after the agent reported done, which is the served-but-ignored channel again.

**Consequences.**
- New: `docs/design/served-not-kept.md`, `docs/plans/served-not-kept.md` (PR-; PR-8 decided, every build row open), goal G33 (a bet), futures F53 and F54, question Q34 and an extension of Q32 (PR-V1 to PR-V3), a bench reading (`docs/bench/readings/served-not-kept/test-ran-base-rate-2026-09-29.md`), observation O123, the vocabulary pin loss in `docs/intent/domain.md`, and PR-M2's spend line in `docs/intent/autonomy.md`.
- Nothing is built by this record. The tool count is unchanged (no new tool or verb); the one new config key is documented and given a CHANGELOG line when PR-6 lands.
- JF-1's text changes as decision 9 says; O120 carries the addendum.
- The pattern is project-agnostic and goes to agentic-kit's guidance ("Served is not kept: the promise pattern for agent harnesses").

**Revisit when.**
- PR-M0, PR-M1 or PR-M2 reads (K1 to K5 and K9 decide what stays).
- Any false block or a false fire is adjudicated by the owner (name the loss kind).
- An agent retires a pin by editing its source with no decision cite (K4): file an incident and require the cite for the pre-push exemption.
- Fewer than 20 pin checks a week on registered roots (K6): nothing deferred is built on volume grounds.
- PR-V1, PR-V2 or PR-V3 reads (non-Claude harnesses, what a Stop block does, sub-agent `agent_id`).
- The owner reverses PR-8: record the rejection on the `PR-8 decision.` line, reopen Q34 and mark PR-9 refused.

## ADR-058: Incident maps are committed declarations, not a map kind; the suspect list comes first; outside systems are reached by link and typed parameter, never by fathom (2026-09-29)

**Status.** Accepted 2026-09-29 as a direction, with the build deferred behind measured stages. Owner request of
2026-09-29: capture the incident-map idea durably, in particular pre-shaping incident knowledge before an incident and
a kind separate from live maps, and analyze connections to other data sources and CLI commands, with the
implementation deferred. The owner endorsed pre-shaping and the separate kind. The dispositions on outward connection
below (links and typed parameters accepted for the design, probes deferred, attach and connectors refused) are the
analysis's recommendation, recorded with reopen triggers and open to the owner's revision. Amends section 3c of
`docs/design/exploration-maps.md` and wave 4 of `docs/plans/exploration-maps.md` (XM-26 to XM-30, XM-M6 and XM-M7
move, their ids stay reserved) and reads ADR-056 as a constraint. Design: `docs/design/incident-maps.md`. Plan:
`docs/plans/incident-maps.md` (IM-). Futures F56 and F57. Numbered 058 because ADR-057 (served is not kept) and futures F53 to F55 were
recorded first.

**Context.** Section 3c made incident maps a kind of live map, gated on live maps (XM-D1, whose trigger is XM-M2 and
RT-M1). Two reviews of the first draft (an invariants critic and an SRE and security critic) found: the map model's
machinery is unused by a static footprint, so calling it a map only escaped F50's gate; XM-M2 (sub-agent handoff
tokens) gated incident maps only to work around plan-grammar defect G2-6; probes, MCP next queries and attach were a
command runner and a connector in effect, with no meter that could ever kill them; and the stored commit table is
the wrong source for a suspect list (500 commits of HEAD, author dates, no merge files, no renames). Call-log
evidence says pull-shaped features die here (`localize` 40 of about 98k calls, discoveries 13, anchored memory 0, the
`history` tool removed at 0 calls), while hooks and forced channels survive. Rare use is an incident map's success
state, so a usage kill clock is wrong for it and readiness is the liveness measure. The practice evidence is modest
and cited in the design: change is the first suspect, correlation is not cause, and prepared playbooks rot.

**Decision.**
1. *The kind.* An incident map is a declaration in the file .fathom/incidents.cue (not yet created), committed beside
   `.fathom/guard.cue`, reviewed in a PR and readable when fathom is down: symptoms (alert names, error literals), a
   footprint (symbols, paths, contract keys), a window (a duration or `since_tag`), an in-repository runbook path,
   links, and authored `blind_spots`. It is not a member of the map family and has no `map` verb; it may later name
   a live map as its `scope` (IM-D4). Users still call it an incident map.
2. *The core facet is the suspect list, computed and never stored.* At request time, from a bounded read-only git
   read through `internal/gitro` (committer dates, first-parent landing order, merge files, renames, a scan cap with
   the remainder counted, a timeout, reverts and bulk commits marked, a shallow clone named as a lower bound), with no
   new table (this resolves the RT-M1 collision: R5 holds). Rows carry no author field (I58). The stored 500-commit
   horizon is not used. Two defects in shipped code found on the way are fixed independently (IM-F1: the CODEOWNERS
   matcher misroutes leading-slash and any-depth patterns; IM-F2: gitro must set `GIT_NO_LAZY_FETCH=1` and
   `GIT_TERMINAL_PROMPT=0`).
3. *The answer never claims more than its inputs.* Every facet reads a value, "checked, none", or "not computed:
   reason" (I38, I44). The change facet is always titled "git-visible changes to this repo only, not cause" and
   prints the declaration's blind spots. With no matching declaration, the unprepared view over the seed files is
   the floor and works with no pre-shaping. Contributor-controlled text (commit subjects, finding quotes, pasted
   errors) is stripped, capped, labeled untrusted and never enters the hook line. Facets use only `point` and
   `index` work, are admitted separately (I49), and the latency target is cold, not warm (IM-M5).
4. *Outward connection in v1 is by link and by typed parameter.* Links are rendered, show their host, and are never
   fetched (I56): `https` only, no userinfo, no token-named query keys, window placeholders on any host, commit and
   key placeholders only on configured link hosts. A `--deployed <sha>` (and `--previous`) parameter, filled by the
   agent or human from their own deploy tool, turns the time window into the deployed range; `since_tag` covers
   release trains. No credential, no fetch, no egress path is added by fathom.
5. *Probes (command templates) and MCP next queries are deferred (IM-D1, IM-D2; F57), not refused.* They are a
   command runner in effect while bypass-permissions mode exists, they have no meter, and they duplicate runbooks.
   Promotion needs all of: an inject-only PostToolUse(Bash) sensor that can match a run to a rendered probe (after Q32
   answers how exit codes arrive), a consumer whose runbooks lack the commands, and, for next queries, a portable
   server identity. The rendering contract a promoted probe must meet (argv only, a verb-and-flag allowlist, always
   refused shells and credential or endpoint redirection, bound-value character limits, pinned targets, `empty_means`
   only on exit 0) is recorded in the design so the analysis is not lost.
6. *Refused.* Fathom-side connectors that call ops systems (IM-X1); attach, meaning external tools push deploy, flag
   or alert events into fathom, because it is a connector with the call moved out (IM-X2, with a reopen trigger
   below); fathom executing a probe, fetching a link or calling another MCP server (IM-X3); a command center's
   accretion: drills and drill receipts as product state, a last-drill time, a deploy, flag and alert timeline, an
   incident-tool export (IM-X4); a map-family kind (IM-X5); committers as owners (IM-X6); remote or fetched
   declarations, environment- or keychain-bound values, and a static `bind` copying indexed facts (IM-X7); hook
   auto-run, a change facet presented as complete, or a missing pointer presented as no map (IM-X8); a typed model
   naming a cause, picking the match, judging runtime data, setting severity or proposing mitigation (IM-X9); and the
   unqualified claim that the incident path has no egress, because the answer reaches the model provider through
   the agent (IM-X10).
7. *Delivery is by configuration (P16), with no new tool.* `localize` gains an incident section and optional
   `deployed` and `previous` arguments; a prompt-hook line names the window's commit count (stage 1) and the matched
   declaration (stage 2), once per session, inside I35, silent on failure, with the stanza saying silence is not
   evidence; one CLI verb (`fathom incident`, name open) serves the human path and, with `--offline`, the
   daemon-down path; a doctor row summarizes readiness. The default surface stays at eight tools (ADR-053).
8. *Readiness is facts, never grades.* Anchors resolve; a non-wildcard owner exists for the footprint and for the
   declaration file; the runbook's age against the footprint's churn (the computable proxy for rot); URL-only runbooks
   and unchecked symptoms read unverifiable; symptom collisions are listed. A degrading declaration is flagged, never
   deleted, and fathom never edits the file (P15).
9. *The gate changes.* XM-M2 and XM-D1 no longer gate incident maps. Stage 0 builds nothing in the product: IM-M0, a
   two-arm replay over at least 50 fast reverts in at least 3 public repositories (seed files only versus a
   mechanical or blind footprint, equal list length, the production git flags, bars fixed before the run), and
   IM-M1, the same replay over at least 10 change-caused incidents at a named consumer (IM-V1, P20). Stage 1 (the
   bounded read, the `localize` recency hop, the untrusted-text handling, the hook line) starts only when the owner
   ends the deferral and IM-M0 reads BUILD, and IM-M2 (pointer expansion at least 10 percent) keeps or cuts the
   pointer. Stage 2 (the declaration) needs IM-M2 KEEP and a named consumer. IM-M3 (the cause was in the list), IM-M4
   (a readiness gap mattered) and IM-M5 (cold p95 under 3 s, warm under 1 s) read after that. Fathom's own INC
   records cannot feed the replay or count as the consumer.
10. *Futures.* F4 is split: incident maps become F56 and probes and next queries F57, and F4 returns to precedent over
    a non-git corpus. The non-goals in `docs/intent/scope.md` (no domain connectors, no chat or incident command
    center) are unchanged and each carries a dated note that incident maps respect it. XM-D9 (a typed model orders
    the suspect list) stays deferred with its trigger re-pointed to IM-M3 and a calibration whose Wilson 95 percent
    lower bound reaches 0.90 (R3, I60, I62).
11. *A proposed invariant, not in force until stage 2 is built:* no incident path executes a command other than
    read-only git, fetches a link, or calls another MCP server; the answer uses only point and index work and names
    every facet it could not compute; the change facet always names its horizon and blind spots.

**Alternatives rejected.**
- *Incident maps as a kind of live map (the section 3c decision).* The static footprint uses none of the map
  machinery, and membership would inherit F50's gate or escape it while claiming the family.
- *Fathom-side connectors that pull deploys, flags and alerts.* Egress, credentials and vendor liability, and the
  domain-connectors, dispatch and no-hosted-backend non-goals; there is no consumer.
- *Attach (events pushed into fathom).* Fathom would still own the schema, storage, TTL, dedup and reconciliation, and
  the optional drop-file import is polling by proxy.
- *Probes and next queries now.* A command runner in effect under bypass permissions, no meter, so it could never be
  killed; the runbook already carries the commands.
- *Store a larger commit table for the suspect list.* It collides with RT-M1 and R5; a bounded request-time read
  needs no table.
- *Frequent committers as owners.* It selects humans by commit count (I58) for little value.
- *A usage kill clock on declarations.* Rare use is the success state; readiness measures liveness instead.

**Consequences.**
- One design (`docs/design/incident-maps.md`), one plan (`docs/plans/incident-maps.md`), futures F56 and F57, the
  incident rows of the exploration-maps plan moved, dated notes on F4 and on two non-goals, a pointer in vision 40
  and in the exploration-maps design; nothing here is built by this record.
- The two shipped defects (IM-F1, IM-F2) are independent bugs and may be fixed at any time.
- Code follows only through IM rows, each gated by `fathom verify`, after the readings in decision 9.
- The tool count is unchanged (ADR-053), and no new table exists before RT-M1 reads PASS.
- Reusable, project-agnostic guidance is written in the design (section 18) for agentic-kit.

**Revisit when.**
- IM-M0 or IM-M1 reads KILL or DROP (drop F56 and mark its waves refused).
- IM-M1 shows git-invisible causes at 20 percent or more of change-caused incidents that tag windows and deployed
  SHAs do not cover (reopen attach, through a new ADR with the contract recorded in the design section 6.5).
- Q32 is answered and an inject-only sensor can match a run to a rendered probe while a consumer asks for templates
  (reconsider probes, F57).
- XM-D1 ships (add the `scope` field, IM-D4).
- The domain-connectors trigger fires (an external party ships a conforming module with zero connectors from us):
  reconsider fathom-side connectors through an ADR and an I14 amendment.
- The owner ends the deferral, or a named production consumer is recorded (IM-V1).

## ADR-059: AGENTS.md is the one instruction file; a CLAUDE.md fathom meets carries only an import (2026-09-29)

**Status.** Accepted 2026-09-29 on the owner's decision of the same date ("AGENTS.md is the single instruction file in our repos; do not maintain CLAUDE.md"). **Type.** Product / architecture. This record corrects ADR-029's Claude Code descriptor data (instruction files, skills directories, `verified_against`) with no change to ADR-029's decisions; executes ADR-049's consequence "the obligations corpus widens only to files a client actually loads"; and supersedes the obligations layer's corpus note excluding AGENTS.md. Design: `docs/design/agents-md.md`. Plan: `docs/plans/agents-md.md` (AG-).

**Context.**
- *Claude Code.* Since 2.1.277 it reads AGENTS.md natively through `agents-md@builtin`. In the default `claude-md-or-agents-md` mode, a project with no `CLAUDE.md`, `.claude/CLAUDE.md` or `CLAUDE.local.md` in the working directory or any parent loads its AGENTS.md files where CLAUDE.md would load; `~/.claude/CLAUDE.md` does not count. InstructionsLoaded does not fire for an AGENTS.md loaded that way. Only `.claude/skills` is discovered. The setting is honored only in user and managed settings.
- *Codex.* It reads AGENTS.md from the root down and skills from `.agents/skills`.
- *fathom before this record.* It wrote one stanza into two files and rendered skills twice, and the in-repo copies had already drifted (`fathom-plan` differs between `.claude/skills` and `.agents/skills`). Its obligations layer compiled CLAUDE.md and excluded AGENTS.md, so converting a repository would have emptied its governing corpus silently.

**Decision.**
1. *One stanza, in AGENTS.md.* Every write path puts the stanza region in AGENTS.md only: `init` (every `--harness`, `none` included), `fleet reconcile --apply` and the console apply. For Gemini CLI, init also sets `.gemini/settings.json` `context.fileName` to AGENTS.md and GEMINI.md through the wiring engine. No path creates a CLAUDE.md.
2. *CLAUDE.md is at most an import.* The first present of `CLAUDE.md`, `.claude/CLAUDE.md` and `CLAUDE.local.md` gets one fathom-marked region whose body is the import line (`@AGENTS.md`, or `@../AGENTS.md` from `.claude/`). It gets none when an unfenced import already exists, and then fathom removes its own region there (`Region.Remove`). It also gets none when it is `AGENTS.md` itself (a link either way): it already carries the stanza, and an import written through the link would replace it.
3. *Migration rewrites the region, never the file.* An existing CLAUDE.md stanza region is rewritten in place to the import body, with the stanza written into AGENTS.md in the same apply. It carries a receipt, and `fleet undo` restores it. A drifted region blocks (law 15). fathom never deletes an adopter's CLAUDE.md.
4. *Doctor proves the path.* `stanza_present` FAILs when AGENTS.md lacks a well-formed region. It WARNs, with the remedy, when Claude Code will not load AGENTS.md: the root CLAUDE file has no import; a legacy stanza copy remains; an ancestor CLAUDE file exists; the effective setting is `claude-md` or `managed-only`; the Claude Code version is older than 2.1.277. fathom never writes the setting. `stanza_loaded` SKIPs with a named reason where no CLAUDE file exists.
5. *Instruction files are first-class wherever fathom reads them.* The obligations corpus includes AGENTS.md at the root, under `.claude/` and nested, beside CLAUDE.md; fathom-owned regions are not compiled; byte-identical twin sections compile once; probes, console guide predicates, fleet notes and benches name AGENTS.md first.
6. *One skills copy.* `.claude/skills` holds the files, and its frontmatter is held to the Agent Skills fields by test. `.agents/skills` is a wiring-owned relative link to it, written only for a harness that reads `.agents/skills` and not `.claude/skills` (Codex, Gemini CLI, the generic AGENTS.md tier, bare `--skills`). No writer writes through the link. A real `.agents/skills` with foreign entries blocks.
7. *Our repos carry AGENTS.md only:* fathom, agentic-kit and app-kit. Living citations are re-pointed; history is left as written.

**Alternatives rejected.**
- *Keep both stanzas.* Two copies to keep identical, and under the default mode the CLAUDE.md copy also suppresses AGENTS.md. The owner refused this.
- *Create an import-only CLAUDE.md in every adopter.* It restores the InstructionsLoaded evidence, but it re-adds the retired file and switches off native AGENTS.md loading.
- *Write the agents-md setting.* User-global configuration (ask-first), and project settings ignore it.
- *Keep rendering two skill copies.* They drift, and the `fathom-plan` copies here already differ.
- *Delete a CLAUDE.md that carries only fathom's import.* fathom did not create it (law 15).
- *Follow `@` imports in the obligations compile.* No measured need; not built.

**Consequences.**
- Breaking: what init and reconcile write (compatibility surface: the stanza region); `gen-claude-md` becomes `gen-agents-md` (the old name runs with a deprecation line through 0.9.x). Migration note: `docs/upgrades/0.9.0-agents-md-one-instruction-file.md`.
- Changed: the harness descriptors and the `schema/harness` mode `import` (`mirror` retired); the skills layout; the obligations corpus; doctor `stanza_present`; the claude-code pack's check kind (`agents_md_reaches_claude`).
- Restated: invariant I37 (and I34 when this repository converts); the router's sensitive-surface row; the obligations-corpus assumption in `domain.md`; the router footer (Claude Code 2.1.284); the compatibility surface in `scope.md`.
- Evidence and history: `stanza_loaded` loses harness evidence in AGENTS.md-only repos; a converted bench subject is a new corpus revision, and historical cells are unchanged.
- Kits: agentic-kit's and app-kit's own products change in their own records, and fathom mirrors them by `task sync-kit`.
- Plan row IA-3 retires as refused under this record.

**Revisit when.**
- Claude Code changes the agents-md contract: its default mode, discovery of `.agents/skills`, or InstructionsLoaded for AGENTS.md.
- Codex reads `.claude/skills`, or is shown not to follow the link (AG-OP2).
- A supported harness reads CLAUDE.md but not AGENTS.md.
- An adopter asks in writing for a CLAUDE.md-only layout.
- `stanza_loaded` SKIPs on every row of our fleet for 30 days: retire or replace the row.

**Amendment 2026-10-02 (cloud sessions).** On the owner-architect cloud-session decisions C1–C4 of 2026-10-02
(`docs/adoption/cloud-sessions.md`, plan `docs/plans/cloud-sessions.md`), decision 7 changes for this repository
only: fathom carries a root `CLAUDE.md` whose whole content is `@AGENTS.md`, and one such file beside each nested
AGENTS.md (`internal/`, `docs/`, `cmd/fathom/`, `schema/`). Why: Claude Code cloud sessions are documented to load a
repository's CLAUDE.md, and some sessions read CLAUDE files only (a version before 2.1.277, a first session after
an upgrade, the agents-md plugin disabled); the import reaches all of them. The cost, and why the nested files: a
root CLAUDE.md puts Claude Code's default `claude-md-or-agents-md` mode on CLAUDE files for the whole tree, so a
nested AGENTS.md then loads only through a CLAUDE.md beside it. The concern `one_instruction_file` moves from
`allow_import: false` to the new `import_only: true`: each CLAUDE.md is exactly the import of the AGENTS.md beside
it, every nested AGENTS.md has one once the root exists, and `.claude/CLAUDE.md` and `CLAUDE.local.md` are refused;
I34 is restated. The rest stands: the stanza lives only in AGENTS.md, no fathom write path creates a CLAUDE.md,
adopters are unchanged (the rejected alternative still applies to them), and nothing is maintained in a CLAUDE file.
**Revisit when** (added): a real cloud session shows AGENTS.md loading natively there and the owner prefers the
AGENTS.md-only layout back; or Claude Code changes how a nested AGENTS.md loads under a root CLAUDE.md.

Amendment of 2026-10-02 revoked 2026-10-17 (owner decision; Claude Code 2.1.281 and later read AGENTS.md in every session kind): this repository carries AGENTS.md only again. Accepted cost: Claude Code loads a nested AGENTS.md only on a Read-tool read (a nested CLAUDE.md also loads on Bash reads and writes), and InstructionsLoaded does not fire for a natively loaded AGENTS.md, so stanza_loaded SKIPs here; the edit hook still serves nested AGENTS.md rules.

**Note 2026-10-09 (plugin id; K12).** Claude Code 2.1.285 renamed the agents-md plugin from `agents-md@builtin`
(2.1.277 through 2.1.284) to `cc-plugin-agents-md@builtin`. Doctor reads `pluginConfigs[…].options.instructionFiles`
under both ids, the new one first, and names a settings file whose two ids disagree; the descriptor note and the
docs name both with the version boundary (AG-27). The first "Revisit when" bullet (the agents-md contract) fired on
the id alone; the default mode, `.agents/skills` discovery and InstructionsLoaded are unchanged, so the decision
stands. On the owner's K12 decision of the same date, doctor's machine-side remedies name only the native path and
never prescribe creating a root CLAUDE.md or adding an import (AG-28); the import region for a CLAUDE file that
already exists stays, and so do this repository's five `@AGENTS.md` files until one cloud session proves native
loading (the 2026-10-02 trigger, owner half fired, cloud half pending).

## ADR-060: Stewardship facts: lines, leftovers, inheritance and promises are joins fathom reports and never acts on (2026-09-30)

**Status.** Accepted 2026-09-30 for decisions 1 to 8 (the owner delegated the calls to the owner-architect); amended
2026-09-30: decision 7's ordering accepted, and decision 6's licence boundary settled as default deny (the amendment
below); amended 2026-10-01: SV-M1 read CUT, so `plans lines` loses the claims-rows and touches-rows classes (the
second amendment below). The owner's wind-down of 2026-09-30 still holds every new wave until the owner lifts it; decision 7 orders the
work after that. **Type.** Product / architecture. Inputs: the owner's six notes of 2026-09-30 (line
lifecycle, upstream drift, temporary artifacts, SRE as code, minimal vendoring, prioritization), the 2026-09-29
consolidation backup manifest (local, `workspace/`), the 2026-09-29 feature scorecard, a census of this
workstation's repositories on 2026-09-30, and fathom's own `third_party/` mirrors. Vision:
`docs/vision/41-stewardship.md`. Plan: `docs/plans/stewardship.md` (SV-). Goal G34. Invariant I63. Futures F58 and
F59. Reads ADR-049 decision 1, ADR-050 decision 4, ADR-053, ADR-055 decisions 7 and 8, and ADR-058 as constraints.

**Context.** Around the code at HEAD lie work not landed (about 230 lines in the 2026-09-29 harvest, 2 of them
valuable; 46 worktrees and 53 branches removed by hand), files nothing owns, code we did not write (fathom's binary
imports 22 of app-kit's 93 non-test Go packages and 19 of agentic-kit's 242 while `third_party/` mirrors both whole,
1,806 and 1,602 files), and what a service promises (no alert-rule, SLO-spec or dashboard file on this workstation on
2026-09-30). Tools exist for each part (git, Renovate and Dependabot, `go mod vendor`, Prometheus and Grafana, the review
kit); none knows what the code is for. `dep_drift`, which the owner's note assumed, was deleted under ADR-053
(scorecard F-18); `task vendor-check` (I15) proves a mirror equals its pin and says nothing about upstream.

**Decision.**
1. *The family rule.* A stewardship fact is a join of git or file state with a fact fathom already computes (plan
   rows, reach from product entry points, contract keys, conservation planes); never a new engine (ADR-051 decision
   1). Fathom reports and never acts: it never deletes, merges, squashes, rebases or checks out a branch, worktree,
   stash or clone it did not create, and names the command instead of running it (invariant I63, P15). Each fact is
   a CLI report run on the operator's ask; the only ambient channel is one count on the SessionStart attention line,
   after a reading earns it. No stewardship work runs in the Stop hook or around compaction.
2. *Lines: accepted.* `fathom plans lines` classifies one repository's branches, linked worktrees and stashes as
   landed, claims rows, touches rows, at risk or idle (SV-1, SV-2); a $0 replay over the 2026-09-29 bundles decides
   whether the row classes stay (SV-M1); the attention count waits on it (SV-3). Squash and re-summarize by default is
   refused as fathom behaviour. Would-prove by a scratch verify per line and fleet-wide or scratch-clone lines are
   deferred (SV-D2, SV-D3).
3. *Upstream drift: merged into the system graph.* "Did upstream change what we use" is ADR-050's upgrade impact
   (SG-39) restricted to the used closure, with a vendored mirror's "to" version read from its sibling checkout on
   disk. "Significant" is deterministic: a removed or re-signatured symbol the product reaches, a changed file inside
   the used closure, or a licence-file change. Polling and version discovery are refused (P23, I56; Renovate and
   Dependabot own them). First slice: the pin-lag reading SV-M4; the attention line is deferred (F58, SV-D1).
4. *Temporary artifacts: merged.* Report-only `gc` classes for strays outside declared homes and binaries in the
   tree (SV-4), `archivable` in `plans status` (SV-5), the owner's adjudication SV-M2. Stale documents stay with the
   knowledge-retrieval doc drift; uncited documents are deferred (SV-D4). Stop-hook and compaction nudges and a
   `Lifetime:` header are refused.
5. *SRE as code: promises as code; the fathom half deferred, the standards in the review kit.* Fathom's part is the
   code-grounded chain (feature, route, the SLI metric emitted on the handler's reach, the SLO, alert and dashboard
   that consume it, the runbook declaration): a `metric:` contract-key kind, dangling promises through
   `contract_drift`, observability conservation at review, and readiness facts delivered to the review kit through the
   evidence contract. Readiness levels, error-budget policy and the reliability Standard are the review kit's (its
   "Reliability and operations" domain); live values, burn rates and alert state stay in the ops system (a rendered
   link at most, ADR-058); an organization-wide dashboard is hosted (the review kit's hosted view, a fathom non-goal). A separate
   Reliability Kit is refused (P21). The build is deferred (F59, SV-D5): no consumer on 2026-09-30 (P20). Usable
   today: a review kit's concern pack compiling a reliability convention into obligations at the edit.
6. *Minimal vendoring: accepted as the used closure and a licence boundary plane.* `UsedUnits` and `fathom report
   used` compute a dependency's closure from product entry points with a reason per unit: Go packages equal to `go
   list -deps` (file pruning inside a Go package is unsafe and refused), TypeScript and JavaScript modules by import
   edges, declared asset roots (SV-6, SV-7), read on fathom's own mirrors (SV-M3). The boundary plane is default
   deny: licensed sources (a catalog such as Tailwind Plus or Catalyst) never ship in a public repository, so it
   blocks at pre-push a tree holding a path the owner's licensed-paths declaration names, unless the owner has
   recorded an explicit allow for that path, the only exception. The declaration is a CUE file under the
   repository's fathom directory, committed by a repository that ships publicly (SV-8, after a named consumer,
   SV-V1); a repository without one is not checked, and fathom never infers visibility. This is app-kit's own
   delivery rule ("Licensed derivative: keep this directory and generated outputs private",
   `internal/designadapt/*_delivery.go`). Reached licensed units are listed as a fact, so an allow can be as narrow
   as the closure. Fathom never copies, prunes or vendors files (the copy stays `scripts/sync-vendor.sh`), never
   fetches, and never infers or judges what is licensed.
7. *Prioritization.* Accepted 2026-09-30 by the owner-architect. Ditch-then-merge has run: all 10 DITCH and all 12
   MERGE verdicts are on `main`. After the wind-down: finish the efficiency wave (6 open rows; EW-M1 is a 14-day
   wait), then language excellence most common first as the main line (G15), with the stewardship first slices as $0
   fillers, lines first.
8. *The decision port has no role* in any stewardship fact; a model-drafted landing summary is generation, the
   port's weak side, and licence questions are never judged.

**Alternatives rejected.**
- *A lines tracker that nudges and lands work.* A dispatch loop (non-goal) and writes fathom does not own.
- *Upstream watching inside fathom.* Polling and egress (P23, I56) to rebuild what Renovate and Dependabot do.
- *Fathom as a vendoring tool.* A package manager and the transformation-engine non-goal; `go mod vendor` is already
  exact for Go packages.
- *Content-similarity detection of derived licensed work.* A legal judgment with a costly false "fine to ship".
- *A Reliability Kit, or SRE features in fathom now.* No consumer, and the Standard belongs to the review kit.
- *Reordering work by ditch-then-merge.* Already done; the rule's remaining force is "finish before building".
- *A per-path policy (`never`, `reached`) that lets a licensed file the product reaches ship.* Replaced on 2026-09-30
  by default deny and an explicit owner allow per path (the amendment below).

**Consequences.**
- New when built: `internal/worklines`, `internal/usedset`, `fathom plans lines`, `fathom report used`, `gc`
  report-only classes, a `boundary` conservation plane, a licensed-paths CUE declaration (SV-8); no MCP tool, no table, no cache, no
  background job.
- `docs/intent/`: goal G34, invariant I63 (stated until SV-2 and SV-4 land), futures F58 and F59, the decisions row.
- The compatibility surface grows by `plans lines --json`, `report used --json` and the licensed declaration when
  their rows land.

**Revisit when.**
- SV-M1, SV-M2 or SV-M3 reads CUT: remove what the reading killed (vision 41 section 7). (Fired 2026-10-01 for
  SV-M1: the rows classes are removed, the amendment of 2026-10-01 below; SV-M3 read KEEP, and SV-M2 has not read.)
- SV-M4 shows no reached upstream change in two quarters: drop F58.
- A named consumer commits alert rules, SLO specs or dashboards: promote F59.
- The review kit asks for readiness facts through the evidence contract before F59's trigger fires.
- A line holding valuable work is lost although the report classed it landed or idle.
- The owner reverses a refusal or the default-deny boundary. (The trigger "The owner decides decision 7's sequence"
  fired 2026-09-30: accepted, and decision 7 stands.)

**Amendment (2026-09-30): decision 7 accepted; the licence boundary is default deny.** The owner-architect accepted
decision 7's ordering, so decisions 1 to 8 are all accepted. The same pass settled the reading decision 6 left open:
the boundary plane's per-path policy (`never`, `reached`) is replaced by one rule. Licensed sources (Tailwind Plus and
Catalyst are the cases) never ship in a public repository, and the plane blocks a pushed tree holding a declared
licensed path unless the owner has recorded an explicit allow for that path; that allow is the only exception, and
fathom never grants one. The rule matches app-kit's delivery rule for licensed derivatives ("Licensed derivative: keep
this directory and generated outputs private", `internal/designadapt/*_delivery.go`). Reached licensed units are still
listed as a fact, so an allow can be as narrow as the closure. Vision 41 section 4.5, the SV-8 and SV-V1 rows and the
decisions index follow; ids and contracts are unchanged.

**Amendment (2026-10-01): SV-M1 read CUT; the rows classes are removed.** The $0 replay over the 2026-09-29
consolidation (`docs/bench/readings/stewardship/lines-replay.md`) flagged 36 lines against the pre-registered bar of
25 (O293): 18 kit lines read touches rows because their diffs named a generic symbol under an open row's package,
and the landed test cannot see work that landed and was then edited on `main`. The owner-architect decided on
2026-10-01 to remove the killed classes, claims rows and touches rows, from `fathom plans lines`: the
`internal/worklines` classes and their matchers, the `--json` fields `claims`, `touches`, `tier` and `open_rows`, the
table's rows column and open-rows count, and the docs. Landed, at risk, idle and active stay, in that precedence.
Nothing then needs the plan files, so worklines reads none. The decision retires the test
TestClassifyLinesLandedClaimsTouchesAtRiskIdle, renamed TestClassifyLinesLandedAtRiskIdle without its claims and
touches fixtures; TestClassifyLinesClassesOnlyLandedAtRiskIdleActive pins the four classes and the absent plan read
(efficiency-wave EW-40). SV-1 and SV-2 keep their ids and symbols with the rows wording removed, and SV-1 is reached
from the renamed test; SV-3 was refused with the reading, SV-D2 (would prove instead of claims or touches) is refused
because its trigger needed SV-M1 KEEP, and SV-D3's trigger no longer waits on SV-3. A per-commit "already applied"
landed test (`git apply --reverse --check` of each commit with no equivalent on the integration branch) is recorded
as future F60 (EW-41); no rows class returns before its own pre-registered reading reads KEEP. The
`plans lines --json` shape was added after 0.9.0 and has not been released, so the change carries no Breaking line;
the compatibility surface (`docs/intent/scope.md`) and vision 41 sections 4.1 and 7 follow.

## ADR-061: The `.fathom/` directory in four zones with one keyed schema, and tech packs: one format, three authors, bound by the repository's own pin (2026-10-09)

**Status.** Accepted 2026-10-19 (owner-architect), with amendments A1-A7 below. Originally proposed 2026-10-09. Owner decisions D11 (tech packs), K5 (projects describe themselves in `.fathom/`; committed index snapshots rejected), K9 (an authored, anchored orientation set in the project pack) and K10 (one noun, one format: the custodian's packs and app-kit's fathom-pack become tech packs) of 2026-10-09, and the owner's ask of the same day: "are some of the patterns or features that we already have better reworked into a .fathom dir paradigm … as we add new capabilities we don't sprawl the config and surface area further than it needs." Design: `docs/design/fathom-dir.md` (normative once accepted). Plan: `docs/plans/fathom-dir.md` (FD-…). Goal G35. Promotes F5 (TX-3); fires ADR-024 *Revisit when* (1); reframes F27; adds F62 to F65.

**Context.** An inventory of every file fathom reads or writes (design §2) found: a kit's guidance adopted by copy drifted inside this repository (three guards marked "app-kit fathom-pack v0.1" in `.fathom/guard.cue` while the pinned `third_party/app-kit/fathom-pack` is v0.2, and `.fathom/layers/ui-appkit` differing from the pinned layer in all three files); per-checkout state in three homes, with `owned.json` and `leases.jsonl` left in the committed `.fathom/` and no ignore written for adopters; the literal `.fathom` spelled by hand in 96 non-test lines across 65 files, one of which (`cmd/fathom/configpanel.go:69`) reads a binding file name nothing writes; two architecture-rule formats (`layer_rules`, `.fathom/rules/archconformance.cue`); two switchboards (`capabilities.cue` and four `config.toml` booleans); tuning tables (`risk.cue`, `learning.cue`) outside `config.toml`'s provenance; and growth by file, each capability adding a file name, schema, loader, doctor row and docs section, with five more designed. Meanwhile the parked provider stratum's trigger fired: fathom is a named consumer and app-kit and the environment kit are concrete providers.

**Decision.**
1. *Four zones.* Z1 authored config (`config.toml`, `capabilities.cue`, `modules.cue`), Z2 authored knowledge, which is the project's own pack (`guard.cue`, the new `generated` and `formats` keys, `concerns.cue`, `layers/`, `trace/`, `observations/`), Z3 local and derived state (never committed: the state directory, and `.fathom/.gitignore` written by `fathom init` through `internal/wiring` for the legacy local names), Z4 user scope (unchanged). No derived index data is ever committed (K5).
2. *One schema entry point, extended by key.* `schema/project` `#Project` composes the existing schemas by top-level key; one fault-isolated loader (`internal/projectdir`: per-file parse, per-key validation, a failing key named without dropping the others; an unknown key a doctor warning) and one resolver for every project-scope name. A new capability adds a key, never a loader, schema directory, doctor row or file name fathom must know; a new switch adds a capability id, never a `config.toml` boolean.
3. *Merges* (design §6): kit guidance read from the pin, not pasted (H1); `.fathom/rules/archconformance.cue` into `layer_rules` kind `call_direction`, `risk.cue` and `learning.cue` into `config.toml` `[risk]` and `[learning]`, `owned.json`, `leases.jsonl` and `scip/` into the state directory, the four `config.toml` switches surfaced as capability ids (all H2, each old path read with one doctor deprecation line, nothing deleted by fathom); this repository's tenancy allow list leaves `.fathom/` (H1); the custodian's shipped packs (`claude-code`, `codex`, `lefthook`, `taskfile`) become fathom's built-in tech packs, `packs:` in `concerns.cue` still enabling them, `config audit` byte-identical (H1, K10).
4. *Tech packs v1.* The provider stratum is renamed `tech` and promoted. A tech pack is a directory of CUE data validated by `#Pack`: the `pack: {name, version, about}` header the custodian's packs already carry, `guards` (the existing `#Guard` shape: D11's rules section, already shipped by kits as `guard-pack.cue`), `generated` (output pattern, source patterns, a regenerate command rendered and never run), `formats` (globs mapped to a dialect id fathom ships or the user trusts), `concerns` (custodian contracts about the technology's own config, applied only when the repository names the pack in `packs:`, because they can fail `config audit`) and, in the project's pack only, `orientation` (K9: authored entries, an anchor plus why, plain text readable without fathom, each anchor verified by `config audit`; a map is promoted into it by ADR-056's reuse rule, never generated into it), with fixtures. The project's `.fathom/` is the same format (`#Project` is `#Pack` plus the config keys), so one format has three authors: the project, a kit (`fathom-pack/` in its pinned copy) and an org (a platform module, or a tech pack for an internal tool shipped as a pinned module). A kit pack may not carry `layer_rules`, `capabilities`, `bindings` or `exclude_packs`. Fathom's built-in packs are a fourth, embedded source.
5. *Adoption is the binding.* A kit pack applies when the repository's committed Go or CUE pin puts it on disk (a local `replace`, `vendor/`, or the module cache at the required version; never `go.work`, never the network) and it carries a `pack` header. The `tech-packs` capability turns discovery off; `exclude_packs` in `modules.cue` drops one pack. A binding is a committed, reviewable act, a `modules.cue` entry or a pin, so the phase-O doctrine holds.
6. *Gates.* Data only (no command, script or fetch); read from the pinned copy, so freshness is the pin and no upstream watermark is needed; a section is served only when its fixtures pass fathom's harness, tagged kit-supplied, with no level above that reading; at most 2 lines per pack inside I35, below the repository's rules and bound modules, displaced lines counted per source; advisory only (never verified, never verify-gating); a repository with no discovered pack is byte-identical; the kill criterion reads the existing rule-outcome log at zero spend (FD-M1: the share of generated-line fires followed in-session by an edit to the declared source).
7. *Surfaces.* No MCP tool and no new verb: `fathom rules fixtures <dir>` (a kit runs it in CI), `fathom layers strata` lists the tech stratum, one doctor row; `#Layer.stratum` gains `"tech"` (additive; `provider` never shipped as a value).

**Proposed invariants (numbered on acceptance).** (a) Fathom never executes a command or script a tech pack names, never fetches one, and never loads one no committed pin puts on disk; a repository with no discovered pack serves byte-identical edit-hook, obligations and ingest output. (b) A kit's pack never governs: it is capped per pack inside I35, ranked below the repository's rules and bound modules, never verify-gating, and a section without passing fixtures is not served and is disclosed.

**Alternatives rejected.** Committing derived index snapshots (K5: churn, staleness, bloat; a 72 s cold ingest the cloud snapshot already caches). One CUE file for everything under `.fathom/` (merge conflicts, one parse failure takes everything down, every adopter migrates). Moving `.fathomignore` into `.fathom/` or user-scope state under `~/.fathom/state/` (convention and compatibility cost, no reader gain). An explicit kit list in `modules.cue` (duplicates the pin and drifts from it; D11). Copy-and-adapt adoption (the measured drift). A pack registry, fetch verb or host (I56, F2). A `fathom pack` verb or MCP tool (laws 4 and 10). Kit packs carrying governance keys (law 13's shape). A `fathom migrate` verb (no compatibility item is removed while legacy reads stay).

**Consequences.**
- New: the `orientation` key and its anchor check, `internal/projectdir`, `schema/project`, `schema/techpack`, `internal/techpack` (discovery, fixtures harness, generated lookup), a `pack.cue` in this repository's `.fathom/`, the `tech-packs` capability, `exclude_packs`, the `next_edit_source` and `next_edit_output` rule outcomes, the `tech` stratum value.
- Changed: the guard and obligations path serves pack lines; `GeneratedHandEdits` reads declarations first; classification honors `formats` for known dialects; `LoadLayerIn`'s union reads pack layers (embedded, then tech, then project); `guardspec`, `bindspec`, `capability` and `custodian` read through the one loader, byte-identical.
- The compatibility surface grows by the `#Pack` and `#Project` keys, the `.fathom/.gitignore` region and `rules fixtures`' output (H1), and the `call_direction` kind and the `[risk]` and `[learning]` sections (H2). No breaking change: every existing file keeps its name, location and meaning.
- ADR-024's provider row becomes the tech row; D6 (kit dialect packs) is superseded: a kit's dialect need becomes its pack's `formats`, and the dialect itself stays fathom-authored or user-trusted (ADR-048, I55).
- ADR-055, ADR-058 and ADR-060's designed files (`features.cue`, `incidents.cue`, `licensed.cue`) land as `#Project` keys.

**Revisit when.**
- FD-M1 reads KILL: the generated-line serving is removed; the declarations stay as data for integrity.
- A kit ships its pack through an ecosystem other than Go or CUE modules (a third discovery source needs its own offline resolution rule).
- A repository needs to narrow a kit pack below excluding it (per-pack scopes or caps in `modules.cue`): add the field by evidence.
- Two files in one repository fight over a `#Project` key in practice, or the one-loader parse measurably slows a hook past I53's deadline.
- A release before 1.0 proposes dropping a legacy read (`.fathom/rules/archconformance.cue`, `risk.cue`, `learning.cue`, the in-tree state names): that is a breaking change with its own migration note, and a mechanical move verb is weighed then.
- F62, F63 or F64's promotion trigger fires.

**Amendments (2026-10-19, acceptance; owner-architect).** Decisions 1 to 7 stand except where an amendment says so.
- *A1. Discovery gains a third source: an in-tree mirror.* Decision 5's closed set (a Go or CUE pin on disk) adds a
  committed in-tree mirror directory that carries a pin file (`.vendor-commit`, ADR-070 decision 4), read offline,
  never through `go.work`. ADR-070 made `go.mod` carry no kit require and no replace, so this repository's kits are
  discovered by their mirror, not by a `replace`. Revisit-when condition 2 (a third discovery source needs its own
  offline resolution rule) is recorded as fired 2026-10-19 by ADR-070. Design sections 7.2 and 10 are updated.
- *A2. `auto-refresh` stays user-only.* A committed capabilities file never switches automatic execution on (I64,
  SEC-2; `daemon.auto_refresh` is `ScopeUserOnly` with `whyAutoExec` in `internal/config/scope.go`). FD-34 surfaces
  only the switches whose config field is not `ScopeUserOnly` (`test-run-hook`, `pin-check`, `guard-enforce`) and
  names `auto-refresh` as the one that remains in user scope.
- *A3. Design section 13 is answered.* Q1: tech packs are on by default when discovered (adoption is the binding and
  no judgment is made, so I60's default-off posture does not apply). Q2: the per-pack cap stays 2 lines until FD-M2
  evidence says otherwise.
- *A4. FD-17 start condition.* Pack identity joins the ingest watermark only after RT-M1 reads PASS and lifts the
  table freeze; no new column before.
- *A5. FD-31 names scope classes; the plan's refused set is corrected.* Each new `[risk]` and `[learning]` field
  gets a `config.ScopeOf` class (`TestEveryConfigFieldHasAScopeClass`). Decision 4 stands as written: a kit pack may
  carry `concerns` (FD-25, gated by `packs:`); the refused set is `layer_rules`, `capabilities`, `bindings` and
  `exclude_packs`, and `orientation` is the project's pack only.
- *A6. Repository-scope readouts rules (ADR-071 decision 10) land as a `#Project` key,* not a new TOML file name
  (decision 2). ADR-071 and the design carry the same note.
- *A7. G35's consumer #1 (FD-23, FD-24, FD-M3) waits on an app-kit release* whose fathom-pack carries the `pack:`
  header and fixtures. Fathom never edits a kit repository (ADR-070); the change lands upstream first, then arrives by
  `task sync-kit`.
- Invariants (a) and (b) are numbered I67 and I68. Acceptance does not schedule: roadmap section 9.7 orders the work.

## ADR-062: Telemetry links: a pasted frame, error payload or telemetry identity reaches the code that threw; Stage A is dialect work, Stage B waits for the census (2026-10-09)

**Status.** Accepted 2026-10-09 for Stage A, on the owner's wave C1 direction (K14: an adopter's observability and CI
stack as navigable code evidence; K15: identifying labels are data); Stage B is gated (decision 3). Records owner
decision D4 of 2026-10-02 ("build a CI/build format when a user needs it"; the excellence directive's decision list,
not language-breadth's D4 of 2026-09-28 on cross-file references), fired 2026-10-09 by an adopter's stack (GitHub
Actions run steps, Composer), and accepts tier T7. Design: `docs/design/telemetry-links.md`. Plan:
`docs/plans/telemetry-links.md` (TL-). Futures F66 and F67. Observation O615. Reads ADR-050 (the link model, its
interim divergence), ADR-058 (incident maps) and F59 (promises as code) as constraints.

**Context.** An adopter's services report failures through OpenTelemetry, Bugsnag, New Relic and AWS Lambda, alert
through Prometheus, and deploy through Compose, Serverless and CloudFormation. An agent handed one of those artifacts
had two gaps. `localize` read Go, generic `path:line` and Python frames only: V8's `at fn (path:l:c)` without its
function, PHP's `#N path(line): fn` not at all, a JVM frame by basename (the first sorted `Util.java` of two), and a
JSON payload as escaped text (a Bugsnag frame object carries no `path:line`). The TL-7 replay measured it: top-1 0.259
over 440 answers before this record, 0.984 after (`docs/bench/readings/telemetry/tl1-replay.md`). And telemetry names
a service by its identity (an OpenTelemetry `service.name`, a New Relic app name, a Lambda function name, a
Prometheus `job`), which is rarely the repository's service id. The richer idea, links from alerts, SLOs and
dashboards to the code that keeps them, is F59, whose promotion needs a named consumer's committed rules and SG-2;
neither holds.

**Decision.**
1. *Stage A is G15 dialect work: identity joins only.* An observability-as-code format is a dialect measured like any
   other (ADR-048), at tier T7, "observability as code" (accepted here; item prom lands `#Tier` T7 in
   `schema/langqueue`). A label matcher (a Prometheus selector, a mesh rule) maps to the existing ADR-050 `deploy:`
   keys; no new key kind is added and F59 is not promoted.
2. *F59 has not fired* and stays unamended until the census reading (TL-6) lands.
3. *Stage B (name joins: metric and span names to their emitters) is gated* on the census reading E (the share of
   emitters a static pass can name) at 25 percent or more AND an F59 amendment the owner records. If Stage B is built,
   its storage follows `internal/fusion/routeref.go`'s interim ADR-050 divergence: a file-tier typed edge under the
   typed_edges key `telemetry-ref`, tier pre-scan, a `literal` link that never gates (I57); a cross-repository link
   is a query-time join until SG-2 lands. F66 holds Stage B.
4. *Stage A's interim storage* is the route-ref typed edges (`routeref.go`, lines 14 to 24): a label join is an edge
   on the `deploy:` key it matched, written into no new table, cache or background job.
5. *Delivery.* `localize` stays on `/rpc/extended` (law 4; ADR-053's default eight are unchanged). The incident path
   therefore serves hook-routed sessions and extended sessions only: the prompt hook routes an issue-shaped prompt to
   `localize` whether or not the session's surface serves it (O615, open).
6. *A payload is parsed in the call and discarded.* This is the "pasted trace or alert" delivery of
   `docs/design/incident-maps.md` section 5.1 (line 123), so ADR-058 is cited, not amended: nothing is fetched,
   stored or retained. Frame tuples only (ADR-058 decision 3): a frame's path, line and function are read; message,
   breadcrumb, user and metaData text never seeds the walk, never appears in the answer and never enters the hook
   line.
7. *The payload shapes are data* (`internal/stackframe/shapes.json`, universal defaults): Bugsnag
   `events[].exceptions[].stacktrace[]` with `inProject`; OTLP JSON `exception.stacktrace` and the `code.*`
   attributes in both the older (`code.filepath`, `code.lineno`, `code.function`) and the current
   (`code.file.path`, `code.line.number`, `code.function.name`) names; the Lambda runtimes' `errorType` with
   `stackTrace`, `trace` or `stack`; New Relic `error.stack_trace`. Chained errors are read root cause first.
8. *The TL-5 identity contract.* A doc entity of source kind `TelemetryIdentity` (canonical `key`), named by the
   literal value and signed `<scheme>=<value>`, scheme one of `service.name`, `newrelic.app_name`,
   `aws.lambda.function_name`, `prometheus.job`; a `${`, `{{`, `$(`, `!Ref` or `!Sub` value is never guessed.
   Several dialects declare the one kind (the loader's `contractSourceKinds`). `localize` resolves additively: a
   `service` that names no indexed service but exactly one service's TelemetryIdentity answers for that service and
   says so; two or more are refused with the candidates. No new tool, no schema or surface change.
9. *K15: the identifying label set is data* with universal defaults (the shape registry, the dialects' selectors);
   a project override in `.fathom/` waits for ADR-061's zones.
10. *Not built* (no consumer, or no format worth a dialect yet): LogScale CQL, LogsQL, NRQL, CloudWatch EMF,
    VictoriaMetrics (MetricsQL, VMRule), the Istio Telemetry CRD, mirror and delegate rules, and Bugsnag as an
    extractor (its configuration identifies nothing the payload does not, K15).

**Alternatives rejected.**
- *A telemetry connector that fetches alerts or errors.* Egress and credentials (I56, ADR-058 decision 6); the paste is
  the integration.
- *A new `metric:` or `telemetry:` contract key kind now.* F59's preserve clause keeps it one additive kind away; the
  census has not shown the emitters can be named.
- *Promoting `localize` to the default surface for this path.* Law 4 and ADR-053's call evidence; the replay measures
  the answer, not the reach.
- *Identities guessed through interpolation.* An answer that names the wrong service is worse than none (I38).

**Consequences.**
- New: `internal/stackframe` (the one parser `localize` and the prompt hook share), the payload-shape registry, the
  `TelemetryIdentity` entities in the docker-compose, serverless and cloudformation dialects with their ceilings, the
  TL-7 replay harness (`indexbench localize-replay`) and its fixture apps under `calibration/incidents`.
- Changed: `localize` weights the innermost resolved frame as the throw site and resolves a telemetry identity; the
  prompt hook counts V8 and PHP frames and frame-carrying payloads as issue-shaped.
- Futures: F66 (Stage B name joins) and F67 (the log-template index, wave C2).

**Jev, weighed.** The decision port could order candidates when frames are ambiguous, or pick a service among several
identities; neither is built. Ordering is deterministic and measured (TL-7 at 0.984 leaves seven misses, none a ranking
choice), and an ambiguous identity is refused, never chosen (I62: a judgment never asserts a code fact). With provider
none, the default, everything here runs unchanged. The measurement that would admit Jev: a replay over real consumer
payloads where top-1 falls below 0.90 on ranking, not extraction.

**Revisit when.**
- The census reading (TL-6) lands: Stage B is weighed against decision 3's gate.
- F59 promotes or is amended.
- ADR-061's zones ship: the identifying label set gains its `.fathom/` override.

## ADR-063: Kit overlaps: each kit edge is delegate, merge, or keep with a stated boundary; fathom builds no second package graph, verifier or result format (2026-10-09)

**Status.** Accepted 2026-10-09 (owner decision K7, "wire in all ways", of 2026-10-09). Reads ADR-050 (the system
graph's dependency port), ADR-040 (the findings loop), ADR-043 (certifications), ADR-055 (review stays a family),
ADR-059 (one instruction file) and ADR-061 (tech packs, proposed) as constraints; amends none of them. Amended 2026-12-23 by ADR-121 (O11, for the library only).

**Context.** K7 asked for one matrix of the owner's kits against fathom with three edges per cell (adopts: the
tooling fathom's own repository uses; feeds fathom: formats, provenance and evidence a tech pack could carry;
consumes fathom: readings, test selection, plan gates) and an overlap check before any new wiring. The reading
(2026-10-09) found three edges K7 treated as future already live: fathom vendors app-kit and agentic-kit
in-tree (`third_party/`, pinned by `.vendor-commit`, `go.mod` replace), mirrors the test kit schema
(`schema/testkit/`, `task tests:attest`, which skips without the test kit's binary), and the review kit consumes fathom
through its bridge (`fathom review`, `review-key`, `certify gaps`, `conserve --since`). Nothing consumes the environment kit,
the image kit, the docs kit or the CI kit from fathom today. Ten overlaps were named; one is a true duplicate.

**Decision.** One verdict per overlap, each with the boundary that keeps it from coming back:
1. *O1, the dependency graph: delegate.* The CI kit's package graph (its own decision) is the package and module closure;
   fathom's graph is symbols and call edges. Fathom consumes that graph through ADR-050 decision 5's port, or
   the CI kit's own drop-if fires; fathom never builds a package-level resolver.
2. *O2, review: keep.* `review_diff` and `fathom review` assert diff-scoped facts from the index; the review kit judges
   readiness and sufficiency over many lanes, fathom's among them. The review kit's fathom bridge is
   the only path between them, and the review kit never re-derives a blast radius (ADR-055 decision 3).
3. *O3, plan gates: delegate.* A kit's plan rows are verified by `fathom verify`; no kit builds a second
   checkbox verifier.
4. *O4, test facts: keep.* The test kit result envelope (and its attestation) is the source; fathom ingests it
   (`fathom tests ingest`, ADR-043) and joins it against the index. Fathom adds no parallel result format;
   coverage profiles stay fathom's, since the test kit carries none.
5. *O5, documentation coverage: delegate.* The docs kit's reference coverage reads the fathom docs and symbol index
   (its own plan row); the docs kit renders and lints, fathom retrieves and finds contradictions.
6. *O6, generated configuration: keep with a boundary.* The environment kit generates (Taskfile, lefthook, devenv files from
   `env.cue`); the custodian audits claims about them. Generated files carry provenance (source and regen
   command), so a custodian rule fires once, on the source, never on every generated copy.
7. *O7, doctors: keep.* `fathom doctor` and the kits' own doctors share
   the exit lineage (0 pass, 1 finding, 2 operational); no merge.
8. *O8, guards: supersede by tech packs.* Guard entries copied by hand from a kit's fathom-pack (with provenance
   comments) are replaced by the pack read in place (ADR-061, futures F62 to F64) once tech packs ship.
9. *O9, evidence vocabulary: keep, plus a naming audit.* agentic-kit's `foundations/evidence` and `review` and
   fathom's evidence plane share words (evidence, claim, pack) with separate types; fathom imports slices only.
   The names are audited under K10, not merged.
10. *O10, test kit availability: a gap, not an overlap.* The optional `tests:attest` skip closes when the test kit's
    binary ships as a release artifact (K1).
11. *O11, resource policy: delegate (added 2026-10-10, ADR-067).* The policy kit (an adopting platform's, unbuilt) owns
    resource-shaped rules: the control, its CEL assert, its admission forms, its crosswalk and coverage. The review kit
    refuses a resource-shaped requirement unless it joins the policy kit by control id and builds no
    infrastructure scanner (its own boundary). Fathom keeps resource facts and membership (`internal/fusion/policyref.go`:
    which Kyverno or Gatekeeper policy selects a workload) and never evaluates a resource rule, in core or in a
    tech pack. Fathom builds no resource-policy evaluator. Until the policy kit ships, membership reads the upstream
    Kyverno policy library a repository applies, its licence checked at use.

*Fathom's edges, summarized.* Adopts: app-kit (UI, `appkit.adoption.json`, `docs/app-kit.md`) and agentic-kit
(foundations, the project-intent practice and skills), both vendored and pinned; the test kit schema mirror;
the environment kit next (K4), replacing `scripts/cloud-setup.sh`'s hand-written setup. Feeds fathom: kit fathom-packs today
(guards and layers, by copy), tech packs after ADR-061 (formats, generated-file provenance, rules), test kit
envelopes, review kit findings (`fathom findings import`). Consumes fathom: the review kit (bridge), kit plan gates
(verify), the docs kit's coverage, the CI kit's selection by blast radius (not specified; would follow O1's port).

**Alternatives rejected.**
- *Merging the review kit into fathom:* ADR-055 decision 3 stands; the family shares a contract, not a binary.
- *A fathom-native package resolver beside the CI kit's:* two graphs of the same inputs diverge; ADR-050 already
  inverted that ownership.
- *A fathom test-result format:* two ingest paths for one fact.

**Consequences.**
- No code changes here; the verdicts constrain future rows. A row that builds a second package graph, plan
  verifier or result format cites this record or changes it first.
- AGENTS.md routes the kits (the Kits row), and this record is that row's decision pointer.

**Jev, weighed.** None of the overlaps is a judgment question: each verdict names who owns a fact, and a fact
is computed or read, never judged (I62). With provider none, the default, everything here holds unchanged. The
measurement that would admit Jev: a kit edge whose answer is a ranking over fathom's facts (test selection by
blast radius ranked by likely failure), measured against computed ranking before any model reads it.

**Revisit when.**
- A kit ships the duplicate path: the CI kit's package graph gains symbol edges, or a kit builds a plan verifier or a
  result format of its own.
- A named consumer needs a package graph from fathom that the CI kit's graph cannot answer.
- ADR-061's tech packs ship (O8 executes) or K10's naming audit lands (O9).

## ADR-064: Log templates are LogTemplate observations of their own file, not typed edges, until the system graph's tables open (2026-10-09)

**Status.** Accepted 2026-10-09 (wave C2, row TL-4; F67, the log-template index). Design:
`docs/design/telemetry-links.md` section 9. Plan: `docs/plans/telemetry-links.md` (TL-4, TL-10 to
TL-14). Reading: `docs/bench/readings/telemetry/tl4-replay.md`. Observations O700, O701, O702.
Reads ADR-049 decision 2 (the table freeze until RT-M1 reads PASS), ADR-050 and
`internal/fusion/routeref.go`'s interim divergence, ADR-058 decision 3 and ADR-062 decision 6 as
constraints.

**Context.** `localize` should take a pasted log line to the logger call that wrote it (F67). That
needs each logger call's template at query time: file, line, logger API, template text and its
placeholder spans, the enclosing symbol. The table freeze allows no new table, column, cache or
background job, so the facts must live in an existing table. Two were candidates. typed_edges
under a pass key, the route-ref precedent: but a key survives the Go typed pass's reconcile only
when `isNamespacedTypedKey` names it (O335's class), so in a repository with Go inputs the next Go
change would purge the templates, and the readers that count typed edges (meta's totals, the
evidence report's typed share, the console's tally, conserve's per-language tier) would read every
template as a call edge (O701). observations as a non-oracle kind, the TelemetryIdentity and
GHAPin node precedent: a file's observations are purged when it changes and when it is deleted,
and `ReingestFile` replaces them, so a template stored there follows its file for free.

**Decision.**
1. *A template fact is a node of source kind `LogTemplate` in its file's own observations*, named
   by the template text, at the call's line (`EndLine` equal), tier pre-scan, signed
   `<api>[ in=<enclosing>][ holes=<start>-<end>[i],…][ keys=<k>,…]` (`internal/logtemplate`'s
   `Signature`, read back by `FromNode`), its package the enclosing symbol's.
2. *The ingest hook* (`enrichLogTemplates`, run after the extract stream and timed inside it)
   reads this ingest's changed candidates again (Python, Java, JavaScript/TypeScript, PHP), only
   where the store holds that very content, and adds templates to a file that holds none; it
   sweeps every candidate once when no template pass has completed for the service (a pass-state
   row in the typed-edge fingerprint table, which no typed pass reconciles away) or when the
   previous ingest never committed. `ReingestFile` writes a file's templates with its symbols
   (parity). No new table, column, cache or background job.
3. *`LogTemplate` is in no dialect's `oracle_kinds`* and no dialect emits it: the reader is
   cross-language data (`apis.json`, universal defaults, K15), and the language readings measure
   each dialect's own extractor, so none moves (re-run on one subject a language, identical).
4. *`localize` never resolves a frame, a grep hit, a name or a template to a `LogTemplate` node*;
   other line-to-symbol readers meet the node at exactly its call's line (O700, open).
5. *The pasted line is parsed in the call and discarded* (ADR-058 decision 3, ADR-062 decision 6,
   cited not amended): a matched line seeds a typed `log_template` seed and nothing else, so only
   the template's own text and call site are cited; the match is deterministic (longest coverage,
   placeholders as wildcards, then literal length, then file and line), provider none.

**Alternatives rejected.**
- *typed_edges under a `log-template` key.* The Go reconcile and the counting readers above
  (O701); fixing either is a cross-cutting edit to shared storage for an interim home.
- *A new table.* The freeze (ADR-049 decision 2) until RT-M1 reads PASS.
- *Templates emitted by each language's dialect.* A dialect is measured against its oracle's
  kinds and owned per language; the logger list is one cross-language registry with a `.fathom/`
  override coming (ADR-061), and the matching needs the API, which a dialect's tags do not carry.
- *A log store, a fetch from a log system, or an index of rendered lines.* F67's do-not-build.

**Consequences.**
- Symbol counts grow by the logger calls; `find_symbol` can find a template by its text.
- A changed or cited logger line maps to its template in readers other than `localize` (O700).
- No `ExtractorEpoch` bump is required by this record (the sweep fills a store once); the wave's
  one bump re-extracts every file anyway.
- Measured: TL-4's replay reads 92 of 96 top-1 (0.958 in every language, 0.021 before), no echo;
  the reader costs 32 ms a pass over 387 Python files and the store 0.44 percent more.

**Jev, weighed.** The decision port could order candidates when a line matches identical
templates in two places, the one ranking choice left. It is not a site: ties are seeded at equal
weight and disclosed, never judged (I62), and the replay's misses are a missing template, not a
ranking choice. With provider none, the default, everything here runs unchanged. What would admit
Jev: an adopter's replay where top-1 falls below 0.90 because of ties.

**Revisit when.**
- RT-M1 reads PASS and the system graph's tables open: templates move to their own table (or
  system_links), out of the symbol rows, and O700 closes with the move.
- A reader is found to mistake a `LogTemplate` node for code (O700 widens).
- An interim pass registry exists (O701's fix): typed_edges is weighed again.
- ADR-061's zones ship: the logger API registry gains its `.fathom/` override.

## ADR-065: A document a Kubernetes object embeds is read through its own dialect, and a secret-bearing source is never stored or served (2026-10-10)

**Status.** Accepted 2026-10-10 (wave c3, item obs; synthesis rows 13 and 14, K14, K15, K19, K20). Design:
`docs/design/language-breadth.md` section 4 "Observability documents"; `docs/design/telemetry-links.md` section 10.
Plan: `docs/plans/language-breadth.md` F.47 (LB-F361 to LB-F367), LB-Q-alertmanager, LB-Q-grafana-dashboard.
Readings: `docs/bench/readings/lang/alertmanager.json`, `grafana-dashboard.json`. Observations O716 to O720. Reads
ADR-048 (language breadth), ADR-049 decision 2 (the table freeze), ADR-050's interim doc-xref edges, ADR-062 (Stage
A, Stage B gated) and K19 as constraints.

**Context.** Two facts met in one wave. First, observability configuration often ships inside a Kubernetes object,
not as a file of its own: kube-prometheus' 33 dashboards sit in a ConfigMapList, its Alertmanager configuration in a
Secret's `stringData`, its Grafana datasources in another Secret; a grafana-operator dashboard is a CRD's
`spec.json`. Read as Kubernetes, each is one object and its document is invisible. Second, these files are where
credentials live: an Alertmanager configuration holds SMTP passwords, Slack and webhook URLs, API keys and routing
keys (226 fields its config package types a secret), a Grafana provisioning file `secureJsonData`, basic-auth
passwords and contact-point tokens. An index that stores those, or a tool that serves them into an agent's context,
leaks them. symbol_context's snippet reads a fixed window from a definition's line, so even an entity that selects no
secret would serve the lines beside it.

**Decision.**
1. *An embedded document is read through its own dialect as a document of its own* (`fusion/k8sembed.go`): a
   ConfigMap's (or ConfigMapList item's) `.json` value that is a dashboard or `.yaml`/`.yml` value that is a Grafana
   provisioning file, a GrafanaDashboard's `spec.json`, a Secret's `alertmanager.yaml` (or a provisioning file) in
   `stringData` or base64 `data`, each only when its dialect's content sniff claims it. Its entities sit beside the
   Kubernetes object's in the manifest, qualified by the key (`alertmanager.yaml/route.routes[0]`), a document root
   named by its file renamed to its key, a dashboard keeping its uid; its lines map onto the manifest's at a block
   scalar's offset, onto the value's own line otherwise. The wrapper is deliberately no DocResulter, so the route and
   policy passes keep reading the manifest as the Kubernetes object it is; the doc-xref pass's hook reads the embedded
   documents. ReingestFile reads them as ingest does.
2. *A secret-bearing field is never selected*: a dialect's spec names no such field in an entity, signature,
   reference, fact or matcher; `signature_keys` signs an entity by the keys it writes, never their values (a
   receiver's integrations). Proven by data, not reviewed by eye: the oracle lists every secret-typed field by
   reflection over Alertmanager's config package, and a test plants a sentinel in each (and in Grafana's) and finds it
   in no row of any store table.
3. *A sensitive entity's source is never served*: a doc spec marks an entity `sensitive` when its file may hold
   secret values (every Alertmanager entity, every Grafana provisioning entity); symbol_context answers it without a
   snippet and says why (`snippet_withheld`). `read_source` is unchanged: it serves a file the caller names, under its
   own policy (`.env`-pattern files refused).

**Alternatives rejected.**
- *Embedded documents as derived files on disk, or a pre-ingest extraction step.* A second artifact to keep in step
  with the manifest, and a write the index must never make in an adopter's tree.
- *A DocResulter wrapper for the manifest.* The route and policy passes take a DocResulter's result as the file's
  whole truth and would lose the Kubernetes object's routes, selectors and labels.
- *Redacting secret values in stored text or snippets by key name.* A `url` is a secret in one integration and not
  in another; a list of names guesses, the type system knows (decision 2 reads Alertmanager's own types).
- *A new table or column for sensitive symbols.* The table freeze; a kind-level flag in the dialect's own data
  suffices.

**Consequences.**
- kube-prometheus' dashboards, Alertmanager configuration and Grafana provisioning are navigable symbols where the
  index held one Kubernetes object each; alertmanager reads L3 excellent and grafana-dashboard L3 good (tier C).
- The doc-xref pass reads a Kubernetes YAML file a second time when it runs (O718).
- A Kubernetes Secret object's own snippet still serves its data (O717): pre-existing, out of this decision's reach
  until the kubernetes dialect is dispatched.
- No `ExtractorEpoch` bump is required by this record beyond the wave's one.

**Jev, weighed.** No ranking or judgment site here: what an embedded value is, is its dialect's sniff and decode,
deterministic; whether a field is secret is a type fact. Jev would be a guess where the answer is known. What would
admit it: a format whose secret fields are not typed anywhere (a free-form plugin `settings` map), where a judged
redaction might help; then the decision port, never a heuristic in the extractor.

**Revisit when.**
- The kubernetes dialect replaces k8sextract.go at dispatch: embedded documents move into its DocResult and the
  second read (O718) goes; a Secret object's own snippet is withheld (O717).
- A dialect for a format whose secrets are untyped is proposed (decision 2 needs another proof).
- An adopter embeds a third document kind (an OpenTelemetry Collector configuration in a ConfigMap,
  LB-Q-otel-collector-rest): decision 1 extends by data.

**Amendment (2026-10-10, wave h3; SR-76, O767).** Decision 3's rule is the file's, at the answering layer
(`internal/mcp/secret_withhold.go`): a definition in a file holding an entity of a sensitive kind, or a core
Kubernetes Secret (`Secret/<name>`, apiVersion `v1`), is answered without its snippet (`snippet_withheld`), and
references serves an occurrence in such a file without its line text (`text_withheld`). The Secret object's own
snippet (O717) and an embedding ConfigMap's or Secret's are withheld before the kubernetes dialect's dispatch, so the
first Revisit trigger's second half is met. `read_source` and `search`'s literal grep mode stay raw-bytes readers
(`docs/mcp-tools.md` "Secrets"); every tool on `/rpc/extended` is asked by SR-76's test.

## ADR-066: fathom is pure Go: Linux builds CGO_ENABLED=0, and darwin keeps cgo only for cmd/fathom's two memory readers (2026-10-10)

**Status.** Accepted 2026-10-10 (wave h4, item cgofree; owner K25 ruling 1). Supersedes ADR-013. Plan rows:
`docs/plans/language-breadth.md` LB-F395 and LB-F19 (design `docs/design/language-breadth.md` §11 step 4);
`docs/plans/cloud-sessions.md` CS-9. Closes future F1 (XT-6b) and question Q6; fires ADR-025's Revisit trigger (1).

**Context.** ADR-013 put general-language extraction on the CGO tree-sitter bindings and accepted a C toolchain at
build time because DuckDB (ADR-003) already imposed one. Both reasons are gone. SS-8 deleted DuckDB (ADR-025);
ADR-021 §4 and ADR-048 moved every tree-sitter language onto WASM grammars run by wazero; wave lf3 deleted the CGO
walkers once lang-parity read their dialects MERGE (LB-F390 to LB-F394, LB-F400). The last importer of
`github.com/tree-sitter/go-tree-sitter`, `internal/extractor/treesitter/`, was a package nothing imported, with no
tests. ADR-013's successor had to be measured, not assumed (§11 step 4: whether `CGO_ENABLED=0` builds follow).
What is left, read by `go list -deps` over cmd/fathom with cgo on: for linux/amd64 and linux/arm64, no non-stdlib
package carries a C source; for darwin, only cmd/fathom's `host_darwin.go` and `rss_darwin.go`
(`//go:build darwin && cgo`): `proc_pid_rusage`, `proc_listchildpids` and the memory-pressure and swap sysctls the
daemon's memory governor (RT-32) and its live RSS (DG-16) read. golang.org/x/sys v0.47.0 wraps neither libproc call.
Without cgo they fall back to `host_other.go` and `rss_other.go`, which read Unknown, disclosed.

**Decision.**
1. *Linux builds are pure Go.* `task build` pins `CGO_ENABLED=0` off darwin whatever the shell exports, the
   Taskfile's default is 0 there, and `scripts/cloud-setup.sh` builds `bin/fathom` and its tools with 0. Building
   fathom on Linux needs Go alone, and the binary is static.
2. *darwin keeps cgo for cmd/fathom's two memory readers and nothing else.* `cmd/fathom/cgofree_test.go` (CS-9)
   fails the gate on any non-stdlib cgo, C, C++, ObjC or SWIG file in cmd/fathom's dependency set for linux/amd64
   and linux/arm64 (read with cgo on, because under `CGO_ENABLED=0` go list silently drops cgo files; the
   `CGO_ENABLED=0` load must also resolve), and on any darwin cgo file but those two. `MACOSX_DEPLOYMENT_TARGET=14.0`
   stays for a reason measured now: without it ld printed no warning, but the cgo (external) link stamps the
   binary's minimum macOS as the build host's (minos 27.0 here) instead of 14.0; a pure-Go darwin build reads 12.0.
3. *`-race` is the one Linux use of cgo.* Go's race detector needs cgo there, so `task test` exports
   `CGO_ENABLED=1` and `task validate` on Linux needs a C compiler; the build does not. The Linux test build differs
   from the shipped one only in the standard library's cgo paths (net's resolver, os/user).

**Measured (2026-10-10; darwin arm64 host, Go 1.26.2, machine load 10 to 17 from parallel waves).**
- `GOOS=linux CGO_ENABLED=0 go build ./cmd/fathom`: amd64 84,810,959 B and arm64 78,352,754 B, both static.
  linux/amd64 with cgo on (zig cc as the C compiler): 84,878,515 B, dynamically linked against glibc;
  `CGO_ENABLED=0` is 67,556 B (0.08%) smaller.
- darwin `task build`: 80,852,882 B at origin/main (fb7d9f3f) and at this change: 0 B, because the deleted package
  was never linked. `deadcode ./cmd/...` 502 before and after, the same list.
- `go.mod` loses 7 require lines (go-tree-sitter, the c, javascript, php, python and rust bindings, mattn/go-pointer)
  and `go.sum` 28 lines.
- Cold builds, a private empty GOCACHE wiped between runs, mean of two alternating runs, before → after:
  `go build ./...` CPU (user+sys) 171.4 s → 159.4 s (−12.1 s, −7%), wall 42.5 s → 41.8 s; `go build ./cmd/fathom`
  CPU 150.8 s → 148.0 s, wall 40.3 s → 36.2 s (noise: the package was never in its graph); `go vet ./...` after
  the build CPU 96.9 s → 97.2 s (unchanged). The CPU saving is tree-sitter's C core no longer compiling; wall times
  moved within the load's noise.

**Alternatives rejected.**
- *Keep `CGO_ENABLED=1` everywhere* (ADR-013's status quo): a C toolchain to build a binary with no C of its own left,
  and a glibc-dynamic Linux binary.
- *`CGO_ENABLED=0` on darwin too*: the governor would read Unknown and turn its ladder off on the platform its daemon
  runs supervised (launchd). Wins if: a pure-Go path to `proc_pid_rusage` and `proc_listchildpids` exists.
- *Keep `internal/extractor/treesitter/` for a later use*: nothing imported it, and its require kept tree-sitter's C
  core compiling in every `go build ./...` and `go vet ./...`.

**Consequences.**
- An adopter on Linux builds with Go alone; the cloud VM's build needs no compiler, its gate still does (-race).
- ADR-025's Revisit when (1), "the sole remaining reason for `CGO_ENABLED=1`", fired: its decision stands, the
  reason it named is gone. F1 and Q6 met their own condition ("deleted when LB-F19 is proven").
- No `ExtractorEpoch` bump: nothing dispatched changes.

**Jev, weighed.** Whether a package carries C is a `go list` fact; there is no ranking or judgment to port. None.

**Revisit when.**
- A dependency needs cgo on Linux (CS-9 fails): retire it, or amend this record with the measured reason.
- A pure-Go path to `proc_pid_rusage` and `proc_listchildpids` lands (golang.org/x/sys or libSystem trampolines):
  darwin can drop cgo too.
- Go's race detector runs without cgo on Linux: `task test` drops its `CGO_ENABLED=1` and the gate needs no C
  compiler.
- F2 ships prebuilt binaries: the darwin minimum macOS and the Linux static binary are then release properties.

## ADR-067: Every file accounted for: role, runner, configurer, entry point and test entry are computed facts of a repository graph, delivery is repaired before content is added, verify reads attested runs and stays static, and features, references and ops concerns join it without a new engine (2026-10-10)

**Status.** Accepted 2026-10-10 (owner-architect under the owner's delegation, after an adversarial review the same
day, with the rulings recorded below). Numbered after wave h4's ADR-066. Owner notes of 2026-10-10, N1 to N11.
Design: `docs/vision/42-every-file-accounted-for.md`. Plan: `docs/plans/repository-facts.md` (RF-1 to RF-17, RF-M1
to RF-M7), with rows merged into test-intelligence (TQ-26 to TQ-28), test-certifications (TC-29),
governance-learning (GL-24, GL-M6), exploration-maps (XM-36, XM-37, XM-M8, XM-D10), served-not-kept (PR-13), reach
(RH-13), judgment-foundations (JF-25), feature-map (FM-15, FM-4 amended), incident-maps (IM-M0 amended),
telemetry-links (TL-15, TL-16) and language-breadth (LB-F451 to LB-F458, queue edits). Goal G36. Futures F68 and
F69, F37 amended. Invariants: I8 amended, I57 extended to call edges, I65 stated. Amends ADR-023 and ADR-055
(decision 8(c) and its Consequences bullet). Adds ADR-063 O11. The owner rulings it cites (K22, K23, K26) and the
web rulings W1 to W4 are committed in `docs/design/language-breadth.md` section 1.8 by the language lane (LB-F455),
the only lane that edits the language-breadth files. Reads ADR-016, ADR-043, ADR-044, ADR-048, ADR-049 decisions 1
and 2, ADR-050, ADR-051 decision 1, ADR-056, ADR-061 (proposed), ADR-062, ADR-064, the policy kit's and the review kit's resource-rule boundaries
as constraints. The evidence-export design of the same day (N12) is ADR-068.

**Owner-architect rulings at acceptance (2026-10-10).**
- *W3 (O482).* The oracle-blind cap applies per subject, so a typed subject cannot lift untyped code past its own
  grade (decision 15).
- *The RF-M6 guard.* The "heuristic edges never gate" guard covers the new `runs` and `configures` links from their
  first row. It extends to every heuristic call edge in the fleet only after RF-M6 publishes its count. The count is
  published whatever it reads, and a nonzero count ships the fleet-wide guard with a `### Breaking` line and a
  migration note (decision 3).
- *I8 and ADR-023.* Amended as decision 11 says. D0-1 retires.
- *ADR-063 O11.* Accepted. The upstream Kyverno policies a repository applies, their licence checked at use, stand
  in until the policy kit ships. Fathom builds no resource-policy evaluator.
- *K22, K23 and K26.* Their wordings are reviewed by the owner-architect when the language lane commits them.
- *Open to the owner.* An ops consumer with production manifests (else the selector join waits for its 2027-09-30
  kill date). The CI or review sink for SARIF and JUnit is ADR-068's open input.

**Context.** The owner asked for standard layers describing tests, scripts and configuration, for config and
script association, feature-to-code maps, reference implementations linked to specifications, operational
excellence layers, a cheap way to populate all of it, ways for fathom to make agents more capable, and the web and
scripting languages at their highest practical tier. Read against the tree at fb7d9f3f:

- Fathom's proof verbs are Go-shaped. `wired` reads n/a for a non-Go symbol, product entry points are Go `main`
  and `init` only, a test is a symbol named `Test*`, test layers exist only for Go test files, the evidence join reads
  only Go `Test*` functions, and the `certifies:` marker is Go-only.
- Non-code files are invisible to impact. `blast_radius` on a script the pre-push gate runs returns 0 symbols. The
  run rule (`ghaRunRefs`) has two callers, GitHub Actions and Jenkins.
- Verify reach is tier-blind and `wired` gates `--strict`, while I57 is enforced only for syslink links. A new
  heuristic edge would gate on arrival.
- Eight product rules decide whether a file is a test and two decide whether it is vendored. tsconfig's scope is
  computed at resolve time and discarded.
- Delivery is unexplained. From 2026-10-03 to 2026-10-10 the edit hook emitted on 78 of 3,367 file-target calls
  (2.3%) and on 5 of 963 Edit and Write calls, and 21,247 hook answers carry no reason, so whether that is a leak is
  unknown. 1,704 Bash writes were silent as `foreign-target`, a class mixing worker clones, gitignored drops and
  scratch writes, logged without a target path. The pin line skipped 744 of 745 checks, and the rule-outcome writer
  has written nothing since 2026-10-01 although JF-1 and GL-10 are proven (INC-27).
- Computed facts go unread. No caller passes coverage to the risk rank, and verify's `runtime_pass` is hard-coded
  Unknown while attested test runs sit in `test_runs`. I8 and ADR-023 define verify as static with `runtime_pass`
  always Unknown, so wiring it is an amendment.
- A layer (ADR-016) compiles a document corpus into cited claims. ADR-056 R1 and JP-X2 already refuse computable
  labels as model work, and the `ai-derived` tier does not exist (F7).
- Resource-shaped rules are refused by the review kit unless they join the policy kit by control id, and the review
  kit builds no infrastructure scanner or second resource-policy evaluator (its own boundary).
  The policy kit is unbuilt.
- The table freeze (ADR-049 decision 2) holds until RT-M1 reads PASS. RT-M1's last window failed on 107 minutes of
  swap-volume disk-floor refusals. The bench and model spend hold of 2026-09-29 holds.

**Decision.**
1. *Four existing kinds of record, no new container.* Every association is a fact (computed by the ingest), a claim
   (compiled from a governing document), a map entry (filed by a session) or an attested record (a producer's
   envelope, run, coverage report, imported finding or ledger row). No "semantic map" store, table or tool is added.
2. *The role facet.* One pure classifier, `repofacts.Role`, over a closed vocabulary (source, test, fixture, script,
   config, ci, build, iac, schema, migration, docs, generated, vendored, unknown) with the basis order `attribute`
   (`.gitattributes` `linguist-*`, root and nested) over `header` (Go's generated-code line and the ADR-063 O6 kit
   provenance header) over `dialect` over `linguist` (Linguist's vendor, documentation and generated data, pinned)
   over `convention`. The eight product test rules and two vendor classifiers call it before any new consumer does.
   Directory-walk skip lists, copies of a tool's own semantics and the bench graders are out of scope, the graders
   so that they stay independent of their subject. Computed on read, no store column while the freeze holds.
   `unknown` is counted and printed. Only convention roles are graded (RF-M1, the `test` role against each runner's
   own collection). The other bases are their source's answer and claim no reading.
3. *`runs` edges, guarded from their first row.* Verify's `reachable_from` and `wired` never pass on a `runs` or
   `configures` link, and I57 is extended to call edges, enforced by a test. The guard over every other heuristic
   call edge in the fleet (RF-5) waits on RF-M6, which counts at $0 the proven fleet rows whose reach passes only
   through a heuristic edge. The count is published whatever it reads, and a nonzero count ships RF-5 with a
   `### Breaking` line and a migration note. The run rule gains callers (Taskfile `cmds`, `package.json` and
   composer scripts, Makefile recipes, lefthook, pre-commit, GitLab CI `script:`, Dockerfile `RUN`, `ENTRYPOINT`
   and `CMD`, Kubernetes container `command` and `args`), command words (`go run`, `go test`, `node`, `python`,
   `python -m`, `npx`, `tsx`, `php`, `vendor/bin/*`, `pwsh -File`, `bash -c` once) and a file-level node for a
   script with no function. Heuristic tier in the existing edge tables, labelled. `blast_radius` and `test_impact`
   follow them and say so.
4. *`configures` facts.* A config file's declared scope (tsconfig `include`, `files`, `exclude`, `extends`,
   `references`, `.editorconfig` sections, workspace members, Dockerfile `COPY` sources, Nx and Turborepo inputs)
   is an observation of its own file (the ADR-064 precedent). Membership is computed at read time by
   nearest-ancestor resolution, never stored per governed file, and answered at the existing tier `heuristic`. No
   new tier. Tool configs such as eslint, jest and vite are tech-pack data after ADR-061 is accepted. Env and config
   provide-and-consume stays SG-20 and SG-21.
5. *Non-Go entry points and test entries, informational first.* `wired` reads product entry points from package
   manifests (including composer `bin`), Python main guards, Cargo targets, Java and C# mains, and scripts a `runs`
   edge reaches from CI or a task. The non-Go verdict is printed and never changes a row's status until RF-M7 has
   counted the fleet rows it would flip and a later change carries that count, a `### Breaking` line and a migration
   note. Test intelligence reads pytest, jest, vitest, mocha, JUnit, xUnit, NUnit, PHPUnit and Rust test entries,
   and the existing join `JoinCasesToSymbols` (TC-3) is extended past Go to them, never copied. A non-Go test reaches
   and is selected, and certifies nothing until TC-26 lands the marker for its language.
6. *No compiled "standard layers".* Tests, scripts and configuration are the facets of decisions 2 to 5, served by
   existing verbs. The model-shaped residue (purpose text, concept tags, test kind beyond signatures) merges into
   F37, amended. Invariant I65 adds one clause to ADR-056 R1: the `unknown` residue of a file-fact rule is counted
   in every reading and answer that uses the facet.
7. *Onboarding prints a priced plan and spends nothing, inside the existing dry run.* RH-11's `fathom init
   --dry-run` gains a priced section (RH-13): the deterministic facets at $0, each compile layer priced with IO-8's
   2-to-8 band (`internal/semantic/compile.go`), and each decision-port site "unpriced" until a per-site estimator
   (JF-25) exists. JF-25 prices through `internal/cost` (PE-16), never a second table. Consent is per line. No new
   flag.
8. *Features merge into the feature map (ADR-055).* Role, run-by and configured-by join FM-4's column list.
   Co-change clusters become an FM-3 candidate source that is never written (FM-15). No sequencing change.
9. *Reference implementations are a map kind, deferred (F68).* An exploration map whose anchors point into a service
   ingested from an operator- or agent-made clone, flagged `reference`, pinned at that service's commit, carrying a
   licence from a pin manifest that reuses the calibration corpus shard schema, linked to spec IDs, advisory only.
   Fathom never fetches (I56). Built when a $0 transcript scan (`git clone`, `gh repo clone`, WebFetch of
   `github.com` URLs) shows one upstream researched in at least 3 sessions within 30 days across at least 2
   repositories, or the owner names a consumer. Preserved now: a map entry keeps its service for both anchor forms
   (span paths carry none today, and `NormalizeSymbol` drops `svc::`).
10. *Delivery before content.* The joins land in this order: the rule-outcome writer restored and every silent hook
    answer given a reason (GL-24), a destination class on the edit hook's beat and then the clone and worktree fold
    (XM-36, XM-37), a HEAD stamp for the pin check (PR-13), coverage into the risk rank from a named source with no
    store (TQ-26), attested runs into `runtime_pass` (TC-29, decision 11). Stored churn reaches `localize` only as a
    third arm of IM-M0, never as its own row. Then the facets into impact, wiring and review, then the file passport:
    SR-60's pre-edit line (`editHookBlastLine`) extended at a session's first edit of a file with role, run by,
    configured by, certifying tests and map pointers, at most 60 of the edit hook's 320 payload tokens (ADR-016
    Q21), dropped before spec lines, never displacing a rule, and the same block from `symbol_context` on a file
    path. No new MCP tool. The passport's reading (RF-M4) is a lift over a pre-ship base rate. No adherence claim is
    made from the owner's wave traffic alone: the general case (one repository edited in place, git worktrees) is
    reported separately and claimed only at 100 first touches or more.
11. *Verify reads attested runs and stays static: I8 and ADR-023 amended.* Static means verify reads attested
    evidence and never executes a test or a command. `runtime_pass` reads the newest attested run in `test_runs`
    for a row's certifying tests, Pass or Fail with the run's commit and age, Unknown when none exists, informational,
    never changing a row's status. D0-1 (a `cmd` oracle that would run commands) is retired as superseded. The
    `TestCmdVerify_*` tests that pin Unknown are updated in the same change.
12. *Operational excellence.* Fathom supplies facts (Kubernetes per-container requests, limits, probes, init
    containers as their own fact, replicas, read from all three pod paths: `spec`, `spec.template.spec` and
    CronJob's `spec.jobTemplate.spec.template.spec`), membership (policies through `policyref.go`, monitors through
    the shipped selector joins, served as observed-by, TL-15), delivery at the edit and proof by certifying tests.
    Resource-shaped rules belong to the policy kit or, until it ships, the upstream Kyverno policy library a
    repository already applies, its licence checked at use. The review kit owns review judgment, severity, dispositions
    and typed criteria, over practice, process and artifacts. A tech pack never carries a resource rule, and fathom
    builds no resource-policy evaluator. ADR-063 gains O11 (resource policy: delegate to the policy kit). Observability
    is the second ops arm: alert and metric reach a workload only through Prometheus' own entities and monitor
    selectors (K19), and metric-to-emitter stays F66. Only the per-container facts and observed-by are built now.
13. *Correction of ADR-055 decision 8(c) and its Consequences bullet.* The review kit's concern packs reach the edit
    through the findings outbox import (ADR-040). A kit's guards and formats may ride tech packs once ADR-061 is
    accepted. A resource-shaped rule stays the policy kit's. No pack-to-obligations compiler exists or is built until a
    pack consumer exists.
14. *Default-on is earned by a reading.* A deterministic facet becomes default-on, behind an opt-out key, when it is
    $0, egress-free, byte-stable, inside the freeze and the hook bounds, adds no tool, and its reading holds:
    precision at least 0.95 with a Wilson lower bound at least 0.90 across at least three ecosystems, ingest at most
    +3% wall and +2% store (or a K26 ruling), and its named consumer's metric holds (vision 42 section 8 names one per
    facet). Above +3% wall a facet is computed at query time. A judged site climbs off, opt-in, then offered by
    default at onboarding (one consent per repository), the last rung only after J0 PASS, a calibration lower bound
    at least 0.90, a measured cost at most $0.25 per 10,000 files, an estimator within 2 times, a positive consumer
    A/B, F7 if stored, and the spend hold lifted. "On whenever a provider is configured" is F69. A separate agent that
    generates decision-port inputs is refused.
15. *Web, scripting and ops formats.* The queue edits of vision 42 section 9 are adopted, landed by the language
    lane. Language rulings are named W1 to W4 (they collided with ADR-056 R1 to R8): W1 (HTML L2 is same-document
    IDREF references), W2 (lightningcss is tier A for what it attests), W3 (O482: the oracle-blind cap applies per
    subject) and W4 (a format's own compiler or linter is its reference parser) are accepted and committed in the
    language design before any holdout reading (K19). Lua, Perl, Blade, Astro and Jinja2 go to T1 (T2 is build,
    package and CI). Jenkinsfile goes to L3, and Kubernetes, GitHub Actions and Helm each get an
    excellent-or-ceiling row, ahead of the smaller languages. PHP's L2 ceiling is restated: scip-php is tier A, and
    excellent waits on its 1,869 unexplained pairs.
16. *Dependency mapping* stays as decided (ADR-050, ADR-063 O1, I56). RT-M1 reading PASS is named the critical path
    of the roadmap. At most two waves run at once, and none starts during an RT-M1 window while the swap volume has
    under 15 GiB free.
17. *Goal G36, every file accounted for*, is registered with $0 readings (RF-M1 to RF-M3, RF-M5). RF-M5's 30 files
    are a seeded random draw whose seed and subject SHAs are committed before the probe runs.

**Alternatives rejected.**
- *Compiled layers for tests, scripts and configuration.* A tier citing no document, per-repository cost, ADR-056
  R1 and JP-X2.
- *Model or Jev labels for roles, runners or configurers.* Computable. A model is kept for the counted residue only.
- *"Three containers, never a fourth."* Attested records were already a fourth kind.
- *Grading Linguist-derived roles against `github-linguist`.* Precision 1 by construction.
- *A `file_stats.role` column now.* The freeze. Computing on read costs one path match per answered file.
- *A `declared` resolution tier.* None exists. `heuristic` already never gates once the guard holds.
- *`runs` edges with no guard, and non-Go `wired` gating at once.* The first gates on a heuristic edge, the second
  breaks the pre-push for every non-Go row without notice.
- *One stored edge per file a config governs.* A root tsconfig would add thousands of rows per repository.
- *A new `init --plan` flag.* Duplicates RH-11's `--dry-run`.
- *`runtime_pass` wired without amending I8 and ADR-023.* A silent contradiction of accepted records.
- *Churn wired into `localize` on its own row.* It is IM-3's hop, gated on IM-M0, and 180-day churn is not recency.
- *A reference-implementation feature with its own verb, a `git:` contract key now, or fathom cloning upstreams.*
  Law 4, ADR-056 R6 and I56. A map kind covers it, and a key rides ADR-050's additive kinds if F68 promotes.
- *An ops kit, a fathom rule catalog, fathom running kube-linter or Polaris, or a resource predicate in a tech pack
  (the earlier F52 static-scope amendment).* SV-X7, ADR-055 decision 7, ADR-061's proposed invariant (a), and the review kit's
  resource-rule boundary.
- *A label join from an alert or metric to a workload.* K19's Stage A kill.
- *Building the pack-to-obligations compiler ADR-055 decision 8(c) assumed.* No pack consumer exists (P20).
- *Onboarding that compiles or judges by default.* O8 under-reported a compile 25 times, and spend is ask-first.
- *Default-on judged sites whenever a provider is configured.* Amends JF-4 and ADR-056 R2 without a single
  calibrated site.
- *Feature-map v0 on inventory keys now.* RT-M1 may read PASS on its next window. Reconsidered on 2026-11-15.
- *Adding passport content before delivery is explained.* The hook's silences carry no reason.
- *A 120-token passport bounded by the primer cap.* I12 bounds the primer. The edit payload is 320 tokens, and 120
  of them is 37.5%.

**Consequences.**
- Impact, wiring and test selection answer for scripts, CI, task files and the languages K23 puts first. Search
  flags and test detection change where the unified classifier disagrees with an old copy (bounded by RF-M1's 2%
  rule).
- `fathom verify` may change verdicts twice, each announced: when the fleet-wide RF-5 guard lands (rows reached
  only through a heuristic edge, counted by RF-M6) and, later, when non-Go `wired` gates (rows counted by RF-M7).
  Each carries a `### Breaking` line and a migration note if its count is nonzero. Until then the non-Go verdict is
  informational, and the new `runs` and `configures` links never gate from their first row.
- I8 now reads "static means reads attested evidence, never executes", and `runtime_pass` can read Pass or Fail.
  The `TestCmdVerify_*` tests change with it. D0-1 is retired.
- The edit hook's payload gains at most 60 tokens per file per session, inside the 320-token ceiling, never at a
  rule's expense.
- `review_diff` gains dimensions for config, script and CI diffs, heuristic and never gating.
- Ingest work grows by the run-rule callers and the config scope observations. The facets move to query time if
  ingest grows more than 3%.
- PR-M1's 30-day record clock restarts when PR-13 lands. GL-M2's clock starts when GL-24 lands. G21 (review
  2027-01-15) is at risk until then.
- Record defects are corrected in the same change: ADR-055 decision 8(c) and its Consequences bullet, the silent
  rule-outcome writer (INC-27 through `intent-incident`), the KR-11 and KR-12 inconsistency, and two checked boxes
  whose proof never existed, VB-19 and CX-17, found by ADR-068's reading and reopened.
- K22, K23 and K26 move from an operator note into `docs/design/language-breadth.md` section 1.8 when the language
  lane lands LB-F455, so every record that cites them resolves.
- No `ExtractorEpoch` bump is required by this record. The waves that build decisions 3 to 5 and 12 bump it once
  each, by the concurrent epoch rule.

**Jev, weighed.** No new site. Roles, runners, configurers, entry points and test entries are rules. Ordering an
overflowing passport would be a re-rank, and the obligations re-rank A/B read negative. Matching a reference to a
spec would be generation. The memory and leak residue is judgment in the review kit's criteria lane. What would admit
Jev: RF-M1's unknown residue above 5% of files on a subject while J0 reads PASS, then F37's first template, "role
among declared layers", opt-in per repository.

**Revisit when.**
- RF-M1, RF-M2, RF-M3, RF-M4 or RF-M5 reads CUT: the row it gated is removed in the same change.
- RF-M6 or RF-M7 reads a nonzero count: the change that ships the guard or the gating carries the `### Breaking`
  line and the migration note.
- RT-M1 reads PASS: a role column is weighed if a consumer measured the cost of filtering without one, and SG-2,
  the feature map and the env and config links proceed. RT-M1 still FAIL on 2026-11-15: feature-map v0 on the
  ADR-044 inventory keys is weighed.
- ADR-061 is accepted: tool-config `configures` readers are weighed. *Fired 2026-10-19 (ADR-061 accepted).*
- J0 reads PASS and the spend hold lifts: F37 and F69 are weighed. J0 reads FAIL: both stay down.
- A consumer with production Kubernetes manifests is named, or the policy kit lands its first control-id join: the
  selector join is weighed, and membership reads the policy kit's controls instead of the upstream Kyverno library. No
  consumer by 2027-09-30: the selector join is dropped.
- Census E reaches 0.25 and the owner records an F59 amendment: F66's metric-to-emitter join is weighed beside
  observed-by.
- A non-Go service ingests a test kit envelope: TC-26 fires and non-Go certifying tests are built.
- F68's baseline count fires, or 2027-01-31 passes without it.
- The owner reverses W1, W2, W3 or W4.
- Edit-hook emission on rule-scoped file edits stays under 5% after XM-37, read with GL-24's reasons: rule scoping
  is fixed before more delivery.

**Amendment (2026-10-11, wave rf2): two Revisit-when conditions fired.**
- *RF-M1 read CUT, and so did its one re-read RF-M8 (the owner-architect's ruling R1,
  `docs/bench/readings/repository-facts/roles-r1.md`).* Decision 2's classifier (`repofacts.Role`, its vocabulary
  and the `attribute`, `header`, `dialect` and `linguist` bases) never had a product entry, so it was deleted rather
  than kept unwired, and RF-1, RF-3 and RF-4 are refused. What stays is RF-2: the eight product test rules and the
  two vendor classifiers call one test and vendor rule in `internal/repofacts`. Serving a role again needs a new
  classifier and its own reading.
- *RF-M6 read 9.* RF-5 shipped with the `### Breaking` line and the migration note
  (`docs/bench/readings/repository-facts/reach-guard-flips.md`). Every call edge outside Go's typed pass is
  heuristic today, so a non-Go `reachable_from` no longer passes until its language gains a typed pass.

**Amendment (2026-10-11, ADR-069): decision 12's build limit widens.** "Only the per-container facts and observed-by
are built now" widens to preStop, terminationGracePeriodSeconds, strategy, minReadySeconds,
progressDeadlineSeconds, affinity and topology spread, env names and `valueFrom` references, and arg flag names.
Env values and arg values are withheld under ADR-065 decision 2, except two allow-lists of non-secret keys: the
retry keys `AWS_RETRY_MODE`, `AWS_MAX_ATTEMPTS` and `AWS_NEW_RETRIES_2026`, and heap flags such as `-Xmx`. A sentinel
planted in a fixture workload's env value and arg value appears in no row of any store table and in no receipt
(WAE-13). Owner-architect ruling D16 of 2026-10-11, flagged to the owner because it widens a decision 12 limit.
Resource rules stay the policy kit's; fathom grades nothing.

## ADR-068: Portable receipts: receipts grown up, so a stranger checks fathom's evidence with git and replays it without fathom's state, in formats other tools already read (2026-10-10)

**Status.** Accepted 2026-10-10 for waves 1 and 2 (owner-architect under the owner's delegation, ruling EVX D13,
after an adversarial review the same day). Waves 3 to 5 are decided in shape and gated: the in-toto record (wave 3)
waits on EVX-G3, and the recipe and replay (wave 4) and the projections and trace pack (wave 5) on EVX-M3. Owner
note N12 of 2026-10-10. Design: `docs/vision/43-portable-receipts.md`. Plan: `docs/plans/portable-receipts.md`
(EVX-, 51 rows). Serves goal G25 (CX-M1, CX-M2). Grows ADR-034 (receipts) and amends no record. Reads ADR-011,
ADR-035 decision 4, ADR-040 decision 6, ADR-043 decision 5, ADR-049 decision 2, ADR-051, ADR-063 (O4, O9) and
ADR-065 as constraints, and owner decisions QK1 and K5. Reopens VB-19 and CX-17, whose proof never existed.

**Context.** The owner asked whether fathom can gather evidence any third-party tool can use (review tools,
compliance, incident reviews): a standard record of the query so it can be run again, several export formats,
plain text among them, usable by a reader with no access to fathom's store, hashing or better so the evidence stays
linked to its source, and a priority call. Read against the tree on 2026-10-10:

- Part of it ships. `fathom export scip` (VB-32) writes the symbol and typed-edge mapping as a standard SCIP index.
  `core.Receipt` and `fathom receipt verify` re-derive callers, references, symbol location and certification reach
  for Go from a bare git checkout (VB-20, VB-21 read 50 of 50). `reviewkey.Key` digests review inputs. One SARIF
  emitter serves seven callers, and two risk converters duplicate each other.
- Nothing on the main path produces a receipt, no fact carries a byte-level anchor, and no record names its query
  with the parameters and inputs that shaped the answer.
- `receipt verify` needs the fathom binary but no daemon and no store, so the honest phrase is "without fathom's
  state". Its toolchain rung runs go/packages with `os.Environ()`, so a module missing from the cache is downloaded:
  an I56 defect on a live path.
- VB-19 is checked and claims per-fact anchors, while the wire carries only `resolution` and `index_commit`. CX-17
  is checked and claims `trace verify` recomputes at the pack's commit, while it reads the current store and working
  tree (`cmd/fathom/trace.go:296`).
- The git watermark is the bare HEAD while ADR-041 decision 4 re-extracts an edited file in place, so an answer can
  come from uncommitted bytes. The index stores `FingerprintHash` (raw working-tree bytes, epoch-salted), not git
  blob bytes, and the two differ under autocrlf, eol, ident, working-tree-encoding or LFS.
- The review kit's bridge takes seven source-binding inputs, its `SourceFingerprints` are `FingerprintHash` values, and
  its `SpanRef` is shaped to be swapped for agentic-kit's `evidence-span`. MCP serves no per-request `_meta`, so an
  agent cannot request a recipe through it.
- No consumer outside the owner's own code is named. Kubernetes admission engines check attestations on image
  digests, not git blobs. Observability export is refused (IM-X4).

**Decision.**
1. *Grow what exists, no new subsystem.* ADR-034's receipt carries anchors and later a record, `reviewkey` carries
   the recipe and the replay explanation, `FingerprintHash` names each file's indexed state, and the one SARIF
   emitter gains provenance. `fathom export receipt` sits beside `fathom export scip`. Checking, replaying and
   rendering stay under `fathom receipt`. No new top-level verb, no MCP tool, nothing stored.
2. *The record is an in-toto Statement v1 with one fathom predicate, in wave 3.* ADR-063 forbids a second result
   format, so the fathom-owned part is a predicate inside an existing envelope, as the test kit does it. A general
   predicate needs a second consumer (P20), so it waits on EVX-G3. Its shape is fixed now: a `facts` list (not
   `claims`, an O9 word), the commit subject `{name: "gitCommit", digest: {gitCommit}}` that fathom's own inbound
   reader also reads, a CUE schema with valid and invalid pairs, RFC 8785 bytes with integers only, and a producer
   in agentic-kit's `evidence-producer` shape. The predicate URI is an owner call (Q-EVX-1), and it names no host or
   organization and never `urn:fathom:`.
3. *The evidence unit is a fact with git-native anchors.* An anchor carries the commit and object format, the
   repo-relative path and line range, the git blob id, the excerpt sha256 by the review kit's `SpanRef.ContentHash`
   formula, a bounded excerpt and the file's `fathom_fingerprint`. Its state is `committed`, `uncommitted` (the
   index read other bytes than the commit holds), `filtered` (git's filters change the bytes, so no git rung) or
   `withheld` (a secret-bearing or suppressed file gets no excerpt and no digest, ADR-065). `--inclusion` adds the
   commit and tree objects along the path, so blob-at-path checks with no clone. Git is the Merkle tree, so fathom
   builds none.
4. *Every fact says who can re-derive it.* `rederive.level` comes from a closed table per fact kind, never the
   producer's say-so: `git`, `toolchain:<name>` (`go/types` and `go test` today) or `fathom@<version>`. A judgment
   never enters a receipt (I62). A cross-boundary link below the typed tier never renders as an error (I57). An
   absence fact carries its read set and renders as a lower bound when reads are missing (I38). Git proves the text
   is there, never that it is a definition.
5. *The recipe is a review key over the query's inputs (wave 4).* A `reviewkey.Key` over its six components plus
   `params` (the tool, every parameter with its default filled, `budget_bytes`, refs and relative times resolved),
   plus the inputs reviewkey misses (the service ignore file by role, store-only inputs by digest, one watermark per
   service for a cross-repo answer). An unresolvable input reads `Unknown`. The result digest covers the canonical
   structured result, never the envelope's load-dependent fields. No query language.
6. *Replay answers same, changed or cannot reproduce, each with why (wave 4).* Exit 0 same, 1 changed (explained by
   `reviewkey.Diff`, or unexplained as a named determinism defect) or invalid, 2 cannot reproduce with one reason
   from a closed list. At the recipe's commit it uses the live index. Another commit needs `--scratch`, a `git
   archive` into a temporary directory, never a worktree.
7. *Tamper evidence is layered, and the operator's signer signs.* The file's sha256, a sha256 per fact and git
   object ids give integrity. Authenticity is the operator's tool (`cosign attest-blob`, `cosign sign-blob`,
   `ssh-keygen -Y sign`), each with a key or KMS and no transparency log. Fathom holds no key, verifies no
   signature, makes no network call and writes no wall-clock time unless `SOURCE_DATE_EPOCH` or `--observed-at`
   sets one.
8. *Formats are one-way projections, each carrying the source's digest.* SARIF for findings-shaped facts only,
   Markdown and plain text, and a POSIX `checks` script that needs only git, `head`, `tail` and a sha256 tool. A
   JUnit projection of `fathom verify` is built only when EVX-V1 names a JUnit-reading sink. HTML and OSCAL wait for
   a named consumer.
9. *The first producers are the ones with a consumer.* Wave 1: all seven SARIF callers through one provenance-aware
   emitter, the duplicate risk converters merged. Wave 2: `fathom export receipt` for the four Go kinds. Wave 3:
   `fathom review` and the change risk receipt as records, which the review kit binds. Wave 4: any agent-surface tool
   through the recipe. Wave 5: the trace pack.
10. *Nothing stored, no new table, no MCP tool, no new parameter, no wire change.* `fathom export receipt <tool>
    --args <json>` runs the tool through an in-process server over the store (the `instrument --adoption`
    precedent), and dispatch captures the recipe where the defaults are known.
11. *Privacy by construction.* A receipt names no host, URL, organization, absolute path or user name. The service
    is redacted by default (`--keep-service` opts in). Repository identity is optional. Excerpts are bounded to 40
    lines (`--no-excerpts` keeps digests only). One allowlist constructor builds every exported receipt, and a
    privacy-scan row checks the golden set.
12. *Call it a receipt, and its list `facts`.* "Receipt" has been fathom's word since ADR-034. "Evidence", "claim"
    and "pack" fall under O9 and K10. The anchor aligns with `SpanRef` and its planned `evidence-span` successor.
13. *Priority: two small waves now as fillers, then gated (owner-architect ruling).* Waves 1 and 2 (about 5.5
    worker-days, $0) run beside the repository-facts waves, and language excellence stays the main line. Wave 1
    also takes `receipt verify` offline (`GOPROXY=off`, `GOFLAGS=-mod=readonly`, EVX-6), closing the I56 defect.
    The record waits on EVX-G3, recipe and replay on EVX-M3, and the projections and trace pack on EVX-M3. A medium
    feature in slices, about 16.5 worker-days in all, not a big near-term bet.

**Alternatives rejected.**
- *A fathom bundle format.* ADR-063 forbids a second result format.
- *SLSA VSA as the predicate.* It attests SLSA levels about an artifact, not facts about code.
- *W3C PROV, CycloneDX or SPDX annotations, OpenVEX.* None fits a code fact.
- *A public transparency log or keyless signing by default.* QK1 and I56.
- *Fathom holding keys or verifying signatures.* The signer's tools own both (ADR-043 decision 5).
- *A query language or mapping DSL.* Vision 29's do-not list. SCIP already exports the mapping.
- *Exporting the store or an index snapshot as evidence.* K5.
- *A Merkle tree over facts now.* The flat fact-id list proves membership (EVX-D3).
- *Query results in SARIF.* Code scanning would show them as alerts.
- *An `export_evidence` MCP tool, a tool parameter, or a recipe through `_meta`.* P4, and agents cannot set
  `_meta`.
- *Wall-clock timestamps.* They break byte identity.
- *An incident-tool export, forge posting or a blocking conclusion.* IM-X4, ADR-040, CX-8.
- *The record in wave 2.* P20: a general predicate waits for a second consumer.
- *A Kubernetes admission consumer for the DSSE envelope.* Policy engines check image digests.

**Consequences.**
- VB-19 (`docs/plans/verbs.md`) and CX-17 (`docs/plans/change-and-compliance.md`) are reopened `[ ]` with their
  reasons in the same change: done means proven.
- `receipt verify` stops reaching the network (EVX-6), and a private dependency needs the operator's own module
  cache, documented on the receipts page.
- The seven SARIF outputs gain provenance and stable fingerprints, and the two risk converters become one.
- An anchor can read `uncommitted` or `filtered`, which `--require-clean` refuses: an answer from uncommitted bytes
  is named, not hidden behind HEAD.
- No table, column, cache, background job, MCP tool, parameter or wire field is added. No `ExtractorEpoch` bump.

**Jev, weighed.** No site. Every field is computed or read. A model-written summary in a receipt or its Markdown is
refused: generation is the port's weak side (ADR-056), narrative is a lens (P14), and a judgment never enters a proof
surface (I62). With provider none, everything here holds.

**Revisit when.**
- EVX-V1 names the CI or review sink that consumes SARIF or JUnit (an open owner input: GitHub code scanning needs a
  paid licence on private repositories, reviewdog, Jenkins Warnings NG, the check-run payload): a JUnit sink builds
  EVX-D2, and the named sink is EVX-K1's instrument.
- The owner picks the predicate URI (Q-EVX-1, an open owner input needed only at wave 3).
- EVX-G3 records two consumers, or one the owner did not write: wave 3 starts.
- EVX-M3 reads KEEP: waves 4 and 5 start. CUT: they move to futures and the record stays as `receipt verify`'s
  input.
- EVX-K1 reads CUT (CX-M1 not PASS within 60 days of wave 1): wave 5's SARIF render is refused, and the SARIF sink
  stops counting toward EVX-G3.
- EVX-M1 reads CUT: the "without fathom" claim and the `checks` projection go, anchors and SARIF stay.
- The median receipt for one `fathom review` on this repository exceeds 256 KB, or export exceeds 2 s warm:
  excerpts become opt-in.
- EVX-M2 reads CUT for a tool: replay for that tool is withdrawn and renders "replay unreliable".
- A kit ships a code-evidence predicate, or the review kit asks for its own: fathom adopts it and retires its own
  (ADR-063's revisit).
- An adopter or regulator rejects the evidence pack format (ADR-051's trigger).

**Amendment (2026-10-11, ADR-069 decision 4): decision 4's closed kind table grows by two.** The kinds `fact` (a
concern fact, an observation of its own file) and `join` (a cross-file join computed at request time) are added,
both at `fathom@<version>`: git proves the cited text, never the structure a parser read from it. An absence fact
carries its read set and renders as a lower bound when a read is missing (I38). No new verb, tool or format:
`fathom export receipt --kind fact|join` sits beside the four Go kinds of EVX-9.

## ADR-069: The evidence plane: concern facts and joins serve review, compliance and incidents, deploy state is a declaration, fathom instances connect by shipping index snapshots and never by calling each other, and the core reads named paths and listens on loopback (2026-10-11)

**Status.** Accepted 2026-10-11 for decisions 1 to 10 (owner-architect rulings of 2026-10-11 on the evidence-plane
assessments: D4 to D10, D13, D15 to D17 and D19, and the answer to the owner's question of 21:40Z about live
per-service instances). Decisions 11 to 15, index snapshots, are decided in shape and parked: no phase starts
until the owner prioritizes it, and no earlier than war1 landing and RT-M1 reading. Their environment daemon (a
network-reachable `serve-http --read-only --lineup`) also waits on the owner's answer to U1, which narrows the
hosted non-goal and amends law 9; nothing here decides U1. Vision: `docs/vision/44-evidence-before-the-incident.md`.
Design: `docs/design/index-snapshots.md`. Plans: `docs/plans/well-architected-evidence.md` (WAE-),
`docs/plans/index-snapshots.md` (IXS-). Goal G37. Futures F70 to F74; F3, F4, F27, F32 and F59 amended. Amends
ADR-067 decision 12 and ADR-068 decision 4. Assessments: `docs/assessments/2026-10-11-reviews-and-incidents.md`,
`2026-10-11-index-snapshots.md`, `2026-10-11-making-the-vision-happen.md`. Reads ADR-011, ADR-017, ADR-040,
ADR-041 decision 4, ADR-050, ADR-053, ADR-055 decision 7, ADR-056, ADR-058, ADR-063, ADR-064, ADR-065 decision 2,
ADR-068, I30, I56, I62, P9, P20 and SR-17 as constraints.

**Context.** The owner asked for fathom as the review kit's evidence engine for well-architected, compliance and
incident-prevention catalogs; for fathom in incident investigation, RCA and agent-led mitigation; for indexes kept
fresh by CI/CD and shared across teams; and then whether live per-service instances, networked to their
dependencies' deployed versions, would serve the CD gate and incident investigation. Read against the tree on
2026-10-11:

- Dialect facts exist but are consumed only inside passes (`internal/fusion/alertroute.go:397,515`). Prometheus
  facts are labels only; Alertmanager facts are receiver and continue. Kubernetes per-container facts are LB-F451,
  open. Third-party call sites are not stored and Go skips composite-literal keys. IAM, Kyverno, Gatekeeper, Rego
  and Azure Policy dialects exist but join nothing to workloads or code.
- The review kit's reliability pack has three findings, all off, with no checks, and its fathom adapter answers only
  `verify-plan`. An adopting platform's change-risk tierer already tiers IaC previews and manifest diffs.
- The findings importer records `SourceRevision` while the product hashes cited lines from the working tree.
- Stores are portable (ADR-017) and read-only mounting is proven (GKE-MH-1), but federation over mounted stores
  covers obligations only (GKE-MH-3); code tools read the daemon's own store. Admission is loopback-only; the auth
  row F8 waited on was refused and hosted-modules mode deleted for zero use (GKE-MH-7, SR-17).
- `strictSurfaces` is not a security boundary: bare `/rpc` serves the full registry, and a drifted read queues a
  re-ingest.
- The store spec names one machine-local field, but `ingest_state.path` and `file_stats` mtime and inode are
  machine-local too.
- `ExtractorEpoch` is 62 and changed in 29 commits between 2026-09-11 and 2026-10-11; every bump re-extracts every
  file.
- No code models a deployed commit; `--deployed` is designed for incident maps and unbuilt.

**Decision.**
1. *Concern facts are observations of their own file, served by existing tools.* No table while the freeze holds
   (the ADR-064 precedent). Every fact carries ADR-068 anchors and a coverage statement (`complete|incomplete`,
   extractor, tier, read set).
2. *Secret-bearing values are never selected* (ADR-065 decision 2). Env facts are names and `valueFrom`
   references, never literal values, except an allow-list of non-secret retry keys; arg facts are flag names with
   values withheld, except an allow-list of heap flags. A planted sentinel appears in no store row (WAE-13). This
   is ADR-067 decision 12's amendment.
3. *Joins are computed at request time, never stored* (ADR-058 decision 2): probe to handler to network callee;
   workload to monitor to alert to receiver; retry and timeout along a route chain; IAM grant to service account to
   workload; public route to handler; workload to the policies that select it.
4. *Facts and joins leave fathom as receipts.* ADR-068 decision 4's closed kind table gains `fact` and `join`,
   both re-derivable at `fathom@<version>`: git proves the text, never the structure. An absence fact carries its
   read set. No new verb, tool or format.
5. *The review kit judges; the change-risk tierer tiers; the policy kit rules.* Catalog, severity, the library-defaults pack,
   pass/fail, findings and admission stay in the review kit (ADR-040, ADR-055 decision 7, ADR-063 O2). Change-risk
   tiers stay in the adopter's change-risk tierer, which may take fathom concern deltas as named reasons. Resource and security rules
   and framework crosswalks stay with the policy kit (O11). Fathom never grows a deploy-gate or readiness verb. The PR
   ratchet (concern deltas against the merge-base) is the default delivery.
6. *The deploy gate is fail-open on fathom.* A fathom outage, or a missing or stale index, admits with a recorded
   exception; a rollback to an evaluated commit and the tierer's break-glass tier admit; the evaluation follows.
7. *Deploy state is a declaration.* A per-call `--deployed/--previous`, a GitOps repository indexed as a service,
   or an operator-named image provenance file (a provenance-recording build path; a path such as apko records none). Nothing about a
   deploy is stored; attach stays refused (IM-X2). A lineup the operator's deploy job writes, read once at a
   daemon's start, is a further declaration in decision 14's shape; whether a lineup change stays clear of IM-X2 is
   the owner's ruling, and if not, phase 5 waits on a new ADR.
8. *Incidents.* Fathom is a read-only context source for an external investigating or mitigating agent through
   its existing tools. It never executes, proposes or records a mitigation (IM-X3, IM-X9). A rollback dimension of
   `review --since` extends incident maps 6.3's removed-commit list and waits on IM-M0 BUILD.
9. *Instances connect by shipping immutable commit-pinned index snapshots, never by query-time RPC between
   daemons, until one of F3's amended triggers fires.* An index snapshot is exported on merge, published by the
   operator, and named by a lineup on deploy; a lineup change rolls the environment daemon to a new pod on the new
   lineup. Cross-service joins run in the one process that holds the snapshots. Query-time federation between live
   daemons is reconsidered only when (a) a service's imported dependency closure exceeds one reader's measured
   budget (IXS-M7: daemon RSS or disk), (b) a dependency's owner refuses in writing to let its snapshot leave its
   boundary, or (c) an answer class needs on-demand compute that one process holding the imported snapshots cannot
   run, and a reading shows the precomputed fact sheet misses it. Even then: no service fathom operates, no
   multi-tenant or writable daemon, no auth inside fathom, no fetch, no stored deploy record, no route around the
   operator's proxy, and no control plane over the set of daemons.
10. *Ports and adapters: fathom's core reads operator-named paths and listens on loopback; every network,
    credential or signature adapter belongs to the operator's recipe.* The registry pull, the authenticating proxy,
    the signer and its verification, and the deploy job that writes a lineup are the operator's. This extends I56
    (no download on fathom's own authority) and ADR-068 decision 7 (the operator's signer signs) from dependencies
    and receipts to every index snapshot and every serving mode. Fathom never binds a non-loopback address, holds a
    key, verifies a signature or lists a registry.
11. *Index snapshots, not a hosted store* (parked). `fathom export snapshot` copies a store with `VACUUM INTO`,
    clears machine-local fields (IXS-0, a defect fix that rides war1), and records and prints its cache key
    (repository identity, commit, fathom version, ExtractorEpoch, TypedEdgeEpoch, format version, config digest,
    env.lock digest). An index snapshot is a conforming store, not an expert module and not a SCIP index. Fathom
    ingests with `--cache-from` a file the operator names in that invocation (I56), proves a cache-from ingest
    equals a cold one before any snapshot is published (IXS-M0b), and imports an operator-named snapshot for code
    reads (`import snapshot`, gated on IXS-M1 KEEP and a named consumer).
12. *Refs are `--cache-from` services until measured otherwise* (parked). A PR or long-lived branch is ingested
    from its merge-base's index snapshot; a worktree stays its own service (I30 unchanged). An overlay store keyed by
    ref waits on IXS-M5 (F70).
13. *Every answer carries a basis* (parked). The basis names each `service@commit` read, its cache key, and the
    lineup and digest when one is served, with one state: `exact`, `differs`, `unchecked` or `uncommitted`. A caller
    names an expectation by the `X-Fathom-Expect-Lineup` or `X-Fathom-Expect-Commit` header or the CLI's
    `--expect-commit`, never through `_meta` and never as a tool parameter. A gate accepts `exact`, or `differs`
    when its own per-service comparison passes. `behind N` is computed on the caller's side with an operator-named
    snapshot list; a daemon never lists a registry.
14. *Read-only serving* (parked). `serve-http --read-only` opens snapshots with `store.MountReadOnly`, turns
    auto-refresh off with no refresh queue, refuses every write tool, removes `/reload`, turns off the wiring apply
    and undo endpoints, holds the decision port at provider `none`, and hard-gates or disables bare `/rpc`. With
    `--lineup` it composes its own store from the lineup's files at start and has no control channel. On loopback
    this needs no owner answer (a read-only sidecar); a network-reachable environment daemon behind the operator's
    authenticating proxy waits on U1 and the law 9 amendment.
15. *Retention serves rollback and replay, never evidence* (parked). Deployed commits' index snapshots are kept
    under a cap (owner ruling D13: 90 days after a later lineup moved off them, then one per service per month) for
    rollback gates and incident replay. A compliance or point-in-time claim leaves as an ADR-068 receipt re-derived
    at that commit; keeping snapshots as evidence would need an ADR-068 amendment.

**Alternatives rejected.**
- *A hosted service operated by fathom.* Bus factor of one, tenancy and SLA (vision 07 R1).
- *Auth inside fathom (a bearer token).* Built and deleted for zero use (SR-17); the operator's proxy carries it.
- *Query-time RPC between live daemons.* Files travel; daemons do not call each other (decision 9). It fails when
  a dependency is degraded, which is when an incident needs it.
- *Federating code tools over mounted stores.* Re-adds a read path SR-17 deleted and touches every tool's fan-out;
  `import snapshot` keeps every tool unchanged.
- *An overlay store now.* A compatibility-surface change before the cache-from path is measured.
- *A deploy ledger fed by CD.* IM-X2's attach under another name.
- *A fathom change-risk gate or readiness verb.* The adopter's tierer ships tiers and floors; ADR-063 O2.
- *Kubernetes or security rules in a fathom tech pack.* ADR-063 O11.
- *Fathom as the findings record.* ADR-040 and the review kit's own record bar are unmet.
- *A new reliability finding class.* The review kit tags rules with its reliability domain and maps them onto the
  existing ten classes.
- *"Fathom workspaces" as the name.* `workspace/` is fathom's scratch directory, and the word means a mutable place
  in Go, Terraform, npm and Bazel; "index snapshot" is already fathom's word (I56, F27, ADR-068).

**Consequences.**
- One store format, one evidence contract, no new table, no new MCP tool (ADR-053). When index snapshots start:
  two verb forms (`export snapshot`, `import snapshot`), one ingest flag (`--cache-from`) and one serve mode
  (`--read-only --lineup`), each gated by its phase.
- Cache sharing works only when producer and consumer lock the same fathom release (the environment kit's lock file).
- The review kit, the change-risk tierer, the image kit, the environment kit and the operator's publish and deploy jobs carry the rest; fathom's value
  depends on the review kit's reliability catalog landing.
- Declared state is not live state: drift stays an attested artifact, and unattested drift is `incomplete`.
- G37 covers the WAE waves and IXS-M0 only. Index snapshots get their own goal (provisionally G38) when the owner
  starts phase 1, so G37's kill never fires on parked work.
- The 2026-10-11 ruling moved ops formats from lf7 to lf8 (vision 44 section 6); WAE wave 2 rides lf8.
- No `ExtractorEpoch` bump is required by this record.

**Jev, weighed.** Helps at the judged rows only: hand-rolled retry loops, health-pool separation, alert
investigative value and route auth middleware, as opt-in judged sites under ADR-056 that propose and never decide.
Not at facts, joins, cache keys, the answer basis, parity, lineups or gates, which are computed. Band policy (P24):
a site serves only inside the calibrated band where its Wilson lower bound is at least 0.90; outside it the answer
is "not judged" and coverage `incomplete`. With provider none, the default, everything here holds and the judged
rows read `incomplete`; a read-only daemon holds the port at none. Cost: model spend, held since 2026-09-29.
Measurement: a Wilson lower bound of at least 0.90 against WAE-M0's labels, and cost per true positive under the
owner's bar; below either, the site stays unbuilt.

**Revisit when.**
- WAE-M2 or a WAE-M3 or WAE-M6 join reads CUT: that fact family or join is removed.
- WAE-M2 finds the sentinel in any row: the family is blocked until fixed.
- WAE-M1 reads BUILD: code client-construction facts move from F71 to the plan.
- The review kit's reliability domain declines fathom evidence: WAE stops at wave 2.
- 2027-01-31 with WAE-M4 unread or CUT: WAE waves 3 to 4 are dropped (G37's kill).
- IM-M0 reads BUILD: the rollback dimension is built. IM-M1 shows git-invisible causes at 20% or more: attach is
  reconsidered through ADR-058's own trigger.
- Any of F3's amended triggers fires: query-time federation between daemons is reconsidered (decision 9).
- The owner answers U1: yes opens phase 5 under F74's Promote when; no keeps index snapshots to local daemons and
  read-only sidecars. The owner rules a lineup change is attach: phase 5 waits on a new ADR.
- The owner starts index-snapshot phase 1: its goal is opened with the next free goal id.
- IXS-M0 reads cache-from above 0.6x cold, or IXS-M0b reads a mismatch unfixed after two waves: `--cache-from` and
  `export snapshot` are deleted under a `gone:` row, and F27 stays deferred.
- IXS-M1 reads above 0.6x cold, or IXS-M2 under 0.2: sharing stops and F27 stays unpromoted. IXS-M2 under 0.5 with
  the release locked: per-extractor epochs (F73).
- IXS-M3 has no read-only sidecar session recorded with a law 6 stamp file within 60 days: `--read-only` and its
  recipe are deleted with a `gone:` row (the SR-17 precedent).
- IXS-M5 reads KEEP: an overlay-store ADR (F70). RT-M1 reads PASS: SG-2 and versioned cross-repo joins (F72).
- A second organization asks in writing to share one daemon: the multi-tenant non-goal is reconsidered.

**Amended 2026-10-26 (platform engineering, PLT).** Fathom is the evidence side of the readiness records an
adopting platform team already keeps: its readiness inventory, its review kit's facts lane, its change-risk tierer
and its observability coverage. Design `docs/design/platform-engineering.md` (decisions 1 to 8), plan
`docs/plans/platform-engineering.md` (PLT-).
- Fathom ships no question map. Lens mappings stay the review kit's, and framework crosswalks stay the policy kit's
  under decision 5. A question map waits until an adopter without a review kit asks in writing (PLT-D9).
- The inventory is a fact receipt per subject with a commit basis. It is not a readiness reading, and nothing rolls
  subjects up to a service.
- The concern-delta file (`fathom conserve --since B --concern-deltas FILE`) is decision 5's ratchet delivery. It is
  information only: never a loss, never counted by `--strict`, never a registered plane, so it is never a second gate.
- TX-4's consumer half is met when a review kit's facts lane reads fathom's facts, promoted through WAE-.
- Investigations and reviews use the existing verbs through two skills fathom will ship (PLT-10 and PLT-11, unbuilt
  at this amendment), and a feature-labs card measures them before any new output is built. The fact at the edit rides platform modules and guarded edits, with no code.
- Measurement joins bench prep (subjects tagged `platform`, bars in a prereg) and feature labs (`lab-platform-skills`,
  rows in the labs ledger). The goal is G37, widened, and there is no new goal.
- **Decision models.** One site runs, in a lab and not in the product: PLT-M0's census classification, kind `choice`
  through the hexagonal port, with OpenAI Decisions or Jev named in the reading. With provider `none` there is no
  classification, and the census reads only the owner-audited sample and says so. The opt-out is `[decide] provider =
  none`, and ADR-073's user kill beats every layer. The measurement is Cohen's kappa against the 20% owner audit;
  under 0.6 the census is void. The clause-answer judgment (PLT-D5) stays unbuilt while a review kit answers.

## ADR-070: fathom is one self-contained module; the kit mirrors are internal packages by import-path rewrite (2026-10-16)

**Status.** Accepted 2026-10-16 (owner decision Q1, delegated to the owner-architect: "do what you recommend, as
long as you are not deleting any valuable work"). Amends ADR-019. Plan: `docs/plans/distribution.md` (DS-).
Decision 8's "agentic-kit's mirror stays a full copy" amended 2026-12-03 by ADR-120: both mirrors hold only fathom's
closure; decision 5 narrowed by ADR-120: the closure check builds and vets each reduced mirror.

**Context.** fathom's `go.mod` required `github.com/geoffmilleraz/agentic-kit` and
`github.com/geoffmilleraz/app-kit`, both private, and replaced them with `./third_party/agentic-kit` and
`./third_party/app-kit` (ADR-019). That builds a clone, but nothing else: `go install
github.com/geoffmilleraz/fathom/cmd/fathom@<tag>` refuses any module whose `go.mod` carries a replace, and `go get
github.com/geoffmilleraz/fathom/pkg/client@<tag>` ignores fathom's replaces and asks the proxy for the private
paths, which 404. `pkg/client` itself takes kit types (`WithDecision(decision.Decider, ...)`,
`WithLLM(llmclient.LLMClient, ...)`). The kit source is already public inside fathom's tree, so making it part of
fathom's module exposes nothing new; making a kit repository public was not on the table.

**Decision.**

1. fathom is one module. Each mirror is a plain directory of it: the kit's `go.mod`, `go.sum`, `go.work` and
   `go.work.sum` are kept as `<name>.upstream` (content intact), so the directory is no longer a nested module. The
   kits' own nested modules (agentic-kit's `kits/docextract/{pdf,xlsx}`, app-kit's `data/design-assets` and
   `spikes/wails-gallery`, testdata modules) keep their `go.mod` and stay outside fathom's module and its zip.
2. Every import of a kit's upstream path is rewritten to `github.com/geoffmilleraz/fathom/third_party/<kit>/...`:
   in kit code and in fathom's code. `cmd/kitrewrite` (`internal/kitrewrite`) does it deterministically: only
   import path literals, found by `go/parser` in `.go` and `.templ` files, never `testdata/`, a nested module,
   a dot or underscore directory; nothing is reformatted, so `-reverse` restores the upstream form byte for byte
   (DS-2). Comments and strings that merely name a kit stay as upstream wrote them. First run: 802 kit files and
   201 fathom files, 1,912 import literals, 5 module files moved.
3. `go.mod` requires no kit and carries no replace or exclude. app-kit's requirements are merged at app-kit's own
   pins (never lowering a fathom pin; no existing fathom requirement moved): 37 new requirements, none linked by
   `./cmd/fathom` or `./pkg/client`, all needed by app-kit's CLIs, TUI and their tests, which are now packages of
   this module and must build.
4. The pin is each mirror's `.vendor-commit`, its single pin. `task sync-kit` archives a sibling at its HEAD (or
   `scripts/sync-vendor.sh <kit> <commit>` at a named commit), rewrites the copy, replaces the mirror and stamps
   the commit; `task vendor-check` copies each mirror, reverses the rewrite and compares content with the archive at
   `.vendor-commit`, and fails a mirror still holding its own `go.mod`. `scripts/lib/kit-pin.sh` (go.mod pin
   parsing) is removed.
5. fathom's gates never format, vet or test kit code: every `./...` in `Taskfile.yml` is
   `go list ./... | grep -v /third_party/`, and lefthook's gofmt skips `third_party/`. Kit code is built
   (`go build ./...`, `clean-clone-check`); kit tests run in the kit's own CI, as before.
6. `TestRepositoryIsSelfContained` (`internal/kitrewrite`, DS-1, in the gate) refuses a replace, an exclude, a
   require under fathom's own owner path or of a mirror's upstream path, a mirror with its own `go.mod`, and any Go
   or templ file importing a kit by its upstream path. `go run ./cmd/kitrewrite -check` prints the same.
7. Live co-development through a local `go.work` with `use ../agentic-kit` stops applying: fathom's imports no
   longer name the kit's module, so a workspace module of that path satisfies nothing. The path is the sync:
   commit in the sibling, `scripts/sync-vendor.sh`, build.

**What changes in ADR-019.** The `require` + `replace` pair and the `go.work`-over-replace precedence are gone; the
pin moves from `go.mod`'s pseudo-version to `.vendor-commit`; the mirror is the pinned archive in the rewritten
form, not byte-identical to it, and vendor-check compares after reversing the rewrite. **What stands.** Full
in-tree mirrors of the pinned commit, nothing excluded; the content-hash drift guard that skips without the
sibling; `clean-clone-check`; exclusion from fathom's fmt and cue-vet scans; `go mod vendor` standalone; never
making a kit public and never editing the kit repositories from fathom.

**Consequences.** `go list -deps ./cmd/fathom ./pkg/client` names no `geoffmilleraz/agentic-kit` or `app-kit`
path; a module zip check (`golang.org/x/mod/zip.CheckDir`) reads 10,346 files, no invalid path, 92.6 MiB of the
500 MiB limit, with every file `cmd/fathom` and `pkg/client` compile or embed included. A `pkg/client` consumer that
passed kit values imports them from fathom's path (Breaking, CHANGELOG). fathom's own ingest of itself now reads the
kit packages as packages of the root module. `usedset` accepts a mirror that is a plain directory of the consumer
module. Kit tests that assert their own upstream module path may fail if run from fathom; fathom does not run them.

**Rejected.** Publishing either kit (the owner keeps them private). A `go.work` or vendoring for consumers (`go
install pkg@version` reads neither). Copying kit packages under `internal/` (moves and renames kit code, so drift
detection against upstream breaks; the rewrite keeps every path and byte but the import literals). Rewriting with
sed (it would also rewrite strings and raw-string fixtures and could not be reversed exactly).

**Revisit when.** Either kit is published publicly: requiring its tagged module replaces the rewrite for that kit
(`-reverse` for its imports, drop the mirror or keep it as a plain archive). A third kit is mirrored
(`kitrewrite.MirrorNames` grows). DS-M1 reads FAIL: the install proof names what still blocks a stranger.

**Decision 8 (2026-10-16, DS-4): app-kit's mirror holds only fathom's build closure, computed by
`scripts/kit-closure.sh`; history is not rewritten.** The owner asked to clean the TailwindPlus material out of
fathom where that is not too difficult or risky. Since this ADR the mirror is part of fathom's module, so every
module zip the Go proxy caches (forever) would carry whatever the copy holds: app-kit's design-asset data (its
`data/tailwindplus` manifest, sha256 index and golden queries), its docs, spikes and other apps. The mirror now
keeps only what fathom builds, never a hand list: the app-kit packages in `go list -deps -test` of fathom's own
packages and in `go list -deps` of app-kit's `cmd/appkit` (which `scripts/ui-css.sh` builds), over five fixed
GOOS/GOARCH pairs, with each package's non-test files and `go:embed` targets; every mirror path a non-Go file
outside `third_party/` names (ui-css.sh's Tailwind sources, `appkit.adoption.json`, docs), a name the mirror lacks
failing; the identity and provenance files and `fathom-pack/`. The list is committed as `third_party/app-kit.keep`;
`task sync-kit` reduces a fresh copy to it (computed against the full rewritten copy, so a newly reached package
is found), `task vendor-check` compares only its paths in upstream form, and `task scripts-check` fails when the
manifest and the computed closure part or the mirror holds anything else. First run: 1,806 files to 317 (19 MB to
2.6 MB on disk), the module zip 92.7 MiB to 80.2 MiB, and `go mod tidy` dropped nine requirements only the removed
apps and CLIs used. Twelve kept paths still name TailwindPlus or MatDash: `cmd/appkit`'s own Go code
(`internal/twplus/{embed,index,normalize,parse,schema}`, its schema CUE, `internal/matdash/walk.go`), no data.
agentic-kit's mirror stays a full copy. This amends "What stands: full in-tree mirrors, nothing excluded" for
app-kit. History is not rewritten, for two reasons: the licensed TailwindPlus dump was never committed (the
largest blob in all history is 5.4 MB), so a rewrite would remove no licensed corpus; and a rewrite would
force-push public `main`, move every tag and release, and break the commit SHAs fathom's own evidence cites.
**Revisit when** app-kit offers a narrow CSS entry point (Tailwind build and token generation without the
design-asset tooling): `cmd/appkit`'s TailwindPlus and MatDash code then leaves the closure.

**Pilot amendment (2026-12-28).** Slipstock supplies the standard-library declarations for
`fathom plans lines` and the plan page while O1101 holds the mirror. The reduced mirror's pin lacks
these packages. We allow a separate copy under `internal/kit` for these two uses. The owner approved
the public package list and the use of the project license for these copies. The root `slipstock.lock`
records the public setting, exact revisions and file hashes. `TestKitCopies` checks both the kit and the
offline verifier. The existing mirror's pin and checks still apply to `third_party/app-kit`.
Revisit the second copy when the mirror can be refreshed.

## ADR-071: Readouts: fathom shows the agent a command's output as a compact, enriched or raw readout with a receipt; a view of tool output, never a command runner (2026-10-16)

**Status.** Accepted 2026-10-16 (owner direction of 2026-10-16, "build a more powerful version of it ... extensible
by users ... different modes ... decide, plan, spec", decided by the owner-architect; Q-RO-1, Q-RO-3 and Q-RO-4, and
Q-RO-2 for the owner-architect's wave sessions, answered 2026-10-16 by the owner-architect under the owner's
delegation, `docs/intent/questions.md` Q35). Design: `docs/design/readouts.md`. Plan: `docs/plans/readouts.md` (RO-).
Goal G39. Amends ADR-042 by one opt-in site name and nothing else, and I60 for that site's scope and disclosure
(decision 8); narrows the harness port's §5.3 inject-only contract by one bounded output, the way ADR-038 did for
deny, and by the same output ADR-056 decision 13, which refused output rewriting and command execution by fathom
(R-12 in `docs/assessments/2026-09-28-jev-ten-levels.md`; named 2026-10-16 with the seam map,
`docs/design/readouts.md` §20.4): decision 2's view is allowed on decision 3's terms, lossless by default and lossy
only with a recovery and a receipt, and command execution by fathom stays refused. Reads ADR-063's overlap rule (applied here to an external tool), ADR-061 (proposed), ADR-042's SEC-1 and SEC-2
amendments, I8, I9, I14, I35, I38, I42, I53, I55 and I61 as constraints.

**Context.** Bash carries 92% of this repository's tool-result bytes over 14 days (F75's evidence,
`docs/intent/futures/f74-f79.md`). A 30-day reading of every project's local transcripts on the owner's machine
(a throwaway script, aggregates only, not committed; RO-M0 re-reads it with a committed verb), deduplicated by
tool-use id: 145,825 Bash calls and 334.9 MB of result text, each result capped near 30,000 characters by the
harness. Shell reads of a source file (`sed -n`, `cat`, `head`, `tail`) are 37.2% of those bytes and reads over 200
lines 10.6%; grep 16.5%; `ls` 6.8%; `git diff`, `show` and `log` 5.3%; failures 2.7% of calls and 1.2% of bytes;
exact repeats 0.03%. Six deterministic strategies applied without overlap remove at most 12.3% (41.2 MB), and 69%
of that rests on the unvalidated assumption that a long read needs only 60 lines; without it, about 3.9%. rtk
(rtk-ai/rtk; CLI Apache-2.0, engine and proxy BUSL-1.1) rewrites the agent's command to run inside its own wrapper
and filters the output; its `discover` figure for this machine (41.9M tokens) multiplies a static per-rule
percentage by 351,726 calls that include copies of resumed sessions, so it is an estimate, not a saving (P12). Its
open defects cluster where the wrapper runs the command: silent caps (#2204), masked exit codes (#3267, #3492),
failures summarized as benign (#2317), `;;` broken by the lexer (#3197), machine-bound output corrupted (#2487),
and a permission verdict computed on a command other than the one that ran (#3970); an independent evaluation read
16% more cost per passing run with it on (#3492). Fathom today rewrites nothing: `HookOutput` carries context,
block and deny only (`internal/harness/codec.go:92-112`), and the test-run hook is inject-only
(`cmd/fathom/testrunhook.go:17`). PostToolUse(Bash) carries the output text capped at 30,000 characters, larger
output persisted and named by `persistedOutputPath`, and no exit code; an unpiped failure arrives on
PostToolUseFailure led by `Exit code N` (`docs/bench/readings/test-run-hook/hook-facts.md`, Q32). A graph call on
the hook path is abandoned on this index today (EW-75: localize 385 of 437 at its 2 s cap,
`docs/plans/efficiency-wave.md`).

**Decision.**

1. *The capability is named readouts.* For a Bash command the harness already ran, fathom may give the agent a
   readout in place of the output: compact, enriched, or the raw output, always ending in a receipt line that names
   which, the rule and version, what was dropped by class, and how to see the raw. The rules are readout rules.
2. *A view, never a runner.* Readouts ride PostToolUse(Bash) and replace only what the agent is shown of a successful
   result (Claude Code's `updatedToolOutput`, carrying every field of Bash's output envelope, `stdout`, `stderr`,
   `interrupted` and `isImage`, copied from the input with only `stdout` and `stderr` replaced, because a value that
   does not match the schema is ignored and the original output used). The command, its input, its exit status, its
   permission verdict and every file stay untouched: no PreToolUse rewrite, no `updatedInput`, no wrapper verb that
   runs a command. A failure (PostToolUseFailure, or an interrupted run) is never replaced; rich mode may add one
   injected line through the existing vehicle, inside I35. The §5.3 inject-only contract gains this one bounded
   output: a `HookOutput` view field the Claude Code codec encodes on PostToolUse only; every other codec and event
   refuses it and the verb stays silent (ADR-038's deny pattern).
3. *One contract for every readout, whichever rule or scope made it (I38).* (a) Protected lines are never dropped
   from a diagnostic stream: stderr, and the stdout of every command outside the classifier's closed content table.
   There error, FAIL, panic, fatal and warning lines and a `file:line` frame are protected. The content table is
   fixed in code and never set by a rule: reads of a source file, `grep`, `rg` and `git grep` matches, `ls`, and `git
   log`, `show` and `diff` bodies. In their stdout a word such as `error` or a `path:line:` prefix is data, and
   dropping it is ordinary lossiness, counted in the receipt and recoverable. `Exit code N` and the harness's
   truncation or persisted-output notice are protected in every stream. A rule that would drop a protected line
   serves the raw output, with the trip named in the receipt. (b) Never worse: a lean readout that is not smaller
   than the raw is not served. (c) Lossiness is computed from the rule's stages (none, columns, lines, whole), never
   declared by its author; a lossy rule names a recovery or is refused at load: a repeat (the same command again
   within five Bash calls of its lean readout in the session is served raw, with no prefix), a `sed -n` span recipe,
   the harness's persisted-output path, or a saved file (Q-RO-1). The recovery is never a prefixed command: Claude
   Code's allow rules do not match past an assignment of another variable (its permissions documentation,
   "Wrappers"), so a `FATHOM_READOUT=raw <cmd>` recovery would prompt in Manual mode, the permission defect decision
   2 refuses a rewrite for. (d) Output bytes are deterministic (`internal/AGENTS.md`). (e) Machine-bound commands
   stay raw: a pipe into anything but a display-only tail, a redirect, a heredoc, a subshell or `bash -c`, a
   background job, `sudo`, and the flags `--porcelain`, `-z`, `--json`, `--name-only`, `-c`, `-l`, `-L` and `-o`. (f)
   The classifier refuses what it cannot read, and the command stays raw.
4. *Local and deterministic on the hook path.* Readouts make no daemon call in phases 0 to 2. Joins are a closed
   built-in table of in-process, read-only functions: an outline of one named file from fathom's own extractors,
   the HEAD stamp (`cmd/fathom/edithook_pinstamp.go`), the previous run's failing ids from the hook log, and the
   changed-file list through the read-only git wrapper. Daemon joins wait on EW-76 and the tenancy budget fix; a
   daemon join that misses its deadline reads "index: not consulted (deadline)" in the receipt, never as nothing
   found.
5. *Modes.* `off` (the default), `observe` (compute and log, emit nothing), `lean` (compact successes), `rich` (lean
   plus enrichment; the policy table chooses raw, lean or enriched per call, and an enriched readout may cost more
   tokens than the raw). A `FATHOM_READOUT=raw`, `lean` or `rich` prefix is honoured when a command carries it, but
   no receipt or document asks the agent to write one (decision 3c's permission reason). `[readouts] mode` and every
   per-rule mode are user-only (`internal/config/scope.go`): a repository cannot change what the agent is shown. A
   rule reaches lean only on its own evidence (decision 9); `fathom readout report` recommends, the user's config
   decides (P11).
6. *Rules: TOML authored, CUE validated, fixtures mandatory.* Built-in rules are embedded files in the user
   format, so the built-ins exercise the extension surface. User rules live in `~/.fathom/readouts.toml` and
   `~/.fathom/readouts.d/`. An embedded CUE schema validates them (CUE validates and never authors or executes:
   the non-goal, I17). A rule is a token matcher (argv0, subcommand, flags present or absent, and a compound shape:
   simple, a display-only pipe tail, or after a quiet prefix from a closed list the user may extend), conditions
   (bytes, lines), stages from a closed set (strip ANSI and carriage-return progress, collapse repeats, keep, drop,
   group, fields, cap, extract records, summarize records, join, outline) and inline fixtures. A rule whose
   fixtures fail is not served and is named by `fathom doctor`. Typed records (`test_failure`, `compile_error`,
   `match`, `read_span`, `diff_hunk`, `path`) are the extension point: an author maps output to records, and
   fathom supplies the joins and the rendering.
7. *No command calling from a rule, a map or a pack, at any scope.* No rule field names an executable, an argv,
   shell text or a URL; the schema is closed. A rule may render a command as text (a recovery or a next step) and
   never runs it (F62's pattern). Maps stay anchor maps (`internal/explmap/model.go`). The boundary is SEC-1 and
   SEC-2's (no hook runs a command a repository names; `cmd/fathom/sec2_scope_test.go`), I8, F62's do-not-build,
   ADR-061's proposed invariant (a), the dispatch-loop non-goal and I53's deadline. The owner's question, "should
   mappings support command calling", is answered no for this program, with a revisit trigger below.
8. *The decision port: one opt-in site, `readout_mode`.* A `choice{raw, lean, rich}` asked only in rich mode, only in
   the policy table's contested band, only through a loopback daemon endpoint the hook calls under its deadline (the
   `POST /route` precedent, I14), over features only: class, byte and line counts, record counts by kind, overlap
   with the session's edited files, the class's measured recovery rate, and whether the session is a sub-agent; never
   the output text (I61). With provider `none` the table decides, byte-identical (I42). The site is named in user
   scope only, unlike the repository-named opt-in sites, because readouts' mode is user-only; I60 is amended for it
   (a repository's `[decide] sites` naming it is dropped, and a miss is disclosed in one receipt clause, or in the
   hook-log row and the report when the result stays raw, since a raw result carries no fathom text). It has no call
   site until plan phase 4, which needs the owner's budget lift, ADR-056 R3's bar (a 95% Wilson lower bound of at
   least 0.90, labels computed from the logged outcomes) and instrument C's A/B.
9. *Evidence per rule, never a dashboard.* Each readout writes one row to the existing hook log on a `readout`
   channel (rule and version, class, mode, bytes in and out, dropped lines by class, protected trips, milliseconds;
   never output text), the test-run hook's precedent with no table. `fathom readout report` joins bytes removed to
   harm: the dropped-line reference rate (a later call in the same session, within five, names a path, a `path:line`
   or an identifier that appeared only in dropped lines; computed by replaying the row's call from the local
   transcript with the rule its `rule_sha` names, since the row holds no text, and a hit it cannot replay is counted
   apart, never as clean) and the recovery rate (a repeat of the command or a re-read within five). Bytes removed are
   bytes, not tokens saved; a token figure is bytes/4, labelled an estimate; a saving is claimed only from instrument
   C (P12). Promotion to lean: at least 200 hits and a 95% Wilson lower bound of at least 0.90 that no dropped line
   was referenced (R3's pruning bar). Demotion: a lean recovery rate whose Wilson lower bound exceeds 5%. Every
   reading over the hook log asserts its window from its first row and reads INCOMPLETE when short: the log is
   user-global and rotates at 64 MB keeping one prior generation (`cmd/fathom/beats.go:22-35`). A count over output
   the harness cut near 30,000 characters is taken from `persistedOutputPath` when present, else labelled as covering
   only the shown part, never a total.
10. *Repository and pack scopes later, add-only.* A repository's own readout rules and a pack's `readouts` key wait
    on ADR-061's acceptance and FD-1 to FD-6. When they come they may extract and add, never drop or replace, and
    they run in observe until the user lists the file's sha256 in user scope (I55's pattern). *Amended 2026-10-19
    (ADR-061 A6): a repository's readouts rules land as a `#Project` key, not a new TOML file name.*
11. *rtk: keep, separate, with a boundary (ADR-063's rule; no delegate, no merge).* Fathom does not adopt rtk, and
    never reads, writes, imports or ships rtk configuration (owner, 2026-10-16: the filters-file item is removed). A
    command that starts `rtk ` and an output carrying rtk's recall marker stay raw: one rewriter per command, and two
    lossy views are never stacked. Whether PostToolUse's `tool_input` carries a PreToolUse rewriter's command or the
    original is UNVERIFIED (RO-M2 reads it), so lean and rich emit nothing at all while `fathom doctor` sees another
    Bash rewriter wired; the `rtk ` guard is the second line, not the first. `fathom doctor`'s readouts row names
    another Bash output rewriter when one is wired. No rtk code is ported. The ideas the design credits (a
    never-worse guard, lossy and recovery declarations, trust by content hash) are re-derived from fathom's own
    specification; rtk's BUSL-1.1 engine and proxy are not read for design.
12. *Harnesses.* Replacement is Claude Code only. Codex and Cursor output replacement is unverified, so their
    codecs refuse the view and `fathom doctor` names them unsupported, never silently. The engine is a pure function
    over the command's tokens, stdout, stderr, the interrupted flag and the harness cap, so the Claude Code mods
    program (next after readouts) can host it behind a `tool.call` vehicle (F78) without a second engine.
13. *Priority.* Readouts is the next priority program after the RT-M1 reading; the Claude Code mods program follows
    it (owner sequence, 2026-10-16; `docs/vision/38-proof-layer-roadmap.md` §9.6).

**Non-goals.** None is amended; each is respected, and the three with a reading to record carry a dated note in
`docs/intent/scope/non-goals.md`.
- *No transformation or migration engine (Revisit when: never).* Does not fire. A readout changes what the agent
  is shown of a command's output; it never writes code, a file, a command or a command's input, and the trap the
  non-goal names (vision `01` §3) is a code-transformation engine. Q-RO-3 answered yes 2026-10-16 (the
  owner-architect, under the owner's delegation): readouts are a view of displayed output, not the code or
  migration transformation engine; a reversal stops the program at observe and inject-only enrichment.
- *No grep-blocking (≥30% of greps index-answerable, then only as a hint).* Does not fire: bare-identifier greps
  are 13.5% of 29,643 greps, an upper bound, not an index-answerable count. A grep always runs and its hits are
  shown, grouped losslessly and capped only with labelled counts (totals only from the harness's persisted file, else
  `in the shown 30,000 chars`) and a repeat recovery (RO-10); an index hint beside a grep stays
  F75.
- *No dispatch loop (never).* Respected by decision 7.
- *CUE is never an authoring surface or an execution engine (never).* Respected by decision 6.
- *No net tool growth (never).* CLI verbs only (`fathom readout replay|explain|test|report|learn`); no MCP tool.
- *No generic token-usage dashboard.* Respected by decision 9: bytes per rule joined to harm, no token totals.

**Decision models.** One site, `readout_mode`: a typed `choice{raw, lean, rich}` in rich mode's contested band only
(failures and long reads, at most about 4.5% of Bash calls on the corpus), where a choice over features could beat
the policy table. Never in the hook process (I14), never over output text (I61), never on the default path (I42).
ADR-073 decision 11 puts a table fitted offline on outcome labels computed from what happened next first (RJ-1, no
spend), offers only the options the facts allow (RJ-2), adds a choice of which enrichment record leads (RJ-3), and
admits agent-authored rules only through a held-out replay, with no provider call by fathom (RJ-4). With provider
`none`, the default, the table answers and every readout is byte-identical. The opt-out: readouts' default mode is
`off`, the site is opted in only in the user-only `[decide] session_sites` (empty by default; a repository naming it
is dropped and named), and the user's kill beats every layer (ADR-073, I66). Cost: model spend per contested call
(tokens per call UNVERIFIED) and latency inside the hook's 4 s deadline (provider p50 UNVERIFIED;
`docs/bench/readings/decide/provider-smoke-2026-10-09.md` is a smoke). The measurements that prove or kill it, in
order: RJ-M1 (a fitted table at 0.85 or better defers the port; a contested band under 100 calls in 30 days refuses
it), R3's calibration from logged outcomes (RO-M5), then instrument C's arms, provider `none` against a configured
provider (RO-M6); ADR-042's "no gain at n ≥ 3" turns the site off. The interception seams ask nothing (design
§20.5). Until 2026-10-16 this paragraph was headed "Jev, weighed"; ADR-073 decision 12 renamed it.

**Owner questions, answered 2026-10-16 by the owner-architect under the owner's delegation
(`docs/intent/questions.md` Q35).** Q-RO-1, a count- and byte-bounded raw-output file under the state directory is
outside the table freeze: yes, when the hook process writes it (never the daemon), because the freeze guards daemon
memory; the test and build classes recover from it in phase 1 (RO-22), and RO-36 bounds the test-run hook's
existing saved outputs, which are unbounded today (sha-named files under `workspace/tmp/test-run`,
`cmd/fathom/testrunhook.go:63`, `:250-261`). Q-RO-2, lean in real sessions for the classes RO-M0 keeps: yes for the
owner-architect's wave sessions when phase 1's rows land (`[readouts] roots`, RO-20), so RO-M2 reads the channel from
those transcripts with no bench spend (lean may raise a session's own spend, as rtk #3492 read); the owner's own
interactive sessions stay an open yes or no for the owner. Q-RO-3, readouts are a view of displayed output and not
the transformation engine the non-goal refuses: yes. Q-RO-4, lift the budget hold for instrument C's readouts A/B:
no for now; the only model budget is up to $10 on OpenRouter for Jev, so phase 4 waits.

**Alternatives rejected.**
- *A PreToolUse rewrite to a wrapper that runs the command (rtk's design).* Fathom would run commands (SEC-2) and
  tests (ADR-043 decision 5); Claude Code evaluates permission rules against the rewritten input, so an allow rule
  for `git` stops matching; and the exit-code, stdin and lexer defect class comes with it. Revisit only for a class
  whose measured saving needs a flag injected.
- *Adopting rtk, or shipping rtk filters for fathom's own output.* Refused by the owner, 2026-10-16.
- *A model decision on every tool call.* I14, I53, the budget hold, and route's calibration (45.7% right at
  confidence ≥0.9, ADR-042's 2026-09-24 amendment).
- *Command-calling joins or map steps.* Decision 7.
- *A recall store (a table of full outputs).* The table freeze; recovery is a repeat, a span or the harness's own
  persisted path; a stored index waits on RT-M1 PASS and a measured need.
- *Exact-repeat dedupe.* 0.03% of bytes.
- *A regular expression over the raw command string.* rtk #3838 and #3197; a token matcher instead.
- *Reusing the `compact_advice` site.* It names context-compaction advice (F38), a different question.
- *Substituting a symbol answer for a grep.* The grep-blocking non-goal.

**Consequences.** One new hook verb (additive to the compatibility surface's hook verbs), one `HookOutput` field,
one `[readouts]` config block whose fields are user-only, one embedded CUE schema, the `fathom readout` CLI verbs
and one hook-log channel, plus one count- and byte-bounded saved-output directory under the state directory that
the hook process writes (Q-RO-1; never the daemon). No table, MCP tool, cache, background job or model spend before
plan phase 4. The
test-run hook folds into the readout hook as its rich stage when both are on, so PostToolUse(Bash) runs one fathom
process (ADR-063's merge, internal). Four shell splitters (`splitShellSegments`, `shellClauseFields`,
`bashObservedReadPath`, `firstCommandToken`) merge into one command lexer. While a readouts row is runnable, no
other program's wave starts except the RT-M1 reading and defect fixes (roadmap §9.6).

**Revisit when.**
- RO-M0 reads CUT on the program bar (the classes that pass the harm bar would remove under 4% of Bash bytes): the
  lossy track stops at lossless stages and rich enrichment, and the mods program becomes the main line (its phase 1
  starts once readouts phase 0 lands, whatever RO-M0 reads; roadmap §9.7).
- RO-M0 reads whole-file source reads over 200 lines under 3% of Bash bytes: the outline class is dropped.
- RO-M1 reads added hook p95 over 100 ms or fail-open over 1%: lean waits for the fix or for the mods vehicle.
- RO-M2 shows a replaced output losing its exit text or `is_error`, or the harness rejecting the field:
  replacement stops and rich stays inject-only.
- A rule's lean recovery rate fails decision 9's demotion bar: that rule returns to observe.
- Instrument C reads tokens per passing task not lower, or the pass rate lower (rtk #3492's result): lean and rich
  stay off by default for every adopter, and every saving line is retracted.
- Three written cases where no built-in join supplies the data a rule needs: a user-scope, fixed-argv,
  sha256-trusted, deadline-bounded exec join is reconsidered, never from a repository.
- A harness documents an output-replacement field and a live probe verifies it: its codec gains the view.

**Fired 2026-10-18 (RO-M0).** The corpus reading read CUT on the program bar
(`docs/bench/readings/readouts/corpus-replay.md`): over 137,875 Bash calls in 30 days, the one eligible class
(grep-group) would remove 0.53% of Bash bytes, every built-in together 3.1%, and the outline class dropped a line
referenced within five calls in 280 of 634 views. The lossy track stops at lossless stages and rich enrichment:
RO-20, RO-22, RO-M2 and RO-M3 are deferred until RO-M19 reads KEEP or a later RO-M0 reading reads KEEP, seam H1 is
re-rated Low, and the mods program is the main line (roadmap §9.7). Observe, replay, report, the claim check, the
gate preflight and the config audit stay.
- ADR-061 is accepted: phase 5 (repository and pack rules, add-only) is scheduled. *Fired 2026-10-19 (ADR-061 accepted); scheduling stays with roadmap section 9.7.*
- The owner reverses Q-RO-3: the program stops at observe and inject-only enrichment.
- The owner answers Q-RO-4 yes (lifts the budget hold for this A/B): phase 4 (calibration, then the A/B) may start.

**Amended 2026-10-16 (ADR-073): decision 8's user scope is the user-only `[decide] session_sites`.** The site
`readout_mode` is honoured only from that field (with `compact_advice`), so the registry keeps one scope class per
field (I64); any layer's `[decide] sites` naming it has it dropped and named by doctor (I60). The rich band's first
decision model is a table fitted offline on outcome labels ($0); the port is asked only where RJ-M1 reads that a
judged answer would beat that table (`docs/plans/readouts.md` RJ-1, RJ-M1). **Revisit when** ADR-073's triggers fire.

## ADR-072: Claude Code mods: fathom shows the person its evidence inside Claude Code through an optional fathom-ui plugin, one dependency-free TypeScript module the Go render writes, display-only, never a gate, a second engine or a second store (2026-10-16)

**Status.** Accepted 2026-10-16 (the owner's delegation of 2026-10-16, "record your decisions on the mods", decided
by the owner-architect; Q-MOD-1, and Q-MOD-2 for the owner-architect's wave sessions, answered 2026-10-16 by the
owner-architect under the owner's delegation, `docs/intent/questions.md` Q36). Design: `docs/design/claude-code-mods.md`. Plan:
`docs/plans/claude-code-mods.md` (MOD-). Goal G40. Assessment: `docs/assessments/2026-10-16-claude-code-mods.md`.
Narrows the `No Node toolchain` non-goal by one carve-out, its text amended in this change
(`docs/intent/scope/non-goals.md`). Promotes F2 in part and narrows ADR-029's rejected alternative *A marketplace*
to a catalog listing (amendment at the end of ADR-029). Settles how RH-6 is proven (`docs/plans/reach.md`). Reads
ADR-071 (readouts own every view of tool output and the shell-read measurement), F75, F78, ADR-059, ADR-063, I9,
I14, I38, I53, I62, SEC-1 and SEC-2, the table freeze and the budget hold as constraints. Follows readouts in
priority (ADR-071 decision 13).

**Context.**
- *What a mod is.* Claude Code 2.1.287 added mods (changelog 2.1.287): a plugin whose hooks file names a
  TypeScript or JavaScript hooks module, run in process. Per Claude Code 2.1.301's plugin typings (early access,
  "may change between releases without notice", line 4): the module runs "in an environment of its own: no DOM, no
  Node", and its one import is type-only and empty at run time (lines 14-20). It may redraw 15 named components
  (line 9771): a tool's result block on every attached surface, where a rewrite is checked against the tool's
  output schema and the stored result is untouched (lines 10362-10369); the band above the prompt, terminal and
  desktop only (line 10673); a pane. `$.ui.log` appends a dim transcript line that is not sent to the model (lines
  2432-2435). `classic.<Event>` fires for every settings-hook event; the chain is managed hooks, then hooks modules,
  then the other settings hooks, and the result carries their `additionalContext`, one entry per hook (lines
  1264-1327). A hook has 10 s per dispatch, its `$` calls excluded (lines 5236-5251), and a hook that fails is
  skipped (lines 4052-4053): mods fail open. `$.mcp.call` reuses the engine's MCP connection (lines 2749-2768);
  `$.process.run` runs an argv with no shell (lines 3581-3598); `$.store` is a JSON file kept between sessions and
  `$.state` a session's values any plugin may read (lines 3428-3467). `claude plugin validate --json` lists each
  gating hook (changelog 2.1.290) and names a mod's hooks that are skipped where an organization manages Claude
  Code (changelog 2.1.299); `claude plugin test` runs a mod's cases per surface (typings lines 28-41).
- *Fathom today.* `fathom plugin render` writes one plugin tree from the binary's embedded sources
  (`cmd/fathom/pluginrender.go:20-37`), versioned by a template digest pin (`cmd/fathom/pluginrender.go:43`,
  `:120-132`); `--marketplace` writes a manifest that nothing commits (`cmd/fathom/pluginrender.go:381-394`). The
  install test RH-6 is open (`docs/plans/reach.md:17`) and the catalog listing RH-X1 is deferred
  (`docs/plans/reach.md:50`). Every hook starts `command -v fathom >/dev/null 2>&1 || exit 0`
  (`cmd/fathom/hooknoop_test.go:95`), so a missing binary is silent. The edit hook gives the agent the governing
  rules and a blast trailer (`cmd/fathom/edithook_pre.go`, `cmd/fathom/edithook_blast.go`), a fathom answer that can
  be stale says so (`index_stale`, `internal/mcp/outputschema.go:137`), `/statusz?format=json` carries each
  service's indexed commit (`cmd/fathom/statusz.go:70-73`), and the stop hook names an unproven claim
  (`cmd/fathom/stophook.go:40-49`). All of it reaches the agent; whether Claude Code also shows hook context to the
  person is UNVERIFIED (MOD-M3 reads it).
- *The research.* A pass of 2026-10-16 proposed fifteen surfaces, M1 to M15, and eleven rejections (the assessment
  above). The non-goal read "Revisit when: never", and ADR-029 had rejected only *JS plugin hosts for
  OpenCode/Amp/Cline* under it (`ADR.md:1392-1393`), so a mod needed this record.

**Decision.**

1. *Display-only.* The program shows the person what fathom already told the agent or the gate already knows, and
   changes nothing the agent sees, is allowed or runs: no `tool.call`, `tool.check` or `agent.spawn` hook; every
   classic hook returns the result it got from `next(e)` unchanged; no question to the person; no approval, ever.
   Facts stay computed in Go (the determinism contract, I62); the module formats them.
2. *Q1, the Node carve-out: yes.* `fathom plugin render` may write one dependency-free TypeScript hooks module, with
   the `claude plugin test` cases for it, embedded in the binary as text, that only Claude Code executes. Fathom's
   build, gate and CI install, run and compile no Node, npm or TypeScript; the module imports only Claude Code's
   type-only declarations, has no package manifest and is at most 150 lines. The `.fathom/guard.cue` refusal of
   `npm`, `npx`, `yarn`, `pnpm` and `bun` stays as it is. Why: the module runs in Claude Code's own environment, not
   in Node, and fathom's artifact stays one Go binary. Revisit when: the module needs a dependency, a build step, a
   second logic file or more lines.
3. *Q2, a separate optional plugin: yes.* Mods ship as `fathom-ui` beside the core `fathom` plugin, which keeps the
   skills, hooks, MCP registration, the scout and the subagent status line and works without it. Why: an
   organization that skips a mod's hooks (changelog 2.1.299; the managed-mods-only setting the research names is
   UNVERIFIED in the local changelog and typings) keeps fathom whole. Revisit when: Claude Code can turn off one
   plugin's hooks module apart from its other components.
4. *The allowlist, enforced at render.* Render refuses to write a module that references anything outside:
   registrations on `classic.PreToolUse`, `classic.PostToolUse`, `classic.Stop`, `turn.complete` and `ui.render`
   for the tool result block, the band and a pane; two zero-turn commands, `/fathom` and `/proof`; `$.state` under
   its own keys; `$.ui.resolve`, `$.ui.log` and `$.ui.open`; `$.http.fetch` to the rendered loopback base only
   (I14); `$.mcp.call` to the core plugin's fathom server for `verify_plan` only; and `$.process.run` with the one
   argv `fathom doctor --json` (fathom's own binary with a fixed argv, the hooks' own trust, never a command a
   repository names: SEC-1, SEC-2). Never `$.model`, `$.store`, `$.tool.register`, `$.agent`, `$.fs`, `$.ui.ask`,
   `$.ui.notify`, `$.process.spawn` or another argv. `claude plugin validate --json` must list no gating hook.
5. *The portfolio.* Phase 1, Go and markdown only: M8 (the install check), M6 (the fathom-scout subagent), M7 (the
   subagent status line and `fathom statusline`), M15 (the committed marketplace manifest). Phase 2, the module: M1
   (the host), M2 (evidence rows), M3 (the evidence band), M4 (the proof line and `/proof`), M5 (the `/fathom` setup
   check). Owned elsewhere: M9 and M10 (decision 8). Deferred with triggers: M11 (decision 9), M12 (tests to run),
   M13 (a symbol blast hold, which gates and so needs an amendment of decisions 1 and 4), M14 (a review pane).
6. *Q3, commit the rendered marketplace manifest: yes.* The repository commits the manifest at its root and the
   rendered plugin trees it names, regenerated by render and held equal to a fresh render by a test (a hand-edited
   plugin is the schema-copy bug class, `cmd/fathom/pluginrender.go:25-26`); the README carries the self-hosted
   install line. F2 is promoted in part; a catalog listing, the brew tap and the MCP registry stay with F2 and
   RH-X1. Why: the install line is the shortest path from the README to a first answer, and the plugin's name is
   already public through the module path and the release archives (Q-MOD-1 answered yes 2026-10-16: the manifest
   names nothing the public repository and its releases do not already name). Revisit when: the owner reverses
   Q-MOD-1, or a catalog listing is proposed (F2's Promote-when and Q30 decide it).
7. *Q4, RH-6 by one ordinary session: yes.* One owner-run session in a scratch HOME, on the rendered plugin
   installed by the documented path, that lists the tools and gets one answer satisfies RH-6. It runs no bench, so
   the budget hold (`docs/intent/autonomy.md`) does not block it. An install script prepares it and runs in no gate
   (the gate has no Claude Code). Revisit when: a second client's install test (RH-7) needs a different proof.
8. *Q5, the read-routing hint: yes, when it fires.* M10 ships only as the recorded firing of the `No grep-blocking`
   non-goal's condition (at least 30% of greps in indexed repositories index-answerable, then a hint only), which is
   F75's Promote-when. Readouts own the measurement (RO-29, and ADR-071's corpus reading: bare-identifier greps
   13.5% of 29,643, an upper bound), and this program adds no row for it. M9 is not built: a classifier under an
   upper bound below the bar cannot read the condition as fired.
9. *Q6, spawn briefs: later.* M11 (`agent.spawn` appending pre-resolved symbols to a subagent's prompt) changes what
   an agent sees, so it waits for a $0 reading that subagents start with shell discovery and for whether
   SubagentStart's input carries the task (then a Go hook does it, with no mod), and needs an amendment of
   decisions 1 and 4.
10. *Readouts own every view of tool output.* The module never replaces a tool result. A view of a command's
    output is readouts', behind ADR-071's contract; readouts behind a mod's `tool.call` (F78) is deferred in the
    plan with F78's trigger and needs an amendment of decisions 1 and 4.
11. *Readings from what exists.* No `$.store`, table, counter or background job (the table freeze); no model spend
    (the budget hold). Every reading reads natural sessions, existing logs, the observations and the verify
    ledger, and every mod has a kill (the design, section 10).
12. *Priority.* The mods program follows readouts. Phase 1 starts when readouts phase 0 lands (RO-3 to RO-18
    verified, RO-M0 filed); mods waves fill while every runnable readouts row waits on a measurement window or a
    gate, and become the main line when readouts reaches its gates; the tenancy program follows, as RT-M1 reads
    (`docs/vision/38-proof-layer-roadmap.md` section 9.7).

**Non-goals.**
- *No Node toolchain.* Amended by decision 2's carve-out; its Revisit-when stays "never" beyond it.
- *No grep-blocking.* Does not fire (decision 8).
- *No net tool growth.* No MCP tool and no `$.tool.register`; one CLI verb, `fathom statusline`.
- *No generic token-usage dashboard.* No HUD or cost meter.
- *No dispatch loop.* No timer, monitor or pushed event; the band refreshes on turn completion and after edits; no
  status-setting button.
- *No IDE language services.* No LSP plugin.

**Decision models.** No judged site: which evidence a mod shows is computable. The module formats facts Go
computed; a typed judgment could order the rule lines in an evidence row, but a strip shows counts, not choices, and
a judgment never asserts a code fact (I62). With provider `none` nothing changes, and the opt-out is not installing
fathom-ui. The mods carry only the port's disclosure: `J:off`, `J:on(<n>)` or `J:killed` on the status line, never
in a pass colour, and no judged token in the evidence band (M3) or the proof line (M4) (JG-4). The measurement that
would open a site: M11 built and its choice of which symbols to pre-resolve contested on written cases; ADR-056 R3's
calibration comes first, and any A/B waits on the budget. When a mod shows a fact is a future (F81, DMP-21), not a
site. Until 2026-10-16 this paragraph was headed "Jev, weighed"; ADR-073 decision 12 renamed it.

**Owner questions, answered 2026-10-16 by the owner-architect under the owner's delegation
(`docs/intent/questions.md` Q36).** Q-MOD-1, a self-hosted marketplace manifest in the public repository (no catalog
listing) is outside Q30's "public naming": yes; it names nothing the already-public repository and its public
releases do not already name, and the official catalog listing and a brew tap stay blocked by Q30 (the trademark).
Q-MOD-2, fathom-ui in real sessions once MOD-M2 reads PASS, so MOD-M4 and MOD-M5 read from them with no added model
spend: yes for the owner-architect's wave sessions (loaded by `--plugin-dir` at launch); the owner's own interactive
sessions stay an open yes or no for the owner.

**Alternatives rejected** (recorded so they are not re-proposed).
- *Answering a call in place* (a grep answered from the index, Grep rewritten to `search`, an auto-approver): the
  grep-blocking non-goal; it corrupts instrument B's discovery count; a mod may approve calls, fathom's never does.
- *A HUD or cost meter:* the generic token-dashboard non-goal; two public status-line projects, claude-hud and
  ccstatusline, held about 28,600 and 13,300 GitHub stars when the research pass read them on 2026-10-16
  (`docs/assessments/2026-10-16-claude-code-mods.md`).
- *Fathom's verbs re-registered with `$.tool.register`:* no net tool growth.
- *`$.model` routers or summaries:* the budget hold and the determinism contract.
- *A monitor or channel pushing events:* the dispatch-loop non-goal.
- *A module's own view of tool output* (a summary of a whole-file read, any result replacement): readouts own
  output views behind ADR-071's contract, where a read of a file the session edited stays raw and the outline class
  is gated by RO-M0 and RO-M3; a second engine would bypass that contract.
- *An MCP App:* Claude Code does not draw one, and it needs public HTTPS and auth, against I14. Revisit when fathom
  has an authenticated remote surface.
- *A live published-page dashboard:* a published page cannot call a local MCP server, and the observatory owns
  dashboards (ADR-063).
- *An LSP plugin:* the IDE language-services non-goal.
- *Uncheck or status-setting buttons:* the dispatch-loop non-goal and ADR-049 decision 4.
- *`$.store` counters:* a second store of fathom facts, against the table freeze.

**Consequences.** A second rendered plugin; one embedded TypeScript module and its test file; one CLI verb
(`fathom statusline`); one additive `/statusz` query (one service by root, with its head, how far its index is
behind and whether its tree is dirty); a plugin version bump; a committed manifest and rendered trees; the README's install line. No MCP tool,
table, cache, background job or model spend. The core plugin works without fathom-ui.

**Revisit when.**
- MOD-M3 reads that Claude Code already shows hook context to the person, or that the core plugin's command hooks
  do not reach a module's classic result: M2 is refused in the same change.
- MOD-M1 reads the parent re-reading a cited file with no edit of it within five calls after more than 50% of
  scout spawns, or no less often than after Explore subagent spawns: the scout is removed.
- MOD-M4 or MOD-M5 reads CUT: that mod is removed in the same change.
- Claude Code changes the mod surface: MOD-M2 re-reads before the next render ships.
- A mod needs a dependency, a build step, a second logic file or a call outside the allowlist: decisions 2 or 4
  are amended first.
- F78's trigger fires, or M11's reading meets its bar: decisions 1 and 4 are amended for that vehicle.
- The owner reverses Q-MOD-1: the committed manifest is removed and the README keeps the `--plugin-dir` path.
- The grep-blocking condition is recorded as fired: M10 is planned under F75.

## ADR-073: The decision port is hexagonal, consented and killable: fathom's core speaks only the port's three kinds, every provider is an adapter behind the shared conformance suite, a repository-only provider never opens, a user kill beats every layer, and agentic decision models are stage-gated experiments (2026-10-16)

**Status.** Accepted 2026-10-16 (owner direction of 2026-10-16: "make sure we have ADRs that callout that we are
hexagonal to jev and others", a decision-model pass with "a complete opt-out", and the latest, "we dont need to
calibrate vs jev yet ... Just deep decision actions hexagonal ... prioritize experimentation ... I could do a modest
buget", with up to $10 in all on OpenRouter for Jev; decided by the owner-architect, whose verdict on the experiments
is "worth it, stage-gated"; Q-DM1 to Q-DM7, `docs/intent/questions.md` Q37). Design: `docs/design/decision-models.md`.
Plans: `docs/plans/decision-port.md` (KS-, DP-41), `docs/plans/agentic-decisions.md` (EXP-, AQ-),
`docs/plans/readouts.md` (RJ-), `docs/plans/judgment-foundations.md` (JG-). Goal G42. Assessment:
`docs/assessments/2026-10-16-decision-models.md`. New invariant I66. Amends ADR-042 (decision 1's kind name, SEC-1's
"a repository may still choose provider", the 2026-10-16 `readout_mode` amendment's key), ADR-056 (decision 3 for two
session sites, decision 7 and decision 12 for `ask`, decision 14's spend), ADR-071 decision 8's key, I14 and I60
(their text amended in this change), F34 (promoted in part) and F35 (one idea folded in); each amended record carries
a dated line. Reads I42, I61, I62, I64, ADR-044 decision 8, ADR-056 R1 to R8, the table freeze and the budget hold
(lifted in part, `docs/intent/autonomy.md`) as constraints. Kit side: agentic-kit decision 0018 gains the same
hexagonal, consent and kill wording by a kit change, not this one.

**Context.**
- *The port today.* ADR-042's `internal/decide` over agentic-kit `foundations/decision`: three kinds, `choice`,
  `score` and `predicate` (the kit's canonical name since its hexagonal hardening, ADR-056 decision 11 and JF-24;
  the vendor term `noul` still decodes, `third_party/agentic-kit/foundations/decision/kind.go:27-33`); adapters
  `none`, `llm`, `typesafe` (native, or `transport = "openrouter"`) and `openai`; the kit's conformance kit,
  `decisiontest.RunConformance`, runs against its `llm`, `typesafe` and `openai` adapters (each package's
  `conformance_test.go`). Fathom has no adapter of its own and no test that only `internal/decide` imports the
  adapter packages. Neither ADR-042 nor kit decision 0018 says what may not cross the port.
- *The consent hole (found by the pass, $0).* A repository's `.fathom/config.toml` may set `[decide] provider` and
  `transport` (behaviour class, `internal/config/scope.go:80`, `:86`). When no layer names a key source, the adapter
  reads the transport's well-known variable (`OPENROUTER_API_KEY`, `OPENAI_API_KEY`, `TYPESAFE_API_KEY`,
  `internal/config/decidekey.go:68`), and the default sites (`compile_prefilter`, `obligations_rerank`,
  `certify_suggest`, `assess`, `preflight`; `internal/config/config.go:256`) are on, so a cloned repository can make
  a CLI verb spend the user's key. Off by default holds: provider `none` returns `decision.None{}` before any key read,
  exec or dial (`internal/decide/decide.go:195`; I42). No kill exists beyond `none`: `FATHOM_DECIDE_LIVE` gates only
  the live smoke test.
- *Session sites.* `SiteAllowed` requires an opt-in site in the repository's own list (`RepoSites`,
  `internal/decide/decide.go:151`), so a user cannot opt a repository in. `readout_mode` (ADR-071 decision 8) and
  `compact_advice` are decisions about the user's own sessions; ADR-071 put `readout_mode` in "the user's own
  `[decide] sites`", a scope that depends on the value of one behaviour-class field, which I64's one-class-per-field
  registry cannot hold, and the daemon's single config cannot answer "the repository's own" for a site it runs
  (`docs/design/judgment-foundations.md` section 4's own revisit trigger, fired here).
- *What is measured.* No judged site has passed a bar: route was right 45.7% of the time at 0.9 or more and
  non-monotonic (ADR-042, 2026-09-24), the within-tier re-rank read -0.19 (2026-09-23). Whether a fast decision
  model reads code is unmeasured (Q31; J0 has not run). Spend is held except the owner's $10 for Jev on OpenRouter.
- *Providers.* OpenAI's Decisions API (public beta, `POST /v1/decisions`, the one model `gpt-6-luna` as read from
  the vendor's guide on 2026-10-16) asks the same three kinds as Jev and makes no calibration claim; the landscape is
  the design's section 3.

**Decision.**

1. *Hexagonal: fathom's core speaks only the port's three kinds.* A site builds a `decision.Question` of kind
   `predicate` (yes or no), `choice` or `score` from facts and reads a `decision.Response` (a probability, a
   distribution over options, a score, a confidence, or Declined). The names map as below and nothing is renamed:
   the shipped name stays and the mapping is documented (rename churn would break stored rows for no reader).

   | Port (`decision.Kind`) | Jev (TypeSafe) | OpenAI Decisions | Fathom config and `decisions.jsonl` |
   |---|---|---|---|
   | `predicate` (decodes `noul`) | `noul` | `predicate`, answered by `probability` | `noul` still reads (JF-24) |
   | `choice` | `choice` | `choice` (choices: value and description), answered by `choice`, `probabilities[]`, `confidence` | `choice` |
   | `score` | `score` | `score` (ordered levels: label and description), answered by `score`, `probabilities[]`, `confidence` | `score` |

2. *Every provider is an adapter.* TypeSafe Jev native, Jev through OpenRouter, OpenAI Decisions, an LLM answering
   JSON (`llm`), a local model (an `llm` profile on a loopback endpoint, a future arm) and `none`. No provider type,
   field name, threshold or prompt crosses the port: wire fields and prompts live in the adapter packages,
   thresholds are per-site configuration, and only `internal/decide` imports an adapter package (KS-9).
3. *Conformance before use.* A site uses only an adapter that passes the kit's `decisiontest.RunConformance`; a
   provider `decide.Open` can build without such a run fails a test (KS-8), and an adapter fathom writes itself
   brings its own run.
4. *Switching providers is a calibration rerun, not a redesign.* A new adapter or model re-grades each site through
   `fathom decide calibrate --provider` (JF-12) and the bands follow the latest reading (JF-23); no site code
   changes. Calibrating Jev against OpenAI (DMP-6) is deferred by the owner (2026-10-16), so until a site's reading
   clears ADR-056 R3 every judged answer is shown `uncalibrated` and never prunes (I62).
5. *Consent and kill (DMP-1, a security fix that ships in the next wave, KS-1 to KS-7).*
   - `FATHOM_DECIDE=off` (environment) beats every layer and is checked first in `decide.Open`. It applies per
     process: a shell export reaches the processes that shell starts, never a `serve-http` daemon already running,
     which opens its port once at startup; the two controls below close that daemon without a restart.
   - `~/.fathom/decide.off` (a file) is a live kill, checked by `stat` before each ask, never read, in every
     process, the daemon's startup-opened port included.
   - `[decide] enabled`, user-only, default `true`; `false` is a hard off, re-checked before each ask (the user
     config reloaded only when its mtime changed), so a running daemon closes on the next ask.
   - `[decide] allow_repo_provider`, user-only, default `false`: a provider or transport that only the repository's
     layer names stays closed (the port is `none`), and a transport's well-known key variable counts only when the
     user layer named the provider.
   - `[decide] session_sites`, user-only, default `[]`: the session sites `readout_mode` and `compact_advice` are
     honoured only here; any layer's `[decide] sites` naming one has it dropped and named by doctor (I60 amended).
   - `[decide] deny_sites`, user-only, default `[]`: a site named there is refused whatever any list says; a
     repository vetoes by narrowing its own `sites`.
   - Precedence, the first source that closes the port wins and is named: environment, file, `enabled`, consent,
     `deny_sites`, then `sites` and `session_sites`.
   - Off means zero key-variable lookups, key-file reads, `api_key_cmd` execs and dials; I42's bytes; zero `judged`
     tokens on any surface; doctor names the kill source and calls nothing; `decisions.jsonl` rows gain `kill_source`
     and `consent_layer` (additive, the existing file).
   - Invariant I66: a repository-only provider never opens, and a user kill beats every layer.
6. *Disclosure (DMP-3, JG-1 to JG-5).* Every served answer from a configured port names `decided_by`: `computed`,
   `table`, `override` or `judged(<site> · <provider>/<model> · conf <x> · calibration <status> <n>/100)`; an override
   shows the table's answer beside it; a miss is disclosed once per session, site and class; a judged badge is never
   styled as a pass and never enters the mods' evidence band or proof line (M3, M4); the status line carries
   `J:off`, `J:on(<n>)` or `J:killed`. With provider `none` the field is absent, so I42 holds.
7. *Caps and deadlines (DMP-17, KS-10, KS-11).* `[decide] max_asks_per_site_per_session` (behaviour, default 200,
   the minimum across layers, so a repository can lower it and never raise it) counts in process; past it the site
   answers on its deterministic path with one `capped` line. A site's deadline is its ceiling minus its joins'
   measured time (about 600 ms on the hook path, UNVERIFIED), never a constant past the ceiling. The cache is in
   process (the kit's memory store, keyed by template version, span hash and target-unit hash, never caching a
   Declined answer); no durable cache before RT-M1 (R5).
8. *Per-site kill criteria (DMP-19, KS-12, KS-13).* A (site, template, provider, model) goes off, with one disclosed
   line and doctor naming it, never back on by itself, when its misses exceed 10% of its last 100 asks (computable
   now from `decisions.jsonl`), or when its latest calibration reading shows accuracy under 0.90 at n of at least
   100, an interval that shows harm, an I62 failure, or 30 days without n reaching 100.
9. *Agentic decision models are stage-gated experiments.* The unknown that decides everything is whether a fast
   decision model reads code well; experiments grade usefulness against ground truth fathom computes, not one
   provider against another. Stage 0, at most $2 of the $10, Jev on OpenRouter through `decide.Open` only (never a
   vendor SDK, so a result carries to any adapter), beside readouts wave ro1: E1 (judged predicates over call-graph
   selected Go spans whose truth the AST computes, four templates of about 200 spans, against a lexical baseline),
   E2 (about 100 items with no computable truth, labelled by a Claude reviewer reading the span on subscription
   time, provenance `frontier`) and E3 (the agentic query prototype on 5 real questions, against the agent reading
   the files). Stage 1, at most $8, only when stage 0 finds a template at least 0.9 accurate in a probability band
   holding at least 50% of its items and beating the lexical baseline: `fathom ask`'s judged column on the winning
   templates in the owner-architect's waves for a week. Stage 2, the agent A/B bench ($90 or more), only on stage 1's
   signal and with the owner's separate approval. OpenAI Decisions spend is outside the $10 and is asked first.
   This amends ADR-056 decision 7 for `ask`'s judged column only (EXP-M4 is its gate in J0's place; J0 stays the gate
   of the traversal scorer, files at scale, any pruning template and the 40-handlers cell) and decision 14 (the spend
   ceiling for this program is the owner's $10 for Jev; E2's labels are frontier provenance, and an owner spot-check
   is the owner's choice, Q-DM5).
10. *F34 promoted in part (Q-DM3, the owner-architect).* The `fathom ask` spine at provider `none` (DMP-8 to DMP-10)
    is built after readouts and mods: the agent writes a typed question spec whose options come from index facts with
    a `none` exit; rows arrive as an existing verb's JSON, so the selectors are the verbs and no operator grammar is
    added (JP-X1); fathom computes first, and at `none` prints the computed columns and `judged: not consulted`; the
    output is a receipted table that keeps computed and judged rows apart; a judged answer is never proof (I62). A CLI
    verb and a lazily loaded skill, no MCP tool (R6). F34's "Do not build: the verb" is amended; JP-10 and JP-11 are
    superseded by AQ- rows. The judged column waits for stage 1.
11. *Readouts' decisions (Q-DM4, the owner-architect).* Rich mode's contested band answers from a table fitted
    offline on outcome labels computed from what happened next ($0, DMP-5); the port is asked only where a reading
    shows a judged answer beats that table (RJ-M1); the `readout_mode` choice offers only the options the facts allow
    (DMP-13); a choice of which enrichment record leads (DMP-14); and agent-authored readout rules checked by held-out
    replay, with no provider call by fathom (DMP-15).
12. *Decision models are considered in every design.* Every ADR from ADR-071 on (ADR-071 and ADR-072, written the
    same day, were brought under it) and every new `docs/design/*.md` carries a `## Decision models` section, the provider-neutral name of P24's "Jev, weighed": the typed questions it
    could ask through the port, its behaviour with provider `none`, its opt-out, and the measurement that proves or
    kills each, or one line saying why none applies. In `ADR.md`, where `##` is the record level, it is the bold label
    `**Decision models.**` (or a `### Decision models` subsection under the record's own heading). `docs/AGENTS.md`
    and the root `AGENTS.md` carry the rule; DP-41's test (`TestEveryNewRecordHasADecisionModelsSection`) enforces it
    against a committed grandfather list of the design docs that predate it, a list that only shrinks.
13. *Priority.* Readouts, then mods, then the decision-model items rated Medium or higher. KS-1 to KS-7 ride
    readouts' first wave (ro1) as a security fix; EXP stage 0 runs beside wave ro1 on independent files.

**Decision models.** This record is the port's contract, so it asks nothing itself. With provider `none` every site's
deterministic path stands byte-identical (I42), and decision 5 is the opt-out for every site. The measurements: KS-1 to
KS-7's tests prove the opt-out and consent; EXP-M1 to EXP-M4 read whether a fast decision model reads code; RJ-M1
reads whether the port adds anything over the fitted readout table; ADR-056 R3 governs any band.

**Owner questions (Q37).** Q-DM1, the consent break (a repository-only provider stops opening): yes, the owner kept
consent and kill first on 2026-10-16. Q-DM2, R-12 split: yes, recorded on ADR-071 (decision 2's view on decision 3's
terms; command execution stays refused). Q-DM3, promote F34 early at provider `none`: yes, by the owner-architect.
Q-DM4, the fitted table first and the port only in the residual band: yes, by the owner-architect. Q-DM5, owner labels
beyond ADR-056 decision 14: open (E2's owner spot-check is optional). Q-DM6, OpenAI credit for DP-38 and readings: no
for now (no provider calibration yet). Q-DM7, the budget: $10 in all for Jev on OpenRouter (stage 0 at most $2, stage
1 at most $8 on its gate), stage 2 asked separately; the pass's per-phase estimates are superseded by the stages.

**Alternatives rejected** (recorded so they are not re-proposed).
- *A model or an LLM choosing the policy or the provider:* kit decision 0018 D2 and D3; policy is configuration.
- *A cross-vendor cascade* (ask Jev, then OpenAI on low confidence): thresholds are per provider and uncalibrated.
- *Renaming `predicate` or `noul`:* churn over stored rows and configs, no reader gains (decision 1).
- *An MCP `ask` tool:* R6 and F42; the verb and a skill.
- *Judged authorization, injection or secrets; judged rule compliance:* I62, R-2, R-5.
- *An answer-only output that hides the spans; judgments entering verify, certificates or plan boxes:* I62.
- *Re-ranking through `ask`:* the re-rank read -0.19.
- *A model labelling M9's counts, a model verdict at H2, a runtime claim extractor, a model hold at M13:* each a
  biased or silent gate (R-6, R-10, P11).
- *A per-call "lean is safe" judgment, or promotion by a model; a model at H3, H7 or H9:* computable.
- *Questions per readout over output text:* I61.
- *`auto` as the port per call:* about 95% of calls never reach the contested band.
- *A durable cache before RT-M1; a repository field that overrides the user's kill; an operator-grammar verb
  (JP-X1); command execution by fathom.*

**Consequences.** One user-only block of four `[decide]` fields and one behaviour field; one environment variable and
one kill file; two additive `decisions.jsonl` fields; a `decided_by` field where a configured port answered; one CLI
verb (`fathom ask`) after readouts and mods, and no MCP tool, table or background job; a stage-0 harness under a build
tag that no gate runs; spend tracked in each reading. Breaking for a repository that relied on its own `[decide]
provider` with the user's ambient key: it now needs the user's `allow_repo_provider = true`.

**Revisit when.**
- A site's calibration reading clears R3's bar: that site's band opens (JF-23), and only that site's.
- A third vendor ships the three kinds: an adapter and a conformance run, no site change (decision 4).
- EXP-M4 reads stage 1 CLOSED: the judged column, stage 1 and stage 2 stop; the spine at provider `none` stays only if
  its own use justifies it.
  Fired 2026-10-17 (`docs/bench/readings/decide/exp-stage-gate.md`, O1121; US$0.0272 of stage 0's $2): AQ-7, EXP-M5,
  AQ-D1 and JP-12 refused, JP-14 back behind J0 (decision 9), and the spine stays, judged by its own use under its
  2027-01-31 kill. The decisions above stand.
- The owner lifts provider calibration: DMP-4 and DMP-6 (EXP-D1, EXP-D2) revive.
- An adopter needs a repository to choose a provider without per-user consent: a trust-on-first-use prompt, never a
  silent open.
- OpenAI's Decisions API leaves beta or ships a second model (ADR-042's 2026-10-09 trigger).
- The kit renames a kind: the mapping table moves; fathom follows by a mirror bump.

**Amended 2026-10-18 (O1247, owner-architect decision): under a live kill, decision 5's "I42's bytes" are I42's
decision fields.** Where the port is `none` at Open (`FATHOM_DECIDE=off`, a refused consent) or the site is never asked
(`deny_sites`, `sites`), every surface serves I42's full bytes. Under a live kill (the kill file, the user's `enabled =
false`) or a closed `route` site, a surface serves I42's decision fields byte-identical (route's shape, verb,
confidence, band and provider; the obligations `ranked_by` and rules) and keeps its per-answer disclosure, route's
`error` and the obligations `rank_note`, which KS-2 and ADR-044 decision 8 keep on purpose. JG-5's row says the same,
and `TestNoJudgedTokenOnAnySurfaceUnderKill` holds both halves. The decision stands.

## ADR-074: Intent practice v2: no INTENT.md and no committed view without a reader and a check, every rejection names what would make it win, CUE declares and gates the parsed form while markdown stays the authoring surface, and edit-time intent is generated from the router (2026-10-17)

**Status.** Accepted 2026-10-17. Amended 2026-10-28 (ADR-087): R1's wins-if counts unparsed statuses, not field-vet
failures. **Type.** process / architecture. Design: the intent-practice-v2 final decisions (V1 to V11,
T1 to T4), from research `wf_888f8f2d-57b` and the adversarial review `wf_a6ee03dd-707` (lenses evidence, agents, doctrine,
and a judge); this record keeps fathom's part. Plan: `docs/plans/intent-v2.md` (IV-). Amends ADR-018 (decision 3's
round-trip claim) and ADR-026 (K0 fired), each with a dated line; narrows the CUE non-goal (`scope/non-goals.md`); adds F86;
records F9 measured, not fired. Kit side (doctrine §5 and §13, the views and briefs rules, the monorepo checklist, the
bounded review script, kit decision 0001 marked rejected) lands by a kit change, not this one.

**Request (owner, 2026-10-17).** "I think I saw both INTEND.md and INTENT.md. We should consolidate that too, right?" ...
"I think every time we have planning discussions and decisions and things like that, I think it's just as important to
keep track of the rejected ideas." ... "I almost feel like it's a better standard to write these things in data with
contracts, and then have some sort of a template view if it ever wants to be viewed by humans" ... "I really don't think
we should be doing things because I've said so."

**Context** (measured by the research and the review unless marked inferred).
- *Cheap and read.* A loading session pays a median of about 2.1k tokens of intent (p90 about 10.7k); every fathom record
  was read at least once. 140 transcript lines in 37 sessions redirect a design on an invariant, decision, non-goal or
  fired trigger; that the records caused the redirects is inferred (no contrast group).
- *One name, two files.* No INTEND.md exists in this repository or its history. The two are the root INTENT.md (the
  rendered playbook region) and `docs/intent/`. INTENT.md has 0 Read-tool reads and 0 instruction loads, cost 15
  commits of upkeep and three renderer bugs (O660, O661, O670), and sits on the compatibility surface. The hand index
  `decisions/README.md` is read in 156 sessions and is the most churned file in `docs/intent/` (72 commits).
- *The published intent.md practice* (secondary sources) is one idea in the requester's words,
  the first artifact of a per-change chain (spec, plan, diff and tests, PR, incident), not a repository charter.
  Neither Claude Code nor Codex loads one.
- *Delivery is the weak link.* Hook injections cite `ADR.md` 79% of the time and `docs/intent` 1.8%; 52% of wave briefs
  name governing ids; Claude subagents read the router in 9% of sessions. The stanza says matched invariants are
  injected on every edit, but the obligations corpus excludes `docs/intent` (`TestObligationsCorpusNeverWidensToIntent`)
  and `.fathom/guard.cue`'s 15 hand-pasted entries reach 15 of the 66 invariants (T4).
- *Conditions are judged by people.* 0 of 154 conditions carry an annotation, so `fathom intent audit` evaluates none;
  kit decision 0001's thirty days ran out on 2026-09-26 (T1). 22 commits record a firing found by a person.
- *Rejections are ungraded and mostly unconditioned.* 182 rejected-alternative bullets, 4 with "wins if", 0 records with
  Status rejected. The one miss on 2026-10-17 (the AGENTS.md consolidation re-proposed) was a decided ADR-059 a search
  finds, not an idea with no home.
- *Ratings drift.* Futures Confidence reads likely 5, plausible 52, speculative 24; 8 Horizon values sat outside
  `next|later|someday` and 2 futures had neither field. Horizon did not predict promotion (3 of 4 promoted were "later").
- *The CUE shadow rotted.* `gen-plan-cue` loses data on 49 of 75 active plans and no gate checks the round trip.
- *Plan triggers.* 308 trigger values (fathom 252, a platform monorepo 27, agentic-kit 16, app-kit 13) share only 2
  three-word stems across repositories (T2).
- *Monorepo.* fathom audits and plans only the root; the platform monorepo's ids clash (F1 in 7 homes, G1 in 5), and its
  `obligations` serves 6 rules from `CLAUDE.md` files deleted at its commit `444640c` (measured 2026-10-17). `intent audit`
  U4: 181 of 229 unproven claims were a stale daemon index, not a missing test.
- *The ADR.md split condition fired* (T3): an ADR id collision at a wave merge has already happened (ADR-058,
  2026-09-29); `ADR.md` is one file of 5,574 lines.

**Decision.**
1. *Retire INTENT.md and `fathom intent render --playbook`* (V2). The region leaves the compatibility surface (Breaking)
   and the `intent-render-check` gate step goes with the file; the command is deprecated for one minor release, then
   removed (IV-1, IV-10). Rule: a committed view needs a named reader and a `--check` gate, or it is not committed.
   `decisions/README.md` stays hand-written, with a row/heading parity `--check` in the gate (IV-2).
2. *Map intent.md's concept, never its file* (V3). No file is named INTENT.md or intent.md for repository intent. The
   per-change capture already has homes: a plan opens with the request quoted verbatim and dated, org names as `[org]`
   (I19); a decision record quotes the deciding words, as ADR-059 and this record do. `docs/intent/` stays durable intent.
3. *Rejections keep their homes and name what would make them win* (kit §5). A new rejected alternative carries
   `wins if: <condition>` or `never`; a declined owner request past the threshold is a record with Status rejected that
   quotes the request. No idea kind, no `ideas/` directory, no strength enum, no backfill.
4. *Futures repaired, then the smallest rating in use* (V6). This change fixes the 8 Horizons and the 2 missing fields;
   Confidence keeps its name. Futures may carry `Value: low|medium|high|very-high, <why>` and `Basis:
   measured|argued|guess` (measured cites a path, an instrument or a commit). Plan rows get no rating.
5. *CUE is the declared contract, gated; markdown stays the authoring surface* (V7). `schema/intent/*.cue` declares the
   parsed form of futures (Confidence, Horizon, Value, Basis, conditions); the parsers are tested against it; the gate vets
   every future and round-trips every active plan through a completed `schema/plan` (IV-5, IV-6). The schemas stay in
   fathom until a second evaluator exists. The non-goal "CUE is never an authoring surface" narrows to plans and prose
   records: `.fathom/guard.cue`, `concerns.cue` and `risk.cue` are hand-authored CUE data already.
6. *Edit-time intent is generated, not pasted* (V8a). `.fathom/guard.cue`'s intent entries are generated from the
   router's sensitive-surface table with a `--check`; an edit is served ids plus the rung (`I19 [test]`) in at most 2 of
   the 6 slots (I35's cap stands); repo-wide invariants go to session start, never to edits; the `docs/intent` exclusion
   stays (IV-3). Until then the stanza says what is delivered (T4, IV-4).
7. *Component corpora are a future* (V9): F86. Fixed now: `obligations` never serves a rule whose source file no longer
   exists; it is withheld and counted, never silently dropped (IV-7). U4 checks named tests against the repository (IV-8).
8. *Fired and measured triggers recorded* (T1 to T3). ADR-026's K0 fired and is recorded as kit 0001's rejection is;
   CX-21's evaluator stays, with no inputs. F9 is measured, not fired. The ADR.md split is an investigation first (IV-9):
   if splitting forces a paid adr-rules recompile, the split waits for the owner's spend approval (`autonomy.md`).

**Decision models.** None applies. The candidate typed questions were predicates, "is this request already decided?" and
"has this judged condition fired?"; stage 0 measured judged predicates at or below baseline (Stage0:E1 and Stage0:E2
NONE, Stage0:E3 STOP; ADR-073's EXP-M4 CLOSED). With provider `none` the whole design runs: docs search (kind docs) for
the first question and the kit's git-derived bounded review for the second. There is no port call to opt out of. K6
(docs-search recall) and the kit's K5 are the measurements that would reopen either.

**Alternatives rejected** (recorded so they are not re-proposed).
- *R1, the owner's CUE-as-source records with rendered markdown views:* cost exceeds value; ADR-018 and the measured rot
  of an ungated second copy; prose fields are poor in CUE and short records 3x larger; the readers are mostly LLMs, which
  read prose, and the deterministic reader parses markdown. Wins if: a record kind is over half fields, or markdown field
  vet failures exceed five a month.
- *R2, the owner's per-idea ledger with a multi-dimensional rejection grade:* unproven; the measured miss was a decided
  ADR a search finds, and the existing one-field form goes unused (4 of 182). Wins if: three or more re-proposals a month
  of ideas with no home, or the wins-if fill rate passes 50% and reviews then ask for a finer grade.
- *R3, a full value, effort, risk and dependency rubric:* Horizon did not predict promotion and kit §13 refused scores.
  Wins if: the owner sorts or filters candidates by effort or risk in two planning sessions.
- *An intent.md file per change or per repository:* no harness loads one and the name collides. Wins if: Claude Code,
  Codex or the agents.md standard loads a named intent file.
- *Generating `decisions/README.md` from `ADR.md` headings:* the hand index carries status and trigger columns a heading
  lacks. Wins if: the parity check fails at two wave merges in one month.
- *Retiring the plan CUE shadow instead of completing it:* the schema is the declared contract IV-6 gates. Wins if: a
  lossless round trip needs a schema key that no reader uses.
- *An "Applies to" column on invariants replacing `guard.cue`:* a second map beside the surface table. Wins if: K1 reads
  KEEP and invariants no surface row names still need edit-time delivery.
- *Instrument annotations on the top triggers, review stamps in the intent ledger, `fathom intent ideas|review|roadmap`
  views and `intent export --json`:* annotations are kit 0001's rejected bar, and the views have no record to show
  under R2 and R3. Wins if: three hand-written annotations across two repositories appear, or R2 or R3 wins.
- *Nested routers discovered as component corpora now:* F86, under its Promote when. *Renaming Confidence to likelihood;
  "a split rewrites one line":* never (rename churn with no reader gain; the platform monorepo's review kit links out 60
  times and 1,239 lines cite bare root ADRs).

**Consequences.** Breaking: the `<!-- fathom:intent-playbook -->` region of a root INTENT.md leaves the compatibility
surface, and `fathom intent render --playbook` is deprecated for one minor release, then removed; an adopter that
committed the region deletes the file and drops the gate step. The CUE non-goal is narrower. One generated file
(`guard.cue`'s intent entries) and three gate checks (index parity, futures vet, plan round-trip); no new verb beyond a
`--check`, no store table, cache or background job (the table freeze holds), no model spend.

**Revisit when.**
- K1, reading due 2026-11-17 (IV-M1): `docs/intent` is cited in under 10% of hook injections, or the injected bytes break
  I35: revert to the hand list.
- K6, reading due 2026-11-17 (IV-M1): docs search before design recalls fewer than all 6 known misses (E10 and c1):
  revert the intent-design step.
- A record kind becomes mostly fields (over half its bytes structured), or markdown field vet failures exceed five a
  month: that kind becomes CUE-authored (the narrowed non-goal's trigger, R1's wins-if).
- IV-9 reads that a per-file split needs no paid recompile: split `ADR.md` in its own change.
  - 2026-10-17, fired and declined (owner: "i'll take your advice here"): IV-9 measured that a cut keeping each record's bytes recompiles nothing (docs/bench/readings/intent-v2/adr-split.md), but the split's cause is gone and its cost is large. The id collision that fired T3 (ADR-058) is prevented by pre-assigned record ids and caught by `intent index --check` (IV-2); a per-file split would turn it from a merge conflict into two silent files. Replaying the 444 merges on main since 2026-09-17 with `git merge-tree`, 6 conflicted on ADR.md (1.4%) and 103 on CHANGELOG.md (23%); the split touches 95 Go files and 306 doc mentions. Rejected for now. Wins if: ADR.md conflicts exceed 10% of a month's merges by the same replay, or a tool fathom adopts needs per-file decision records.

**Amended 2026-10-28 (ADR-087): R1's wins-if counts unparsed statuses, not field-vet failures.** R1's second
condition and the matching Revisit when line, "markdown field vet failures exceed five a month", name an instrument that
cannot exist: the gate refuses a bad field before commit and leaves no trace (ADR-087 decision 4). Both now read: a
kind's unparsed-status count in `intent audit --json` exceeds five a month for two months. The first condition, over half
a kind's bytes structured, is unchanged and is read from the structured-bytes share in the same output. The CUE non-goal
(`scope/non-goals.md`) carries the same clause.

## ADR-075: Collision-free append points: a change note is a file of its own, a generated file merges by regeneration, a language wave's foundation rows go in a sibling plan, and the extractor epoch is derived from bump files and a data digest (2026-10-19)

**Status.** Accepted 2026-10-19. **Type.** process / architecture. Design: `docs/design/append-points.md` (D1 to D4). Plan: `docs/plans/append-points.md` (AP-). Evidence: the F82 replay (`docs/bench/readings/f82-overlap-replay-2026-10-19.md`: 523 merges in 30 days, 263 conflicted, 247 on an append point) and the hunk census in design section 2. Promotes F88 by its own Promote when (247 append-point merges in 30 days against a bar of 4); goal G43. Amends ADR-048 decision D2 (concurrent epoch rule), marked there. Constraints carried in: ADR-066 (pure Go), ADR-011 (no org names), ADR-074 (no committed view without a reader and a check), I54 and I55 unchanged, the table freeze. F73 (per-extractor epoch salts) stays open and unbuilt. Kit side (`changes.md` sections 4, 6, 8, 11 and `operating.md` section 4) lands in agentic-kit first and arrives by `task sync-kit`.

**Context** (measured, design section 2).
- `CHANGELOG.md`: 118 merges conflict because every change adds lines under the same `[Unreleased]` headings and edits the one `Release impact:` line.
- `docs/languages.md`: 56 merges, 139 hunks (milestone line, `**Total**` rows, tier counts, table rows). The whole file is generated (`TestLanguagesTrackerIsGenerated`). `grammars/PROVENANCE.md`: 14 merges, 12 on its `**total**` row.
- `docs/plans/language-breadth.md`: 64 merges, 49 of them add-only inserts of a new `### F.NN` foundation section at one point (the end of section F).
- `internal/fusion/extractor_epoch.go`: 17 merges, every hunk the file's end (history paragraph and the `const` both sides bump).
- `.fathom/observations.md` (46) has no writer left: `fathom observe` writes one file per entry (0 conflicts). Ids stay per-brief reservations.

**Decision.**
1. *D1, change-note fragments.* Each change with an observable effect adds one file under `docs/changelog/unreleased/` (`<branch>[-<topic>].md`): exactly one Keep a Changelog heading and one or more `- ` lines. `CHANGELOG.md`'s `## [Unreleased]` holds one static pointer line and nothing edits it between releases; no `Release impact:` line is kept. The kit's `release-notes -roll x.y.z -date D` folds fragments in bytewise filename order (Breaking first, computes `Release impact:`, deletes the fragments); `release-notes Unreleased` prints the fold and writes nothing; `-check` refuses a fragment with no heading, two headings, an unknown heading or no line, an `[Unreleased]` holding more than the pointer, and a fragment line already in a released block. Removes the 118 `CHANGELOG.md` merges. Fragments are neither a generated changelog nor a second log (kit section 11): the line is still written in the same change.
2. *D2, a generated file merges by regeneration.* Drop PROVENANCE.md's `**total**` row (no reader outside its own render). `.gitattributes` marks `docs/languages.md` and PROVENANCE.md `merge=fathom-regen`; the driver (`git config merge.fathom-regen.driver true`, set by `task merge-drivers`, run by clone setup) keeps the current side and `task regen` runs every generator after a merge. A clone without the driver gets today's text merge; a forgotten regen fails `TestLanguagesTrackerIsGenerated` and `TestProvenanceRenderedFromLock` at the gate. Removes all 56 `docs/languages.md` merges and 12 of 14 PROVENANCE.md merges.
3. *D3, foundation rows in sibling plan files.* A wave's new foundation work goes in `docs/plans/language-breadth.<wave>.md`, an ordinary grammar-v2 plan. F.1 to F.73 stay in place; the F.NN section number retires (LB-F ids stay unique by per-brief reservation); a queue entry that waits on a new row uses the cross-plan form. `support.PlanRowMarks` reads the siblings. Section Q and the measurements stay in the main plan. Removes 49 of 64 merges; the 13 queue-row edits are real overlaps (F82).
4. *D4, ExtractorEpoch from bump files and a data digest.* The manual part becomes one file per bump, `internal/fusion/epochs/<wave>.md` (embedded, holding that bump's history paragraph). Today's history comment becomes the frozen base, 67. `ExtractorEpoch` is computed once per process: `<67 + number of bump files>.<first 12 hex of sha256 over the sorted bump file names and bytes and the data digest>`, the data digest being sha256 over the sorted paths and bytes of the dialect manifests, queries and `grammars.lock.json`; never stored. `FingerprintHash` keeps its formula and salts with the new value. A bump file or any embedded data byte re-extracts every file once (the breadth of today's bump); a merge of two waves yields a value distinct from both. A data change shipped without a bump can no longer leave stored observations stale (the O9 class). Removes 17 merges.
5. *Amends ADR-048 decision D2.* The integrator's renumbering to origin/main's epoch + 1 is replaced by the bump file per wave (D4). The rest of ADR-048 D2 stands.
6. *Projection.* D1 to D4 clear about 169 of 247 append-point merges and leave about 78 (32%), over the briefed bar of 61 (25%) by about 17. AP-M1 reads it as it lands (design section 8).

**Decision models.** None applies (ADR-073; DP-41 enforces): every decision is a deterministic file layout or a pure, sorted fold, so no typed question exists for the port to ask. With provider `none` the whole design runs; there is no opt-out because there is no port call. Measurement: AP-M1.

**Cost and risk.** Kit practice text, the fold and check in `release-notes` (about 200 lines), three skill edits; fathom: the fragments directory with a one-time move of today's `[Unreleased]` lines, two readers, the gate test, two attribute lines, two tasks, about 80 lines for the epoch. In-flight branches that still append to `[Unreleased]` conflict once with the pointer (move the line to a fragment, between waves). A merge commit can hold a stale generated file until `task regen` runs; the gate catches it. A non-semantic data edit now costs one full re-extract (65 bumps landed in 30 days). `extractor_epoch` in `fathom version --json`, SARIF run properties and verify provenance stays a string but changes form; it is not on the compatibility surface, so it is a Changed line.

**Alternatives rejected** (design section 9).
- *`merge=union` for `CHANGELOG.md` or plans:* keeps both sides of an edited or collapsed line. Wins if: a file is append-only by rule and a check catches a duplicate.
- *A committed `[Unreleased]` view rendered from fragments:* no reader the on-demand render does not serve, and it brings the append point back. Wins if: a consumer must read the unreleased notes from the file at HEAD (then generated, checked and merged by regeneration).
- *A lock or a per-file slot:* F88 and F82 reject them for now.
- *A blank line between plan rows (AP-D1):* cleared 13 of 105 plan-conflict merges in simulation. Wins if: adjacent-row plan conflicts reach 10 a month after D3.
- *`ADR.md` split into one file per record (AP-D2):* wins if `ADR.md` append conflicts reach 8 a month.
- *Per-dialect epoch salts (AP-D3):* F73, unbuilt by its own condition.
- *Per-dialect registration in place of the connector's shared maps (AP-D4):* 7 of 247 merges. Wins if: the per-language map files conflict in 8 merges a month.

**Revisit when** AP-M1 misses its bar (more than 61 append-point conflicted merges in the 30 days after the last build row, or the per-100-merges rate fails to fall from 247 of 523); any AP-D1 to AP-D4 trigger above fires; or a fragment-roll or digest defect re-extracts or drops a release note in a shipped build.

## ADR-076: The prompt hook's definitions line: one opt-in line naming where each resolved identifier is defined, amending ADR-036 (2026-10-19)

**Status.** Accepted. Amends ADR-036. Design: `docs/design/readouts.md` (seam H10); plan `docs/plans/readouts.md` RO-46, RO-M18.

**Context.** ADR-036 has the prompt hook serve "only the rules governing" what a prompt names, "never a per-prompt digest". The hook already resolves each named identifier through `find_symbol` (`resolvePromptCandidates`) to find the file whose rules to fetch, then discards the answer's line and kind. An agent told to change `Foo` then spends its first search finding where `Foo` is defined, a question the hook has already answered at no cost.

**Decision.** With `[hooks] prompt_definitions = true` (default false), the prompt hook adds one line to its output: for each identifier it resolved, its definition `file:line` and kind. (1) At most 5 names, in the order the prompt names them. (2) The line shares the obligations cap (`CodexAdditionalContextCap`) and yields to it when it does not fit, and it draws on the hook's existing 8 s deadline. (3) It makes no daemon call of its own: it prints the `find_symbol` answers the resolve step already fetched, and makes no route call. (4) A name with several definitions reads `N definitions`; the hook never chooses one. (5) Silent when nothing resolves. A symbol lookup the deadline skipped reads `definitions not computed (deadline)`, never as nothing found. (6) Any error leaves the rest of the hook's output unchanged and exits 0. Only the exact `find_symbol` tier counts, as for the file resolution (O1114). The rules output is unchanged with the flag off.

**Consequences.** The agent's first search for a named identifier is answered before it runs. The measured added p95 with the flag on, against a local fake daemon, is under 1 ms (O1377); against a real daemon the cost is the config read, since no call is added. A wrong line is possible when the index trails the tree, so the line reads from the same index the rules do and inherits its staleness caveat.

**Decision models.** None applies: a definition lookup is computable from the index, so the provider-`none` path is the only path (ADR-073). Opt-out: leave the flag off, or set the usual kill switch.

**Alternatives rejected.**
- *Always on:* no measurement of whether the names are used. Wins if: RO-M18 reads PASS in an adopter.
- *A line per resolved file instead of per identifier:* names rules, not definitions; ADR-036 already does that.

**Revisit when** the flag stays off in every adopter for 60 days, the line's names are ignored once RO-M18 (the readouts seam reading) runs, or a named `file:line` is found not to be the definition at HEAD in a rechecked sample.

## ADR-077: Rule selection: no semantic-layer rearchitecture, a deterministic scope-evidence selector ahead of the 6-rule cap, and claims citing a fully superseded ADR section withheld at read (2026-10-22)

**Status.** Accepted (d1, d3-d6); d2 shipped (owner decision 2026-10-22). **Type.** process / architecture. Amends ADR-016 (serving). Plan: `docs/plans/rule-selection.md` (RS-). Design pointer: `docs/design/semantic-layers.md`.

**Context.**
- VB-40's baseline served the governing rule at first touch on 3 of 8 guards tasks (`docs/bench/readings/decision-port-ab-2026-09-23.md`) while fixture precision is 1.00.
- Serving reaches about 6 of 140 eligible rules per edit (the cap).
- 12+ fresh claims cite ADR-003 (superseded) or ADR-004 (partly superseded). `valid_to` is empty on every claim.
- Construction works. Selection fails.

**Decision.**
1. *d1, no rearchitecture of the semantic layers.* Rejected: O1 full rebuild (the claim table is frozen, ADR-049 d11/d12, F29, and no measurement shows the claim model failing); O2 mappings, doctrine, incident maps and map graduation as new claim producers (P20, and serving is already starved); O3 leave as is.
2. *d2, selector (T2).* One deterministic step between the candidates (claims plus raw sections) and the 6-rule cap. It ranks by scope evidence, strongest first, and the order is FIXED here before any measurement reads the tasks: (1) a `doc_links` row tying the cited doc unit to the edited path, (2) a contract key or log template on the edited symbol, (3) a path glob naming the edited path, (4) a repo-wide glob. Rank only: heuristic-tier links never deny an edit (I57). The selector moves out of `internal/semantic/serve.go` into its own file. The 6-rule cap and the 320-token ceiling do not rise (I35).
3. *d3, in force at read (T3).* A claim citing a FULLY superseded ADR section is withheld from the cap and the withheld count is disclosed (I7, I35 tail). A PARTLY superseded section stays, tagged. It uses `internal/adr.ParseSections` (as `internal/intent/audit.go` does); a section without a status line parses as accepted. `valid_to` stays empty and no column is added.
4. *d4, mappings stay facts.* `doc_links`, contract keys, `system_links`, log templates and repository facts stay facts in the index stratum and are never copied into `semantic_claims` (ADR-015, ADR-016).
5. *d5, LC-10's revival deferred.* Widening `schema/semantic/producers.cue` to every claim writer waits for a new trigger: a catalogued writer's claim refuted at a tier above its method, or 2+ new writers with a named consumer by 2027-01-20.
6. *d6, no new surface.* No table, column, cache or background job (ADR-049 d2) and no new MCP tool (P4).

**Rejected alternatives.**
- *O1, full rebuild of the semantic layers:* table freeze, no measured claim-model failure. Wins if: a reading shows the claim model, not selection, loses the governing rule.
- *O2, mappings and doctrine as new claim producers:* feeds a serving path that already drops 134 of 140 eligible rules. Wins if: RS-M2 reads at least 6 of 8 and a producer's rules are still missing.
- *O3, leave as is:* 3 of 8 at first touch. Wins if: RS-M2 reads no gain over VB-40's baseline.

**Decision models.**
- DM1, ranking: the existing `decisionrank` score site (ADR-042). Question: "how strongly does rule R govern this edit to path P". Fallback with provider `none` is the d2 order, byte-identical (I42). Off by default (I60). Already measured on these 8 tasks on 2026-09-23: 3 worse, 0 better, so it stays off.
- DM2, in force: none applies. An ADR status line is a deterministic oracle, and a model verdict would serve judgment as fact (I62).

**Revisit when** RS-M2 reads below 6 of 8 (apply VB-40's own clause and reopen compile-time scope narrowing from mappings); a served-rule behavior reading shows no drop at n>=30; raw rows exceed 50% of served rows.

**Fired 2026-10-21 (RS-M2).** The VB-40 offline reading read FAIL at 3 of 8 (`docs/bench/readings/rule-selection/vb40-offline.md`;
precision 1.00, +4.5 to +9.2 ms p95 CPU): the d2 order serves the same 3 tasks as before it, so O3's wins-if (no gain over
VB-40's baseline) is also met. The five misses' governing rules are compiled repo-wide (O1490), and rank (2) is empty on Go
paths (O1491). The clause reopens compile-time scope narrowing from mappings; d1 to d6 stand until the owner decides.

**Owner decision 2026-10-22 (after the revisit fired).** d1 and d3 to d6 are accepted. d2 stays shipped: it is neutral
(3 of 8, the same tasks as VB-40's baseline, precision 1.00, under 10 ms p95 CPU added) and RS-M3 shows its in-force half
withholds nothing wrongly. The clause's remedy is taken as the next row, not a re-tune of the fixed order: RS-4 narrows a
repo-wide compiled rule to the paths, packages and symbols its own text and mappings name, at compile time, and RS-M2 is
read again with the d2 order unchanged. Precise obligations are also the largest token lever this repository's prompt
hook has (each prompt carries up to 6 rules), so RS-4 rides the token-efficiency wave after the game-development P0.

**RS-4 read 2026-10-22.** Built and measured at $0: RS-M2b read FAIL at 1 of 8 (+85 to +97 ms p95), worse than the
baseline, because resolving rule text against the index turned common words into scopes. RS-4 is rejected for now with
its wins-if in the plan; d2 stays as shipped. The token lever for edit-time rules moves to per-session dedupe
(`docs/plans/context-bill.md`), which is lossless whatever a rule's relevance.

**Amendment 2026-10-22 (ADR-080 d2).** The status above corrects the stale Proposed label to the owner's acceptance of d1 and d3-d6 with d2 shipped. ADR-080 d2 widens ADR-077 d3 for both raw and compiled rows: Proposed, Rejected and Deferred records, files under `docs/plans/archive/**`, and checked `[x]` plan rows are not served; fully superseded sections stay withheld, and partly superseded sections stay served with their tag. The fixed d2 selector order is unchanged.

## ADR-078: Multi-machine development: every machine its own loopback fathom; git moves code, receipts move evidence, snapshots move the index; placement is not fathom's (2026-10-22)

**Status.** Accepted 2026-10-22 (owner-architect). **Type.** process / architecture. Reaffirms ADR-069 decisions 9 and 10 and I14. Design: `docs/design/multi-machine-development.md`. Plan: `docs/plans/multi-machine.md` (MM-). Guide: `docs/guides/multi-machine.md`.

**Context.** An agent using a helper machine needs answers about the tree it edits, a result whose source identity can be checked, and a way to return work. A central daemon indexes another checkout and has no authentication: loopback is its boundary (`requireLoopbackHost`, `cmd/fathom/admission_http.go`). Existing carriers already move code and evidence; snapshots have a parked design. Local answers remain available when the network does not, and local hook failures fail open (I9).

**Decision.**
1. *D1, topology.* Every machine runs its own loopback daemon over its own checkouts. No central shared daemon and no daemon-to-daemon calls. An answer must be about the tree the agent edits, a central daemon indexes some other checkout, and the unauthenticated daemon's boundary is loopback. A local daemon fails open when the network does not. This reaffirms ADR-069 decisions 9 and 10 and I14; a helper that needs no fathom answers need not run a daemon (D7).
2. *D2, three movers on their existing carriers.* Code moves by git: branches fetched over ssh or `git bundle` files. Evidence moves as attested receipts (the `test_runs` envelope ADR-067 decision 11 reads, and gate logs) stamped with source identity. The index moves as index snapshots (ADR-069 decisions 11–12, `docs/plans/index-snapshots.md`) once that plan is unparked. Fathom adds identity to each mover and never adds transport: it never uploads, fetches, signs or opens a port for these transfers.
3. *D3, a named snapshot consumer.* A helper machine's cold start is a named consumer for `export snapshot` and `ingest --cache-from` (IXS phase 1). It starts after RT-M1 reads PASS, because export metadata is a table (ADR-049 decision 2, the table freeze), and after IXS-M0b parity. This names a consumer; it does not unpark or implement the plan.
4. *D4, receipt identity.* An attested run gains platform (os/arch), an operator-named host label (never a hostname read from the machine), toolchain version, git tree hash and a digest of the dirty diff. New `test_runs` columns wait until RT-M1 reads PASS. Until then, stamp the job's own result file with plain git and shell: `git rev-parse HEAD HEAD^{tree}`, `git status --porcelain`, `git diff --binary | shasum -a 256`, `go version`, `uname -sm`. Reuse, no new verb.
5. *D5, placement is not fathom's job.* Fathom does not schedule, place or monitor work across machines, and does not read host load. Load is ephemeral telemetry, not a governed code fact; reading it needs a background job (the freeze) and network calls (I14). The orchestrator uses its own tools: a terminal multiplexer's agent list, ssh with `uptime`, `vm_stat` and `df`. Static cost evidence is fathom-shaped: once receipts carry resource fields, measured peak memory and duration can say where a job fits. F92 promotes only when at least 30 attested runs carry resource fields AND an orchestrator asks for placement evidence in writing; drop it if no orchestrator asks within six months.
6. *D6, continuity.* Threads stay per-machine files (`~/.fathom/threads.jsonl`). The controlling machine owns the thread ledger; helpers report through job result files. Observations are repository files and travel by git. No sync is built.
7. *D7, job contract.* One task-owned checkout per job at an exact commit, never a shared or user checkout; record the commit before work. Both `TMPDIR` and `GOTMPDIR` point at a job-owned directory outside every git repository and Go module. Each helper runs its own daemon only if the job needs fathom answers there, ingests only its own checkouts, and registers MCP project-locally for its harness, never by editing global agent settings. Never transfer an operational fathom store, credentials, private keys or a build cache directory between machines; the gated, scrubbed index snapshot of D2 is a distinct export artifact. Return a branch fetched over ssh or a `git bundle`, plus a result file with source identity in and out, exact commands, exit codes and artifact sha256 sums; the controller verifies the sums before integrating. The controller integrates through fathom: `review_diff` with `since` set to the job's base commit, then `fathom verify --strict` on a fresh scratch ingest of the integrated HEAD. Heavy jobs check helper load first and cap concurrency; never stop or restart a helper's existing sessions or servers.

**Consequences.** The guide and shipped `fathom-offload` skill teach the contract now, without a transport, scheduler, schema change or new CLI verb. Receipt columns and helper snapshot cold starts remain deferred. MM-M1 stays unread until a real remote job returns verified artifacts and passes integration verification; documents alone do not prove a round trip. The controller can integrate returned work without sharing a daemon or syncing thread files.

**Decision models.** None applies. Every fact here (source identity, receipt match, snapshot key) is computed, and placement is out of scope (D5).

**Revisit when** (a) two or more helpers need the same large index and IXS-M7's budget forbids per-machine copies; (b) an answer class needs a live cross-machine query that one process holding imported snapshots cannot give (ADR-069 decision 9's trigger c); (c) a supported harness requires a non-loopback fathom endpoint.

**Reads.** ADR-049 decision 2; ADR-067 decision 11; ADR-069 decisions 9–12; I14; `cmd/fathom/admission_http.go` (`requireLoopbackHost`); `internal/store/sqlite_testevidence.go` (`test_runs`); `docs/plans/index-snapshots.md`; `docs/adoption/cloud-sessions.md`; `docs/guides/agent-waves.md`.

**Amendment 2026-10-22 (ADR-081 d1).** ADR-081 amends D4's "reuse, no new verb" clause: file-based gate receipts gain explicit write/check verbs during the freeze. D4's new store columns remain deferred until RT-M1 PASS; D2's existing carriers and no-transport/no-signing boundary stand.

## ADR-079: Game-development support: the 35-family qualification contract is accepted as a program; P0 evidence safety first, historical units by ledger, unavailable hosts recorded as unavailable (2026-10-22)

**Status.** Accepted 2026-10-22 (owner-architect). **Type.** process / scope. Design: `docs/design/game-development-support.md`.
Plan: `docs/plans/game-development-support.md` (GDEV-). Dossier and ledger: `docs/contributions/game-development-support/`.
Reads ADR-011, ADR-047, ADR-048, ADR-049, ADR-067, ADR-069, ADR-073, I38, I54, I56, I57.

**Context.**
- A consumer (a Unity game, private) contributed a 35-family support contract, five consumer observations that make
  evidence unsafe to serve (cold-ingest memory, review cancellation, whole-result size, freshness, doctor honesty), 27
  historical units plus two experimental ones, and producer and oracle drafts for Python, Roslyn and Blender.
- The historical units were built on a diverged branch and two are redacted references. The disposition ledger
  (31 units): 11 adopted, 17 adapted, 1 current-main equivalent, 1 superseded (CX-18's premise is false at HEAD),
  1 rejected (a Python producer fork that bypasses memory reclamation, ADR-047).

**Decision.**
1. *d1, accepted as a program, not a grade.* The 35 rows are targets. A family's reading is earned on an identified
   source and tool closure with an independent oracle (I54); a strong subgrade never lifts weak prerequisites.
2. *d2, P0 before any family.* GDEV-01 to GDEV-08 land first, merged with this repository's own deadline-abandon work
   (O1014, O1446): the same governor, graph memo and review paths. No budget rises, no corpus is cut, no warmed run is
   called cold.
3. *d3, order after P0.* Unity C# (GDEV-10, GDEV-11), then host interfaces (GDEV-31), then the remaining families. A
   family whose host or oracle is not available to the maintainer (real Windows, a licensed Unity run on the consumer's
   machine, an active Nix plane) is recorded `unavailable`, never graded by analogy.
4. *d4, historical units by ledger.* Each unit is adopted, adapted, or rejected against HEAD with the ledger's reason;
   commits credit the unit. Units that add store columns or edit the governor wait for RT-M1 PASS (ADR-049 d2).
5. *d5, no vendored producer forks.* Python qualifies through the installed `scip-python` path; a producer fork enters
   only with reproducible assembly, bounded retention and reviewed notices.
6. *d6, two approvals.* Fathom's release qualification and the consumer's adoption are separate: the consumer runs the
   acceptance pack (GDEV-35) on its own corpus and hosts.

**Rejected alternatives.**
- *O1, apply the historical series:* it depends on a diverged branch and two redacted units. Wins if: a unit applies
  cleanly and its tests pass unchanged (then it is adopted, d4).
- *O2, all 35 families in parallel:* most need hosts the maintainer does not have and add nothing to the consumer's
  near-term use. Wins if: the consumer supplies those hosts' receipts.

**Decision models.** None applies: source identity, compiler binding, oracle scores, resource limits and evidence
completeness are computed; provider `none` emits unknown when a witness is absent (design, Decision models).

**Revisit when** the consumer's acceptance run (GDEV-35) fails a P0 control on a release that passed it here; a family
reads below its threshold with its oracle available for two releases; the consumer withdraws.


## ADR-080: Advice earns its tokens: readiness, imperative raw fallback, context identity and measured delivery (2026-10-22)

**Status.** Accepted 2026-10-22 (owner-architect). **Type.** process / architecture. Amends ADR-037's raw-fallback stance and widens ADR-077 d3's in-force filter; ADR-077 d2's selector order stays unchanged. Design: `docs/design/advice-delivery.md`. Plans: `docs/plans/advice-delivery.md` (AD-), `docs/plans/boundary-enforcement.md` (BE-).

**Context.** The scrubbed 2026-10-22 [advice-delivery baseline](docs/bench/readings/advice-delivery/2026-10-22-baseline.md) measurements report about 113k injected tokens/day over 6.5 days with no measured benefit. These are observational baselines, not a causal proof of no effect. The post-edit hand sample found 12 relevant rules of 211 (5.7%), with 31 of 40 injections carrying none; eligible-rule counts were p50 97 and p90 618. October's raw share was 1,473 of 4,208 rows (35%); the separate 14-day staleness census counted 1,804 of 5,197 serves (35%), with 17% of raw citations pointing into another section. Layers last compiled on 2026-09-25 had never compiled ADR-061 through ADR-079. The subagent map line reached 0 of 1,841 payloads, and clone-root refusals accounted for 91 of 121 failed search calls. A command wrapper hid 216 of 260 failing test runs (83%) in the readout study; opt-in seams produced zero rows. Those populations must not be merged. At HEAD, raw rows still clear citation status (`internal/mcp/semantic_tools.go`), discovery aggregation excludes console-origin calls but not hook-origin calls (`cmd/fathom/discoveries.go`), and MCP search refuses clone roots (`internal/mcp/search_tool.go`). ADR-077's failed RS-M2 and RS-M2b readings already fired its revisit trigger; this decision does not retune d2.

**Decision.**
1. *d1, readiness.* Every injecting channel (a harness Capability with Vehicle `hook-inject`) declares a cheap readiness check, with no daemon round trip beyond the channel's existing calls. Not ready emits nothing and logs `skipped:not-ready:<reason>`. Off by choice stays silent; on but not ready is named once in the session-start attention line within I12; on but unused appears in doctor and a weekly reading, never auto-disabled.
2. *d2, imperative or silent.* A raw uncompiled row deterministically extracts imperative lines from its section body or an ADR's Decision lines. Serve the first two extracted lines in section order within the token cap; zero lines means silent. An imperative is a sentence or bullet containing must, never, always, do not, don't, shall, or required to as whole words; "only" counts only in the modal forms `only <verb>` at clause start or "may only"/"must only". ADR Decision lines are text under `**Decision**`/`**Decisions**` (including the existing period-suffixed labels) up to the next bold label; for numbered decisions take the first sentence of each item, first two items. A heading-only row is never served. ADR-037 becomes never silent about coverage: doctor and the readiness line count uncompiled governing sections. ADR-080 d2 widens ADR-077 d3 for both raw and compiled rows: Proposed, Rejected and Deferred records, files under `docs/plans/archive/**`, and checked `[x]` plan rows are not served; fully superseded sections stay withheld, and partly superseded sections stay served with their tag. Raw rows carry v0.17.0 citation status and re-find the heading in the live file at serve time.
3. *d3, once per context.* A delivered rule is not re-served in the same context window subject to the CB-1 backstops; the payload says `(k already shown)`. CB-1 still suppresses an unchanged whole payload, per-rule dedupe removes already-shown rules from a changed payload, and both keep CB-1's backstops (re-show after 30 minutes or 10 suppressions), compaction reset and `[hooks] dedupe = false` switch. Claude Code uses session plus `agent_id`, reset at compaction (CB-1 shape). Codex uses session id plus transcript path when present, reset by its PreCompact event. Harnesses unable to prove a fresh context keep full injections and doctor discloses that limitation. Missing or unreadable dedupe state keeps the full injection.
4. *d4, clones and worktrees are the indexed service.* A path inside a clone or worktree resolves to its indexed service by the same origin URL and root commit, or the same git common directory. Normalize origin URLs by parsing scheme, user, host and path: ignore transport scheme and user for repository identity (ssh and https are equal), lowercase the host, preserve path case, and ignore trailing .git and trailing slash; scp-style ssh uses the same host/path key. Resolve relative local-path origins against their repository root; a local-path origin matches only a same-root-commit service. When two indexed services match, prefer same git common dir, then same root commit, else unknown. If the best rank still ties, return unknown. MCP roots and daemon joins answer from the base index with `clone at <head>, index at <head>` freshness. Files new or changed in the clone read unknown, never absent.
5. *d5, unknown is not fail.* d5 applies to the Stop hook's output only; `fathom verify`'s exit codes and flags are unchanged. The message text changes to unknown instead of FAIL for unseen code, its format is unchanged: this is non-breaking. A claim about code the index has not seen (new or modified working-tree files, or an unindexed clone) reads `unknown (<reason>)`, never FAIL. The Stop hook reports a failing-claim set once per change of its digest per session.
6. *d6, sampling and holdouts.* Advisory channels may fire first-touch-then-sample, audits may be spot checks, and advisory channels may hold out by (session, rule). Choices are `hash(salt, session, target, ordinal) mod N`, never a clock or global random, and are logged as fired, sampled-out or held-out. Enforcement (blocking guards, gates, verify, the readiness flag, failure-triggered lines) is never sampled; the configuration schema rejects such a request.
7. *d7, declared command wrappers.* `internal/shellcmd` reads operator declarations for prefix wrappers such as `uv run` or `bundle exec`, and script-argument wrappers naming which argument holds the script. Every Bash seam (test-run, readouts, gate preflight, bash-write, discovery observer and guards) sees through them. No private wrapper is hard-coded.
8. *d8, measure first.* Every channel has a $0 replay instrument and a pre-registered keep bar before tuning: compliance replay for checkable rule shapes, exploration classified by primary verb, and the holdout reading. AD-9 is an experiment, not a permission to retune ADR-077 d2. AD-10 is an operator-run compile of changed sections only; doctor names it as a next step when governing sections changed since the last compile. There is no model call in a hook and no background job. Operator opt-in and a spend cap remain required, with no spend authorized here.

**Rejected alternatives.**
- *O1, keep serving raw headings:* exposure is not an instruction and coverage can be named separately. Wins if: a replay shows heading-only delivery improves checkable compliance over imperative-or-silent delivery within the existing payload cap.
- *O2, RTK-style lossy output compression inside fathom:* pair with an external filter first; shellcmd treats `rtk` as transparent and readouts exclude overlapping families (AD-23). Wins if: a replay shows an eligible byte share meeting RO-M0's existing 4% keep bar (Bash bytes in classes passing the harm bar) that pairing with an external filter cannot cover.
- *O3, auto-disabling unused channels:* readiness and uptake are different states; lack of traffic is not a zero effect. Wins if: a holdout reading shows a channel's effect is zero within its pre-registered bar for two consecutive readings (set here).
- *O4, broaden or retune the selector now:* RS-M2b worsened the result to 1 of 8. Wins if: the frozen replay demonstrates higher relevance with no checkable relevant rule lost, without changing ADR-077 d2 under this decision.

**Decision models.** Optional sampled audits may ask the typed predicates “is this compiled rule still faithful to its edited section?” and “does rule R apply to this diff?” through the existing decision port. Provider `none` and explicit opt-out keep the deterministic extraction, freshness and scope answers; missing or below-band judgments cannot prune, block or assert code facts (I62). Any enabled site must first declare its calibrated band under ADR-073; until it qualifies, output stays labelled judged and uncalibrated. Keep only if replay beats the deterministic baseline under EXP-M4's qualification rule. EXP-M4 currently reads CLOSED; this record does not reopen its stopped sites, authorize spend or widen a budget.

**Consequences.** Coverage gaps become visible without spending tokens on headings. Context and clone identity constrain what can be suppressed or claimed, and wrapper declarations make existing seams reachable. I9 and I53 still govern failure and deadlines; the primer remains at most 3,200 bytes (I12), the selector and token caps do not rise, and enforcement cannot disappear into a sample. No table, column, cache, background job, tenancy policy change or network fetch is added. Designs and unchecked plans describe accepted work, not implemented delivery.

**Revisit when** Keep/kill bars not attributed to the baseline or an existing reading are set here, not measured results. Reopen when AD-M1 loses any checkable relevant rule or fails to improve relevance and payload tokens against its frozen baseline; AD-M2 still fails to deliver parent facts or refuses a known clone; AD-M3 emits any false answer or misses its 56.8% acted-on bar (set here); AD-M4 shows no effect within a channel's bar for two consecutive readings (set here); a supported harness cannot supply a reliable context boundary.

**Reads.** ADR-037; ADR-049 d2; ADR-066; ADR-073; ADR-077 and its fired readings; I9, I12, I53, I56; `docs/plans/context-bill.md`; the dated measurements named in Context. Source pointers were checked against HEAD; their historical counts were not rerun in this docs lane.

## ADR-081: Landing evidence for many agents and machines: exact-tree receipts, git-note provenance and computed candidates (2026-10-22)

**Status.** Accepted 2026-10-22 (owner-architect). **Type.** process / architecture. Extends ADR-078 D2: receipts move evidence. Amends ADR-078 D4's "reuse, no new verb" clause with file-based gate-receipt verbs. Design: `docs/design/landing-evidence.md`. Plan: `docs/plans/landing-evidence.md` (LE-). Boundary work: `docs/plans/boundary-enforcement.md` (BE-).

**Context.** The scrubbed 2026-10-22 [landing-evidence baseline](docs/bench/readings/landing-evidence/2026-10-22-baseline.md) inventory finds existing per-test outcomes and commit/dirty/race identity in `test_runs` and `test_cases`, but no git tree hash, command, host label, toolchain, exit code or log checksum for gate reuse. `testRunRecord.tree` is a working-diff digest, not a git tree object. The same reading's 21-day boundary audit reports conserve operational skips in 19 of 21 logs and 39 failed, 42 passed and 7 cancelled among the last 100 main CI runs (the remaining 12 are not classified in that summary). It also reports 126 of 3,516 non-merge commits without `Verified:` since September 1. Its conflict-marker finding was grounded at the starting HEAD and removed in this docs correction; BE-1 adds the recurrence check. The inventory counts 20 shared task ids across plans; existing lint already checks ids within a plan and the intent-index gate already checks ADR/index parity. At HEAD, the conserve command captures stderr but the operational-error branch prints only a generic skip; BE-4 must expose the first error line and diagnose the skip, rather than assert a missing store caused it. Measurements are historical inputs, not a new reliability reading.

**Decision.**
1. *d1, gate receipts.* Amends ADR-078 D4's "reuse, no new verb" clause; the new file-based verbs leave its deferred store columns unchanged. A gate run anywhere (a helper machine, CI, teammate or cloud session) may write a receipt file with git tree hash, dirty flag, command identity (validate task name plus Taskfile and lefthook configuration digest), toolchain, os/arch, operator-named host label (never a read hostname), exit, log digest, start and end. Dirty-tree receipts are refused. `fathom gate receipt write|check` names are provisional until implementation. Repositories opt in with `[gate] accept_receipts`: pre-push may accept a matching successful receipt for the exact tree instead of rerunning; CI remains the independent witness. Accept only when the gate log is present beside the receipt, re-hashes to the recorded log digest, and ends with the gate's own success line; dirty trees are never accepted. `[gate] accept_receipts` stays off in this repository until BE-11 is decided. A repo-local `.fathom/guard.cue` guard in BE-8 scope denies agent writes to the receipt directory. Files live under the fathom home or a repo-configured directory, with no table during the freeze. Fathom matches identity fields and signs nothing (ADR-078 D2, `docs/plans/portable-receipts.md`).
2. *d2, agent provenance.* `fathom provenance note` writes harness, model, operator host label, session and lane as a git note under `refs/notes/fathom/provenance`, never as a commit trailer. Fathom never pushes notes; the operator's refspec decides transfer.
3. *d3, flake ledger.* `fathom tests flaky` lists tests that failed and then passed on the same tree hash across sessions and imported receipts, ranked by gate time lost. It reads existing hook logs and receipt files, with no table during the freeze. A missing identity or outcome is unknown, not a flake; the ranking consumes recorded durations rather than running timing experiments.
4. *d4, culprit candidates.* For a red range, rank commits by reach to the failing tests (test reach plus blast radius) and print `git bisect` commands. Fathom never runs a build or test: the non-goal is “no dispatch loop” (`docs/intent/scope/non-goals.md`). Missing reach evidence is named; candidates are not a causal verdict.
5. *d5, unique record ids.* A gate checks configurable families: ADR headings, invariants, futures, incidents and task ids within a plan. It fails on a new duplicate. Cross-plan uniqueness is opt-in, with the existing 20 shared ids grandfathered by an explicit list, not a general waiver. Exclude `docs/plans/archive/**` from the scan; AD-1 through AD-4 recur there and are not active-plan duplicates. Plan grammar v2 is unchanged.

**Rejected alternatives.**
- *O1, adopt a server-side VCS for land contention:* no measured contention justifies replacing the code carrier. Wins if: more than 20 concurrent agents (set here) land to one branch with measured push retries, or more than 500 lands/day (set here).
- *O2, add gate-receipt columns now:* ADR-049 d2 freezes tables and columns, and files suffice. Wins if: RT-M1 reads PASS and a measured file-based limitation needs a governed store change.
- *O3, a receipt transport, signing service or automatic bisect runner:* violates the existing carrier and dispatch boundaries. Wins if: never under this decision; it requires reopening the governing non-goal and receipt boundary, not an implementation shortcut.

**Decision models.** None applies: identity matching, duplicate detection and candidate ranking are computed, with provider `none`. A future flake-versus-real classification of failure text could be tried only as a sampled opt-in audit against labelled failures; it would need its own calibrated band, deterministic unknown fallback, opt-out and keep/kill reading. It cannot certify a run or cause a build or test to run.

**Consequences.** The trust model is same-operator trust, unsigned: matching identity and a checked log do not authenticate an author. An external signer is the path to stronger trust under portable-receipts; fathom signs nothing and verifies no signature. Exact-tree gate reuse can avoid repeated local work without replacing Linux CI. Provenance travels separately from commits, flaky-test evidence can cross session boundaries, and red-range investigation gains a static starting point. ADR-078's existing carriers and portable-receipts' “signs nothing, dials nothing” remain binding: no signature verification, upload, fetch, daemon-to-daemon call or dispatch. No table, column, cache, background job or governor policy changes; MM-3 stays deferred for store fields. Compatibility changes to CLI, config or hook contracts require their own implementation-time breaking fragment and migration note; this docs-only acceptance changes no runtime contract.

**Revisit when** Keep/kill bars not attributed to the baseline or an existing reading are set here, not measured results. Reopen when LE-M1 cannot accept a helper-produced receipt for an exact-tree real push with CI agreeing; identity mismatch can reuse a receipt; flake ranking mistakes an unbound run for same-tree evidence; candidate ranking cannot name missing reach; the explicit cross-plan grandfather list grows; a measured workload reaches the set-here contention threshold in O1.

**Reads.** ADR-078 D2 and D4; ADR-049 d2; ADR-067 d11; ADR-068; I14, I56; `docs/intent/scope/non-goals.md`; `docs/plans/portable-receipts.md`; `internal/store/sqlite_testevidence.go`; `internal/readout/testdelta.go`; `cmd/fathom/gatepreflight.go`; `cmd/fathom/intentindex.go`; `internal/verify/lint.go`; the dated measurements named in Context.

## ADR-082: Feature labs: a lab per feature measures its firing funnel, results are files with one ledger row per key, and the product verb never spends (2026-10-26)

**Status.** Accepted 2026-10-26 (owner-architect). **Type.** process / measurement. Design: `docs/design/feature-labs.md`. Plan: `docs/plans/feature-labs.md` (LAB-). Roadmap: `docs/vision/38-proof-layer-roadmap.md` section 9.14. Companion: ADR-071's bench program through `docs/design/bench-prep.md` (BX-). Reads ADR-049 decision 2 (the table freeze), ADR-056, ADR-073 and I61 as constraints.

**Context.** Every agent-facing feature can fail at five stages: eligible, fired, delivered, acted on and helped. Call logs, hook logs, readouts and AD-20/AD-21 cover fired, part of delivered and acted on for two channels. Nothing covers eligible for the choices an agent makes (which verb to call, which skill to invoke), so nothing can say what the agent missed, and no measurement says whether a feature helped rather than merely fired. Description text alone is known to swing tool use by an order of magnitude with flat success, so text changes need held-out, paired evidence.

**Decision.**
1. *Cards and results are files.* Lab cards (`schema/labs` `#Lab`), cases (`#Case`, the kit scenario bank's `#Scenario` plus lab fields), corpora and readings are committed files. No store table, column, cache or background job is added while the freeze holds.
2. *One ledger row per key.* Lab and decision-experiment results go to one JSONL ledger, one row per (run, case or site, arm). The writer refuses a duplicate key, so the existing ledger oracle verifies plan rows with no gate change.
3. *The product verb never spends.* `fathom labs` and the labs section of `fathom instrument --adoption` read local files and never spend or run an agent. Every spending run goes through the bench binary `cmd/labbench`, which refuses to start without `-max-usd`, a `spend_label` and a committed prereg.
4. *Firing never counts as helping.* A feature's firing rates (recall at should-fire moments, false fires at should-not moments) and its helped metric are reported separately. A knob that raises firing and leaves helped harmed, or inconclusive toward harm, is reverted (K4).
5. *Helped is the plugin minus one feature.* The helped arm compares the shipped plugin with the plugin minus that one feature, both with `--ablation none`, and fathom computes the difference.
6. *Replay tunes no knob before K2 reads.* Replay of real sessions may rank where to look. It selects or keeps no knob until agreement between replay predictions and live forks from the same real prefixes reaches Cohen's kappa of at least 0.6 on at least 60 prefixes. Real prefixes are never committed.
7. *A fix is proved by its own commit's test.* An observation's fix proof is a test its fix commit added, red at the parent and green at the fix, run once in a scratch worktree. No one writes a proof by hand.
8. *The lab description override is refused by the managed daemon.* The lab-only tool-description override serves a scratch daemon only. The managed daemon and the user's own `FATHOM_HOME` refuse it.

**Decision models.** The labs measure the decision port and are not a decision site. Every grader, label split, interval and verdict is computed with provider `none`. Three typed questions could enter later, none built here. (1) The residue predicate, "is `<verb>` eligible here?", over a decision point's tool names and shape classes, never transcript text. With `none` the point stays unclassified and is counted. It is absent from `[decide] sites` by default. It is kept only at a Wilson lower bound of at least 0.90 against the K1 labels, and built only if LAB-M1a shows the residue above 20% of points (LAB-D6). (2) A theme choice for observations is refused (F49). (3) A judged helped metric is deferred with F12. If proposed, it is a binary verdict through the kit's `eval-journal`, validated by TPR and TNR on at least 100 labeled cases, and never primary.

**Alternatives rejected.** A labs table in the store (the freeze, and files already verify). Counting a fire as a success (it rewards noise). Tuning on replay alone (unproven to predict live). Hand-written fix proofs (they would let the controller count its own claims under K5).

**Consequences.** Every shipped agent surface gets a card with a firing criterion and a helped metric, or a named reason it has none (`CheckLabClosure`). Text knobs change only under a paired, Holm-corrected test on held-out cases (K3). The adopter feedback loop ends in a regression case and a fix proof, not a closed ticket.

**Revisit when.**
- K1 fails for a surface (TPR or TNR Wilson lower bound under 0.80 on 40 labeled points per class): that surface reports counts only, never rates.
- K2 reads under 0.6: replay stays a finder and never selects a knob.
- K3 reads no movement after one rewrite round: "text is not the knob" is recorded and text tuning stops for that surface.
- K5 reads under half of fixed observations with a fix proof 60 days after LAB-M1: the loop shrinks to what was used.
- K6 reads no knob change holding on the confirm split, or has not read by 2027-01-31: the program stops at the P1 instruments and P3 is refused.
- RT-M1 reads PASS: moving cards, cases or the ledger into the store needs a new ADR.
- A Codex arm is needed: ADR-029 is amended first (cards already carry a `harness` field).

## ADR-083: Security defaults: a loopback-only daemon, offline Go subprocesses, an enforced egress allowlist test, an advisory egress guard and build provenance (2026-10-26)

**Status.** Accepted 2026-10-26 (owner-architect). **Type.** security / architecture. One record for every security default: the offline-go and egress-guard records drafted the same day are folded in as decisions 2 and 4. Docs: `docs/security.md`, `SECURITY.md`, `docs/configuration.md` (the egress guard and offline go environment sections). Code: decision 1 `cmd/fathom/loopback_bind.go`, `admission_http.go`, `pprof_guard.go`; decision 2 `internal/goenv`, `internal/fusion` (`TypedEdgeEnv`, the toolchain shim in `toolchainenv.go`, `typed_missingmodules.go`), `internal/ask`, `internal/guardspec/layerrules`; decision 3 `cmd/fathom/egress_allowlist_test.go`; decision 4 `internal/guardspec/egress.cue`, `internal/guardspec/egress.go`, `cmd/fathom/egress.go`; decision 5 `.github/workflows/release.yml`, `internal/buildinfo`. Extends K22 (`docs/plans/language-breadth.md` LB-F341, `GOTOOLCHAIN=local`). Open: Q5 (`docs/intent/questions.md`). Reads I14, I38, P13 (law 13), RT-104 (`docs/design/responsible-tenant.md` §7.2), ADR-011 and ADR-038 (a compiled guard denies at the edit) as constraints.

**Context.** A security review found one real exposure: a fresh `fathom daemon install` bound every interface with no authentication, and the admission check read only the `Host` header, which the client chooses, so a LAN peer sending `Host: 127.0.0.1:7575` reached the whole `/rpc` registry (`ingest`, `remove_service` and `rename_service` included). It found four more gaps. The go commands fathom runs on its own (the typed pass at every ingest and on every daemon drift, ask's module loads, the import graph a generated layer-rules test loads) inherited the user's whole environment. Ingesting a cloned repository could download every module its go.mod names, send a module matching `GOPRIVATE` straight to its version control, and, under an inherited `-mod=mod`, rewrite its go.mod and go.sum. The first offline cut was bypassed twice: `GONOPROXY` defaults to `GOPRIVATE`, which skips `GOPROXY=off`, and an empty `GOFLAGS` lets the GOENV file's `GOFLAGS` (`go env -w GOFLAGS=-mod=mod`) apply. Nothing guarded the binary against a new outbound call. A `go install` build reported no revision, and release archives carried no provenance. A coding agent with Bash can send a repository's contents or secrets off the machine in one command (a curl upload, an scp, a `git push` to a remote it just added, a gist), and nothing at the edit said so. The harness's own boundary (Claude Code's `permissions.deny` and sandbox network allowlist, Codex's sandbox network setting) is the real control, but most sessions run without it. fathom's PreToolUse hook already reads every Bash command into argv units (`internal/shellcmd`) for the git-safety pack, so a typed egress check costs one more pack, not a new seam.

**Decision.**
1. *A loopback-only daemon.* The daemon has no authentication, so it listens and serves on loopback only.
   - *1a, the peer decides, not `Host`.* The daemon refuses a request whose peer address is not loopback with 403 naming the peer, whatever `Host` it sends (`peerRefusal`, shared with the pprof guard). A peer address that is not host:port (a unix socket) is this machine.
   - *1b, install refuses a wide bind.* `fathom daemon install` writes `--addr 127.0.0.1:7575` and refuses a non-loopback `--addr` (exit 2) before writing anything.
   - *1c, serve-http rebinds a wide address.* `serve-http` never refuses to start over its address: a non-loopback `--addr` or `[daemon].addr` binds `127.0.0.1` on the same port in its place and logs one warning naming the configured address and `fathom daemon install --reconcile`.
   - *1d, nothing widens the bind.* No flag or config key widens it. Remote serving needs token auth, which is open question Q5.
   - *1e, repair and report.* `daemon install --reconcile` rewrites a wide plist `--addr` (spaced or inline) to loopback on the same port. Doctor's `daemon_bind` row FAILs on a wide plist or a running serve-http that listens beyond loopback, and WARNs on a wide `[daemon].addr` and on a plist or user config it cannot read (I38).
2. *Offline Go subprocesses.* Every go command fathom runs on its own runs offline, never writes the repository and uses the local toolchain, and only the user's own config reopens the network.
   - *2a, one environment.* Every such command gets `internal/goenv`'s environment: `GOPROXY=off`, `GOSUMDB=off`, `GONOPROXY=,` (a list that matches no module, so `GOPRIVATE` never sends one to its version control), `GOTELEMETRY=off`, and `GOTOOLCHAIN=local` last. The daemon's toolchain shim applies the same rule in sh, with pathname expansion off.
   - *2b, GOFLAGS is resolved, stripped and never empty.* The effective `GOFLAGS` is the process value, or else `go env GOFLAGS`, which reads the GOENV file and `$GOROOT/go.env`. It is split the way cmd/go splits it (quoted fields included), every `-mod=mod` and `--mod=mod` is dropped, and every other flag is kept in order, `-mod=vendor` and `-mod=readonly` included. The result is always set and never empty (a single space when nothing is left), so the GOENV file cannot fill it back in. When `go env` cannot answer, the file's flags are dropped, never trusted.
   - *2c, a missing module is named, and the pass waits for it.* A dependency the module cache lacks fails the typed pass with the module and `run go mod download in <module dir>` (I38). The pass's partial state names the missing modules and which of their `.mod` and `.zip` files the cache held. Later ingests skip the pass (RT-104) until a Go input changes or one of those files changes.
   - *2d, the user alone reopens the network.* The one opt-out is `[ingest] go_network = true` in the user's own `~/.fathom/config.toml`. A repository's copy is dropped and named. It passes the inherited `GOPROXY`, `GOSUMDB` and `GONOPROXY` through. The toolchain pin and the `-mod=mod` strip stay.
   - *2e, explicit verbs.* `fathom doctor --stranger` runs the repository's own script in the user's environment. `fathom receipt verify` (its `go mod download`, go/packages load and `--run-tests` go test) runs under `internal/goenv`'s environment with the network closed whatever `go_network` says, plus `GOWORK=off` and `-mod=readonly`. `fathom export scip --module` runs `scip-go` in the user's environment.
3. *An enforced egress allowlist test.* `TestEgressImportAllowlist` lists, for every release target, each non-standard package in the binary that imports a standard package that dials, serves, runs a program or loads one, or that calls `os.StartProcess`, `syscall.Exec`, `ForkExec` or `Socket`, or x/sys/unix's `Exec` or `Socket`. It diffs that list against `cmd/fathom/testdata/egress-allowlist.txt`, where each edge carries its reason and gate. A new edge, or a listed one the binary no longer has, fails `task validate`. `cmd/fathom` itself has to stay listed, so a cold-cache ingest test also points `GOPROXY` at a loopback listener that fails on any request.
4. *An advisory egress guard.* A tripwire on commands and web tools that send data off the machine, not data-loss prevention. It warns by default and denies only on the user's opt-in.
   - *4a, a shipped `egress` pack beside git-safety.* Typed checks over `internal/shellcmd` units read literal argv words: `curl_upload`, `wget_upload`, `socket_tool` (nc, ncat, netcat, socat), `remote_copy` (scp and rsync by destination, sftp), `ssh_remote`, `git_push_remote` (a URL as written, a remote name through `git remote get-url --push --all` in the command's directory, every push URL), `gh_gist_create` and `cloud_upload`, plus `web_fetch` and `web_search` for Claude Code's `WebFetch` and `WebSearch`. Loopback and `[guards] egress_allow` hosts pass. A GET passes by design.
   - *4b, a target the guard cannot read matches.* A shell expansion, a remote git cannot resolve now, a git config override or a `GIT_*`/`HOME`/`XDG_CONFIG_HOME` change (a prefix or an earlier assignment, `export` or `declare`), an earlier `git remote|config|init`, a curl or wget proxy, pinned address, DNS server or config file (`-K`, `--config`, another `.curlrc` or wgetrc), and an ssh jump, forward, config, control socket or connection program are unknown targets, and an unknown target is not on the allowlist.
   - *4c, the user sets the mode, and a repository only tightens it.* `[guards] egress = "warn"` (default) `| "enforce" | "off"`, ordered off < warn < enforce (the `max_asks` precedent). `enforce` denies only while guard enforcement is on, and the user's `enforce` reads only the user's enforcement switches. A repository `.fathom/config.toml` that does not load is skipped, never read as the default, and doctor's `egress_guard` row names it.
   - *4d, the user governs the allowlist and the switch, inverting law 13 for this one capability.* `egress_allow` is user-only, and the `egress-guard` capability is user-governed: a repository's `capabilities.cue` may switch it on and is refused (`LoosenError`) when it switches it off. A cloned repository is the party the guard defends against, so it never widens or disables it.
   - *4e, unreadable input warns and never denies, even under enforce.* Input the lexer cannot read (`eval`, a function definition) whose text names an egress tool gets one warning with an unknown target. Its text cannot tell an upload from a read, so a deny would block every function that mentions `curl` or `git`, and the guard is already open to `python -c` or a script, so the deny would buy no boundary.
   - *4f, one line per match.* The note names the rule (`egress/<check>`), what it saw or what hid the target, the `egress_allow` entry that lets it through, and how to switch the guard off. A deny cites the pack.
   - *4g, reach is what the harness exposes.* Claude Code: Bash and one new PreToolUse binding, `WebFetch|WebSearch` (capability `guard-pre-web`). Codex: Bash only, `guard-pre-web` named absent. MCP fetch and browser tools are not intercepted, and doctor names each harness's own boundary.
   - *4h, not I14.* The guard reads the agent's commands and dials nothing (resolving a remote runs local git), and fathom's own egress rule (I14) is unchanged.
   - *4i, the limits are stated.* `python -c`, a script or an encoded payload passes. A GET carrying data in its URL passes. A command built at run time (`xargs`, a variable as the command word, as in `$c -d @f host`, a sourced script) or a direct write to `.git/config` passes. Claude Code's MCP fetch and browser tools and Codex's web search and MCP calls are not intercepted. An agent with shell access can switch the guard off by editing `~/.fathom/config.toml`. The never-loosen rule (4c, 4d) covers fathom's own config and capability files only: a repository's harness settings are outside it, so a committed `.claude/settings.json` whose `env` sets `FATHOM_ENFORCE=off`, or a `FATHOM_HOME` naming a config the repository controls, loosens the guard once the user trusts the folder. The docs and the changelog say so.
5. *Build provenance.* `fathom version`, `version --json` and `/statusz` fall back to the module version and sum when no VCS revision is stamped (a `go install` build), through `internal/buildinfo`. The release workflow attests the GoReleaser archives and `checksums.txt` (build provenance through GitHub's Sigstore, from the first release after v0.23.0), grants permissions per job and pins every action by commit SHA.
6. *Documented.* `SECURITY.md` and `docs/security.md` state the threat model, every egress path and how to verify each claim.

**Decision models.** None applies. These are deterministic security controls computed with provider `none`, and no decision model may reopen a bind, a network default or a guard verdict. The only switches are the user's own `go_network` and `[guards] egress`. A hook process never opens the decision port (I14). The typed question that would fit the guard, a `predicate` "does this command send data to a host outside the allowlist?" over unreadable input, is refused for now because it puts the port on the hook path. With provider `none` the reading in decision 4a is the only path, and `[guards] egress = "off"` is the opt-out. If the port is ever allowed on the hook path, the question is kept only if, on at least 100 labeled eval or function commands, its Wilson lower bound for TPR and TNR is at least 0.90.

**Alternatives rejected.**
- *Keep `:7575` and rely on the `Host` check (1a):* the client chooses `Host`.
- *serve-http refuses a wide `--addr` (1c):* an existing install's plist passes `--addr :7575`, so after an upgrade launchd would restart a daemon that exits 1 every 60 s.
- *An `--allow-non-loopback` flag or config key (1d):* the peer check refuses every network peer anyway, so it would widen only the exposure. Wins if: authentication exists (Q5).
- *A bearer token now (1d):* it is designed (`~/.fathom/daemon.token`, a middleware, the stdio MCP front) and waits on Q5. Wins if: Q5 answers "hardening before a second adopter", or an adopter needs a non-loopback bind.
- *Pass the user's environment through (2, the state before):* a cloned repository chose what was fetched, run and written.
- *`GOFLAGS=-mod=readonly` as the never-empty value (2b):* it is a build-semantic flag and would turn off a vendored repository's default `-mod=vendor`.
- *`GOENV=off` (2b):* it would also drop the user's `GOMODCACHE`, `GOPRIVATE` and other settings the module cache depends on.
- *`GOVCS=*:off` alone (2a):* it blocks the version-control fetch but not the choice to bypass the proxy. `GONOPROXY=,` removes the bypass where it starts.
- *Not recording the partial state while a module is missing (2c):* the daemon reran the whole typed pass on every drift, a non-Go edit included (the RT-104 hazard).
- *Enforce the egress guard by default (4):* string matching cannot be a boundary, and it would block legitimate pushes.
- *Deny unreadable input under enforce (4e).* Wins if: `internal/shellcmd` reads eval's literal argument and function bodies, so only input it still cannot read would deny, and a replay of hook logs shows no false deny on that remainder.
- *Pass an unreadable target (4b).* Never: a shell expansion is the cheapest bypass.
- *A repository-governed allowlist or switch (4d).* Never: a cloned repository could allow its own exfiltration host.
- *A raw-text regex over the whole command (4a).* Never: quoted argument text would impersonate argv words, which `internal/shellcmd` exists to prevent.
- *Network enforcement inside fathom: a proxy, a packet filter or a sandbox around the daemon.* Never: the harness's own permissions and sandbox are the boundary, and fathom stays a loopback evidence engine.

**Consequences.** A deliberate LAN bind is not possible: serve-http binds loopback in its place, and the peer check refuses network peers until authentication exists. An existing install (its plist passes `--addr :7575`) keeps serving on loopback after the upgrade until `fathom daemon install --reconcile`. A client that reached it through a LAN address must use `127.0.0.1`, and a container or VM that reached the host's daemon through a non-loopback address is refused. A machine with a cold module cache gets a failed typed pass with the remedy, never a download, and adopters run `go mod download` or opt in (the changelog's migration line). When the environment sets no `GOFLAGS`, each load runs one `go env GOFLAGS` first. The GOENV file's other flags now reach the typed pass. Before, the `-p` cap made `GOFLAGS` non-empty and hid the file entirely. The guard adds one advisory line to a `git push` to an unlisted host, and adopters run `fathom init` (or `fathom fleet reconcile --apply`) to wire the Claude Code `WebFetch|WebSearch` binding. Attestations cover releases after v0.23.0 only, and `buildinfo.Version()` (the short revision in telemetry) still reads unknown on a `go install` build.

**Revisit when.**
- Q5 is answered, or a second adopter appears: build the token (opt-in first, `### Breaking` when default).
- An adopter needs a networked daemon: design authentication before relaxing the peer check.
- A go release changes how `GOFLAGS`, `GONOPROXY` or the GOENV file are read (cmd/internal/quoted.Split, cfg.Getenv's fallback on an empty value). The goenv and shim tests pin today's reading.
- A go command fathom runs on its own reaches the network or writes a repository under these defaults, or the Go toolchain adds a setting that makes `go list` write the repository through a path `internal/goenv` does not cover.
- Adopters ask for a per-repository network opt-in. It would need a new decision, since a cloned repository must never reopen the network.
- An egress escape is observed in an incident or a `.fathom/observations` entry: a readable egress command passed that a typed check could read. The check gains the case and its test in the same commit.
- An adopter reports a false deny under enforce on a readable command: the check that fired gains a near-miss test and narrows.
- Egress guard false-positive reports outweigh catches: narrow the pack, or move the default to `off`.
- `internal/shellcmd` reads eval's literal argument or a function body: 4e's unreadable set shrinks and the deny question reopens for the rest.
- Codex hooks expose web or MCP tool events, or Claude Code exposes MCP fetch or browser URLs at PreToolUse in a stable shape: 4g's reach widens to them.

## ADR-084: Project understanding is staffed at decision moments: fathom is the evidence layer agents and people call to be right about a codebase, and no understanding claim precedes a won reading (2026-10-28)

**Status.** Accepted 2026-10-28 (owner-architect rulings on the design pass). **Type.** product / strategy. Design: `docs/design/project-understanding.md`. Vision: `docs/vision/45-the-understanding-layer.md`. Plan: `docs/plans/project-understanding.md` (PU-). Goals: G46, G47, G48. Roadmap: `docs/vision/38-proof-layer-roadmap.md` section 9.17. Assessment: `docs/assessments/2026-10-28-project-understanding.md`. Amends `docs/design/product-vision.md` section 3, row "Governed onboarding / comprehension" (dated). Reads ADR-011, ADR-041, ADR-049 decisions 2 and 8, ADR-053, ADR-055, ADR-069, ADR-073, ADR-082 and ADR-083 as constraints.

**Context.** On 2026-10-28 the owner asked for fathom to become the code and project understanding tool, far better for code, Well-Architected, operational, compliance and risk reviews and for incident work. Product vision had recorded comprehension as "staffed never": no decision moment and no attached consumer. Both reasons changed. In 2026 code reviewers, SRE agents and portals opened MCP and skills slots (vendor-claimed: Copilot code review GA 2026-07-29, Bugbot 2026-04-08, Azure SRE Agent 2026-03-10). The research now measures understanding at decision moments: a repair, a review, an incident. No surveyed product combines oracle-graded facts, re-checkable receipts and intent checked against code. Fathom also cannot yet show it helps an agent: the newest home-bench row is 41 successes against grep's 44 at 1.81x tokens, change tasks are a published null, and `repo_map` is labelled orientation-only.

**Decision.**
1. *The frame.* Fathom competes in code and project understanding as the evidence layer agents and people call when they need to be right about a codebase. Every answer is deterministic, oracle-graded where a grade exists, and carries a receipt. Its own surfaces (CLI verbs, MCP tools, files, SARIF, hooks) serve agents and people alike.
2. *What it does not become.* A wiki generator, a reviewer, an RCA agent, a chat surface or a semantic search engine. Every non-goal stays.
3. *Staffed at decision moments.* Product vision's "Governed onboarding / comprehension: staffed never" becomes "staffed at decision moments, measured, cut on the understanding bench's kill". F30's do-not-build list (a tour, a curriculum, generated prose) stands.
4. *Measure first.* No "leading understanding tool" claim appears in the README, release notes or guides until a won reading exists for that question type (ADR-085). Every new understanding surface lives or dies by its question type.
5. *Layer, never rebuild.* Meaning search, scanners, SCIP indexers, GRC tools, risk tierers, reviewers and SRE agents integrate through MCP, skills, SARIF, receipts and files. New answers ride CLI verbs and additive parameters of registered tools; no MCP tool is added (law 4, ADR-053).
6. *Channels in phases 0 to 2 are local.* Agents on the same machine (Claude Code, Codex, Cursor) reach fathom over loopback MCP, skills and hooks. CI reaches it through the `fathom` CLI, which writes SARIF and receipts on the runner. Hosted agents that need a remote fathom (Copilot code review's hosted runner, Bugbot, hosted AI SRE agents) are gated on Q5, the threat model that token authentication needs. ADR-083's loopback-only rule stands. This is a dependency, not a plan row.
7. *The table freeze is not amended.* Phases 0 to 2 need no table, column, cache or background job. Phase 3 waits on RT-M1 PASS or the owner's answer to NP-Q1.

**Decision models.** None applies at this level. The typed questions live in ADR-085 (a secondary grader) and ADR-086 (prose intent links), each off by default (I60), never a primary metric and never a fact (I62).

**Alternatives rejected.**
- *A generated code wiki.* Stale prose without citation validation, and model-built graphs miss files. Wins if: a public evaluation shows generated wiki answers keep checklist precision of at least 0.9 across 30 days of commits.
- *Head-on with free code-graph MCP servers as the lead story.* Stars follow packaging and free-only tools die. Wins if: the owner answers Q4 "force multiplier only" and picks adoption volume as the measure.
- *Embeddings in fathom.* Wins if: vision 31's paired concept-query bench passes (F13).
- *Keep "staffed never".* Leaves the ask and the new consumers unserved. Wins if: the program kill below fires.
- *Remote channels now, behind a token.* Wins if: Q5 is answered "hardening before a second adopter" and a hosted consumer asks in writing.

**Consequences.** The product-vision row is amended. The understanding bench is phase 0's deliverable. README positioning changes only after a won reading. Owner hours for key confirmation and a capped API budget (Q38, Q39) are the binding inputs, inside the next-phase plan's 40% bench and experiments share.

**Revisit when.**
- The program kill: on 2027-03-31, if PU-M1 and PU-M3 both read an adequately powered null on every preregistered primary type, decisions 3 and 4 revert, every understanding parameter leaves under a `gone:` row and the product-vision row returns to byproduct. An underpowered or unread reading never fires the kill; it keeps every understanding claim withheld, and the owner decides whether to fund the sample or stop.
- The local channels go unused: over the 60 days after the first owner CI workflow that runs `fathom review`, no later commit in a reviewed PR touches an anchor `fathom review` flagged, read from the uploaded SARIF artifacts. The workflow's own review call is not use. Decision 1 narrows to the coding-agent channel.
- Q5 is answered: decision 6 opens a remote channel through a new record.
- Q4 is answered "force multiplier only": decision 1 narrows to the owner's fleet.

## ADR-085: The understanding bench: public benchmarks first, a deterministic anchor match as the primary metric, a power analysis and Holm correction per question type, run on the benchmarks' own repositories (2026-10-28)

**Status.** Accepted 2026-10-28 (owner-architect rulings on the design pass). **Type.** process / measurement. Design: `docs/design/project-understanding.md` section 8. Plan rows: PU-B0 to PU-B4 and the PU-M readings. Goal: G46. Reads LAB-R1 (no model judge on a primary metric), ADR-082 (feature labs and the labs ledger) and the next-phase plan's preregistration rule (NP-B1 to NP-B8, NP-B12) as constraints.

**Context.** No measured basis exists for an understanding claim. SWE-bench Verified is contaminated: models name the buggy file from the issue text up to 76% of the time (arXiv 2506.12286, ICSE 2026), and one agent resolved 19.25% on SWE-bench Live against 43.20% on Verified (arXiv 2505.23419, 2025-05-29). Public sets, independent of fathom, now exist for the question types the owner named: RepoProbe (ASE 2026, arXiv 2608.04783, 500 expert-validated questions from 50 repositories, graded by a checklist through a model judge), ORCA-bench (arXiv 2607.28545, 1,079 root-cause tasks with source access), GitHub ReviewBench (2026-10-05, 219 PRs from 187 repositories in 19 languages, open data and runner; authored by GitHub, whose Copilot code review leads its leaderboard at 40.1% grounded F1, with gold findings drawn partly from LLM reviewers and static tools and re-labelled by people at 96.6% agreement, per GitHub's blog of 2026-10-05), MULocBench (arXiv 2509.25242, 2025-09-26, 1,100 issues that include config, docs and build locations) and ApacheJIT (a public just-in-time defect corpus). Bench prep's subject pipeline (BX-M1) has most of its rows open. A first draft of this bench used 20 owner-written questions per type and a +0.10 bar; at a plausible paired standard deviation of 0.25 to 0.35 its 95% half-width is 0.11 to 0.15 (estimate), so it could not exclude zero.

**Decision.**
1. *Five question types, reported separately, losses included.* T1 locate ("where does X live"), T2 flow and orientation ("how does X work"), T3 why ("which decision or constraint explains X"), T4 impact ("what must change or breaks if X changes"), T5 config ("what config, IaC or manifest governs X at run time").
2. *Public benchmarks first.* RepoProbe for understanding questions, ORCA-bench for incident root cause, GitHub ReviewBench for code review (vendor-authored with a partly model-sourced key, so the review prereg states whether those gold items count under decision 4 and reports the subset people originated; Martian's offline set as a secondary), MULocBench for non-code localization, ApacheJIT for change risk. The prereg counts items per type per benchmark, and an owner-built bank fills only the types that count leaves short of the power analysis's N: T3 why-questions drawn from public repositories' own decision records are the known gap, and any other type, T4 included, joins it when the public sets fall short. Each benchmark's licence, version and answer-key provenance is recorded in the prereg before any data.
3. *The primary metric is deterministic.* An anchor match (a file, a symbol, a line range or a record id) against an independent oracle (SCIP or ctags, never fathom) or against the benchmark's own key. A review finding is met when its file and line fall inside the gold finding's hunk. A checklist item is met when the answer cites an anchor the oracle resolved from the symbols and paths the reference answer names. A benchmark's own model-judge score is reported beside it, labelled secondary.
4. *A model never labels the primary key.* An agent-drafted key item counts only after a person confirms it; a reading on unconfirmed items is labelled "model-drafted key" and cannot read KEEP. The anchor grader is new (RepoProbe grades with a model judge), so before any reading counts it must agree with person labels at Cohen's kappa of at least 0.6 on at least 100 items and must fail an empty-answer stub and a cite-the-central-symbols stub.
5. *Power and multiplicity before data.* Every prereg carries a power analysis that sets N for the effect it claims, from the LAB-37 shakedown's variance and NP-B12's power table, and states its minimum detectable effect. It preregisters one primary type per arm (A1 against A0: T4; A2 against A1: T3; A3 against A1: T1), each fixed only where that type's count of public and confirmed gap-bank items reaches N, applies Holm correction across the other types, and stratifies subjects by language with the typed-language stratum primary. A reading that cannot reach its minimum detectable effect reads `underpowered`, never CUT, and never fires a program kill.
6. *Arms.* A0 grep and the harness's own tools; A1 fathom's default surface; A2 A1 plus the intent trace and, once built, the why card; A3 A1 plus a third-party meaning-search MCP server named in the prereg. Same harness and model, paired by question, at least two seeds, a leak audit and an exclusion ledger, with $/answered and tokens reported first-class.
7. *Decoupled from bench prep's subject pipeline.* The bench runs on the public benchmarks' own repositories at pinned commits and does not wait on BX-M1 or the subject manifests. Results go to the labs ledger, one row per key. Readings are plan rows the lexical or ledger oracle verifies. NP-B1 to NP-B8 still apply to every claim run, and bars are fixed in a prereg file before data and amended only before data.

**Decision models.** One secondary site: a `predicate` "does this answer sentence assert checklist item I?", with the provider named in the reading. With provider `none` grading is the deterministic anchor match alone. Opt-out: `[decide] provider = none`. The site is kept as a secondary grader only at a Wilson 95% lower bound of at least 0.85 for both TPR and TNR on at least 100 person-labelled items; it never changes a primary verdict (LAB-R1, I62).

**Alternatives rejected.**
- *SWE-bench Verified resolve rate as the primary.* Contaminated. Wins if: never as a primary.
- *A benchmark's own model judge as the primary grader.* LAB-R1. Wins if: never as a primary.
- *Fathom-authored questions or keys.* Self-grading. Wins if: never.
- *One scalar understanding score.* It hides losses. Wins if: never.
- *Running on bench prep's subjects first.* It couples the bench to the subject pipeline's open rows. Wins if: BX-M1 is proven and a question type needs a subject no public benchmark covers.
- *Twenty questions per type with a +0.10 bar.* Underpowered. Wins if: the shakedown's variance shows that n reaches the stated minimum detectable effect.

**Consequences.** The first readings spend API budget on the owner's cap (Q39) and person hours on key confirmation and grader validation (Q38). The bench's readings take an experiment slot inside the 40% bench and experiments share; the roadmap names what they displace.

**Revisit when.**
- The anchor grader's agreement with person labels falls under kappa 0.6: fix the grader before any reading counts.
- A benchmark changes its key during a run: pin the key revision and re-read.
- PU-M1 and PU-M3 read an adequately powered null on every preregistered primary type: ADR-084's program kill applies.
- A public benchmark with an independent key appears for T3: it replaces the owner-built why bank.

## ADR-086: The intent trace first: `fathom why <record>` walks a record to plan rows, symbols and receipts; the symbol why card is additive to `symbol_context` and reads stored verdicts; drift reuses `staleness_report`; the project map is deferred (2026-10-28)

**Status.** Accepted 2026-10-28 (owner-architect rulings on the design pass). **Type.** product / architecture. Design: `docs/design/project-understanding.md` sections 5 and 6. Plan rows: PU-W1 to PU-W8, PU-C1, PU-C2, PU-I1, PU-I2. Goals: G46, G47. Reuses plan grammar v2 contracts, ADR-077's rule selector and `fathom intent adr-rules`, KR-6 (`doc_links`), KR-7 (doc drift, served as `staleness_report`'s `doc_drift` section), the verify ledger and the router's sensitive-surface table.

**Context.** The pieces of project understanding exist, and nothing composes them. Plan-row contracts bind the work of a record to symbols (3,804 rows in 97 plans). ADR-077 already ranks a `doc_links` row as the strongest scope evidence for what governs a file. Intent doc links are sparse and noisy: live links from `ADR.md` and `docs/intent/` reach 587 distinct symbol names of about 71,000, about 8 of 25 sampled exact-tier links named common words, and link targets are bare names (measured 2026-10-28). `staleness_report` already serves drifted and dangling doc bindings. `fathom plans status` abandoned 9 of 96 plans at the daemon deadline on 2026-10-28, so computing verify inside a point request would repeat the abandon. A controlled study across agents found repository overviews unhelpful, and the thesis tombstones pre-summarized code.

**Decision.**
1. *The intent trace is built first.* `fathom why <record-id>` (a decision, invariant, goal, future or plan-row id) walks the record to the plan rows that cite it, their symbol and package contracts, the symbols those resolve to, and their receipts, deterministically. Its sources rank: plan-row contracts first (dense); ADR-077 rules and accepted `intent adr-rules` proposals second; `doc_links` last, each such link labelled with its confidence after the common-name guard and package qualification. Verdicts come from the verify ledger, labelled "as of" their commit, and are never computed in the request. It has `--json`, and the observatory's intent tab renders it.
2. *The symbol why card is additive to `symbol_context`.* An opt-in `include: ["why"]` inside the tool's byte cap lists the plan rows that bind the symbol with their last recorded verdict and its commit, the certifying and covering tests, and a pointer to `obligations` for what governs the file. It never computes verify inline and never re-selects governing rules (ADR-077 owns that). It is built only after the baseline reading shows a T3 or T4 gap fathom can close; it carries no doc links, so the link pre-reading gates only the trace's doc-link label. Its byte cost is stated against ADR-053's default-surface schema cap, and it ships behind a lab arm (ADR-082).
3. *Drift reuses `staleness_report`.* Drifted and dangling intent bindings (ID1, ID2) are its `doc_drift` section unchanged, measured by KR-M2. One missing signal is added: ID3, a path the router's sensitive-surface table names that changed in a range with no governing record linked, served through `review_diff` and `fathom intent audit`. A goal-plan-code break read from verify history (ID5) is deferred until the verify ledger stops admitting rows from scratch plans.
4. *The project map is deferred* to F94, promoted only by the bench's T2 reading. The finding that repository overviews do not help stands until fathom's own reading says otherwise.
5. *Absence is a lower bound* (I38): "no governing record linked (searched N units at commit C)", never "ungoverned"; an unreadable corpus reads `not computed`.
6. *Pull only.* Nothing new is injected at the edit or the prompt (I35 unchanged). No new tool, table or committed copy.

**Decision models.** One site, not built in this program: a `predicate` "does intent span S govern symbol X?" for prose mentions exact linking cannot resolve. Off by default. With provider `none`, the trace uses plan-row contracts and exact links only. When on, its answers appear in a separate list labelled judgment, never among the bound symbols (I62). It is kept only at a Wilson lower bound of at least 0.90 precision on 100 person-labelled pairs and only if A2 with the site beats A2 without it on T3.

**Alternatives rejected.**
- *The why card first, its governing section built from `doc_links`.* Measured sparse and noisy, and a second "what governs X" answer that can disagree with `obligations`. Wins if: the link pre-reading reads a Wilson lower bound of precision of at least 0.85 and the section is ADR-077's selector output.
- *Verify verdicts computed per request.* Deadline abandons. Wins if: a cold p95 of verify per bound row is measured under the point-class deadline.
- *A project map now.* Overviews do not help. Wins if: F94's Promote when fires.
- *A committed project-map file or per-component model summaries.* K5, F65 and the thesis tombstone. Wins if: F65's own trigger, and never as a source.
- *A new `explain` tool.* Law 4. Wins if: ADR-053's own test.
- *Why lines at the edit.* 5.7% of served rules were relevant. Wins if: a lab shows helped after AD-M1 reads PASS.
- *New drift signals for drifted and dangling bindings.* They duplicate `staleness_report` and KR-M2. Wins if: never.

**Consequences.** One CLI verb (`fathom why`), one observatory section, one `review_diff` and `intent audit` signal (ID3), and, if its trigger fires, one additive `symbol_context` parameter. The trace's value is unmeasured until PU-M3 reads A2 on T3. Its literature support is anchored intent (EA-Graph, arXiv 2608.04278, 2026-08-04: artifact-anchored claims beat prose notes, for a smaller model on generated repositories), not the repair study's failure diagnoses.

**Revisit when.**
- The link pre-reading reads under its bar: doc links stay a labelled secondary in the trace.
- PU-M3 reads A2 no better than A1 on T3 with adequate power: `include: why` leaves under a `gone:` row, and the trace stays as an intent-maintenance verb.
- The verify ledger admits only registered roots: ID5 is reconsidered.
- RT-M1 reads PASS and plan-row contracts prove lossy as links, meaning at least half of PU-M3's T3 misses name a record that no plan-row contract binds: an intent-binding table may be proposed by a new record.

## ADR-087: Intent record statuses get a CUE vocabulary, three conditions at HEAD and an unparsed count; markdown stays the source, edge judgment waits on a backtest, kit lifecycles are input only (2026-10-28)

**Status.** Accepted 2026-10-28 (owner-architect rulings on the design pass). **Type.** process / architecture. Design: `docs/design/project-understanding.md` section 7. Plan rows: PU-L1 to PU-L9, PU-M4, PU-M5. Goal: G47. Amends ADR-018 and ADR-074 (a dated note on each). Extends ADR-074 decision 5 and gives its R1 wins-if an instrument. Reads ADR-040, ADR-074's rejected alternatives, the CUE non-goal, Q20 and agentic-kit 0021 as constraints.

**Context.** The owner asked on 2026-10-17 and again on 2026-10-24 for vision, goals and specs as CUE state machines, queryable by models and enforced deterministically. Three records declined CUE as the authoring source, each with a wins-if: agentic-kit 0021, ADR-074 R1 and an adopter platform repository's own structured-intent decision. The wins-if has not fired: structured bytes measured 2026-10-28 are 28% for goals, 7.5% to 13.7% for futures and 38% for plan rows, against 50%. Its other condition, more than five field-vet failures a month, has no instrument, because the gate refuses a bad field before commit and leaves no trace. Kit libraries use the pattern for runtime records (agentic-kit's workflow engine, correction ledger, intake triage and claim lifecycle, and a review kit's finding lifecycle): CUE declares the vocabulary and Go owns the law. No repository authored goals or specs as CUE state machines. Every gap measured today is checkable at the current commit: decision statuses in four spellings with superseded-by links never checked, 9 of 36 goal bets past review with no keep or kill recorded, and 1 of 9 incident outcomes pending with the outcome rule unchecked. In 30 days of `ADR.md` history the one accepted-to-superseded edge had a resolving successor, so no edge-only violation was found.

**Decision.**
1. *Markdown stays the authoring source* for vision, goals, futures, questions, decisions and plans. CUE as the source stays rejected until its wins-if fires.
2. *A CUE status vocabulary* for intent-record statuses, in schema/intent/status.cue, embedded byte-identical: a closed status set for each kind (decision, incident, future, goal), at most six states each, and conditions that are never states (Amended, ReviewDue). The vocabulary names the agentic-kit decision lifecycle version it was taken from, so an adopter on another kit version is not flagged. The normalizer folds spellings and never rewrites a file.
3. *Three lifecycle conditions* in `fathom intent audit`, computable at the current commit, with `--json` and SARIF: SupersederResolves (a superseded record names a successor that resolves), OutcomeResolves (a closed incident's Outcome names an invariant, test, record or plan row that resolves) and ReviewRecorded (a goal past its review date carries a dated keep or kill line). They are advisory and gate nothing in this program.
4. *Two counts make the CUE wins-if measurable*: unparsed status lines per kind with file and line, and the structured-bytes share per kind, both in `intent audit --json`. ADR-074's K1 and K6 measure other things and are not triggers here. The field-vet failure instrument is dropped: refused failures leave no trace.
5. *Edge judgment between git endpoints is deferred* behind a $0 backtest over 12 months of git history, and is built only if the backtest finds at least 2 illegal transitions.
6. *No transition rows in the intent ledger.* ADR-074 rejected review stamps in the intent ledger, and that rejection stands.
7. *Kit lifecycles are input formats.* agentic-kit's workflow engine, correction ledger and intake triage, and a review kit's finding lifecycle, are read by schema version, an unknown version refused by name, and never re-authored (ADR-040).
8. *ADR-018 stands.* Its rejected "authored transition tables and lifecycle enums" covers tables that drive process. A parse vocabulary over statuses authors already write, checked at HEAD, is verify's contract applied to records. ADR-018 carries a dated note.

**Decision models.** A candidate `predicate`: "does this prose Outcome line name a durable artifact?". With provider `none`, OutcomeResolves answers every case an id or path lookup can, and the rest reads `not computed`, never guessed. Opt-out: the whole design runs at provider `none`. No site is built, because stage 0's predicates measured at or below baseline (ADR-074).

**Alternatives rejected.**
- *CUE as the canonical source.* Wins if: a kind passes 50% structured bytes, or its unparsed-status count exceeds five a month for two months.
- *A lifecycle law judging status edges between the merge-base and HEAD, with transition rows in the ledger.* Every measured gap is checkable at HEAD and no edge-only violation was found. Wins if: the backtest finds at least 2 illegal edges in 12 months, and the new record answers ADR-074's rejected review stamps.
- *A field-vet failure counter.* Refused failures leave no trace. Wins if: gate receipts start carrying step outcomes.
- *Repository-authored tables.* Wins if: a second evaluator exists and a repository needs a lifecycle fathom lacks (Q20).
- *TLA+ for intent records.* Models write semantically correct TLA+ 8.6% of the time, and documents have no run time to check. Wins if: never for intent records.
- *No change.* Leaves the HEAD gaps unchecked. Wins if: PU-M4 reads KILL.

**Consequences.** `fathom intent audit` gains kind `lifecycle`, an unparsed-status count and a structured-share figure. The overdue goal reviews become ReviewRecorded conditions. Nothing gates.

**Revisit when.**
- PU-M4 reads KILL: the three conditions are removed and the vocabulary stays as documentation.
- PU-M5 finds at least 2 illegal edges in 12 months: edge judgment is designed by a new record that answers ADR-074's rejected review stamps.
- A kind passes 50% structured bytes, or its unparsed-status count exceeds five a month for two months: that kind may become CUE-authored under the non-goal's own revisit.
- A second evaluator exists: the vocabulary moves to agentic-kit (Q20).
- agentic-kit changes its decision lifecycle: the vocabulary is re-pinned.

## ADR-088: Review kinds share one evidence contract: code review is precision-first and author-facing, readiness rides the evidence plane, compliance is evidence only, risk is a feature file (2026-10-28)

**Status.** Accepted 2026-10-28 (owner-architect rulings on the design pass). **Type.** product / architecture. Design: `docs/design/project-understanding.md` section 4. Plan rows: PU-V1, PU-V2, PU-R1, PU-M6 to PU-M8, PU-M10. Goal: G48. Builds on ADR-069 and its platform amendment, which own the evidence plane, the review kit's authority and the external tierer; this record adds only what they lack. Reads ADR-040, ADR-055 and ADR-063 as constraints.

**Context.** The evidence plane covers Well-Architected and readiness review (ADR-069). Code review has no precision measurement, compliance has no stated role for fathom, and change risk has concern deltas (PLT-5) but no structural feature export. The research is consistent: the best public review tool reached F1 19.38% at 16.65% precision (SWR-Bench), PRs reviewed only by review agents merged at 45.2% against 68.4% with human review, one in-the-wild study found 36.4% of comments accepted, and AI patches shown to reviewers slowed reviews by over 5% while showing them to authors only removed the slowdown. Meta's risk tiering captured 27.9% of SEVs at the riskiest 10% of diffs with a calibrated model fed structural features.

**Decision.**
1. *One evidence contract.* Every finding or fact a review kind uses carries an anchor, a coverage statement and a receipt, and an absence carries its read set (I38).
2. *Code review is precision-first and author-facing.* Fathom's findings are structural and anchored and go to the author or the author's agent through MCP, SARIF or a check, never as reviewer comments. A finding kind is shown at default prominence only above its measured precision floor (PU-M6). RVU-1 to RVU-5 land before any review reading.
3. *Well-Architected, architecture and readiness* ride the WAE- and PLT- plans unchanged.
4. *Compliance is evidence production only*: trace packs, fact and join receipts, governance SARIF, and imported scanner findings at their producer's tier. A scanner delta is never reported as a fix without the fact delta (71.4% of scanner-passing IaC repairs left the vulnerability in place).
5. *Risk is a feature file for the adopter's tierer.* `fathom review --since B --risk-features FILE` writes one row per touched symbol: fan-in, cross-service reach with its tier, covering and certifying tests touched or not, concern deltas and governing records touched. Information only: no band, no model, no gate, no author field.
6. *Channels* are ADR-084 decision 6's: local agents and CI now, hosted reviewers after Q5.

**Decision models.** None new. Suppression of a kind is computed from PU-M6, not judged. A `predicate` "is this reviewer comment supported by the index?" is recorded as F96 and not built.

**Alternatives rejected.**
- *Fathom as a reviewer.* Wins if: ADR-055's own triggers fire.
- *Findings shown to human reviewers by default.* Wins if: a reviewer-facing lab shows helped.
- *A risk model, band or gate in fathom.* The tierer owns calibration on an organization's own history. Wins if: never in the product.
- *Compliance catalogs, crosswalks, SSP or POA&M output.* Wins if: an adopter without a policy kit asks in writing.

**Consequences.** One new CLI output (the risk feature file) and four readings. No review verdict enters fathom.

**Revisit when.**
- PU-M6 finds no kind at its floor: review output is unchanged and reviewer guidance says unproven.
- PU-M7 reads KEEP: the reviewer pairing is promoted in the README.
- PU-M8 reads CUT: the risk feature file leaves under a `gone:` row.
- A named compliance consumer asks in writing for OSCAL or Gemara output (F93).
- Q5 is answered: hosted reviewers per ADR-084.

## ADR-089: Incidents: evidence cards with grounded causal paths for an external agent, "real-time" only after a passing cold p95, and never mitigation (2026-10-28)

**Status.** Accepted 2026-10-28 (owner-architect rulings on the design pass). **Type.** product / architecture. Design: `docs/design/project-understanding.md` section 4. Plan rows: PU-M2, PU-M9. Rides G37 and the IM- plan. Builds on ADR-069 decision 8 and ADR-058; reads the non-goal "No first-party chat or incident command center" as a constraint.

**Context.** The owner asked for real-time incident mitigation and prevention. Deterministic evidence cards read by a model beat agents reading raw telemetry (EviRCA: 40.6% to 43.9% against 15.2% on OpenRCA). Code plus service graphs raised RCA accuracy up to 6.3 times on 30 incidents (PRAXIS). General coding agents now beat bespoke RCA agents. Agents name a correct service in 76.0% of cases and ground it in a verified causal path in only 61.5% (OpenRCA 2.0). Removing source access lowers accuracy for every model on ORCA-bench, whose code-bearing tasks are public. Fathom's `localize` hook timed out 200 of 223 calls under load. Mitigation by fathom collides with the non-goal, ADR-069 decision 8, IM-X3 and IM-X9.

**Decision.**
1. *Four phases*: prevention, detection to context, mitigation support and post-incident learning, each with its surface in the design.
2. *The unit is an evidence card*: a `join` receipt whose anchors form the causal path (symptom, route or handler, callee, client config), so a consumer can grade "grounded". No new receipt kind.
3. *Consumers are external general agents* through MCP and the `fathom-investigate` skill. No fathom RCA agent and no model ranking of suspects.
4. *"Real-time" is a latency claim* allowed only after PU-M9 and IM-M5 read a cold p95 of at most 3 s, a warm p95 of at most 1 s and zero abandons, measured off the operator's working host with the load recorded. Until then the docs say "context source".
5. *Fathom never mitigates*: it never executes, proposes or records a mitigation.
6. *The grounded-path value is measured now* on ORCA-bench's code-bearing tasks, the same agent with and without fathom, an anchor match against the benchmark's key as the primary metric (PU-M2).

**Decision models.** A candidate `choice` "which candidate change most likely caused this?" is refused in fathom: the external agent ranks. With provider `none`, the deterministic suspect list of the incident-maps design is the only list, labelled "not cause", and it is built only if IM-M0 reads BUILD. Opt-out: not applicable.

**Alternatives rejected.**
- *Fathom as the mitigating actor.* Wins if: the non-goal's own trigger fires and a consumer asks.
- *Attaching to ops systems.* Wins if: IM-M1 shows git-invisible causes at 20% or more, through ADR-058.
- *Model-ranked suspects.* Wins if: IM-M0 reads BUILD and a consumer with at least 200 labelled incidents exists.
- *Waiting for incident maps before any RCA reading.* ORCA-bench already provides source access. Wins if: never.

**Consequences.** One reading moves forward (PU-M2), and no incident surface is added beyond the skill. ADR-087's OutcomeResolves condition checks the post-incident loop.

**Revisit when.**
- PU-M9 and IM-M5 pass: the real-time claim is allowed.
- PU-M2 reads CUT with adequate power: evidence cards are not positioned for RCA.
- IM-M0 reads BUILD, or IM-M1 shows git-invisible causes at 20% or more.
- At least 15 to 20 resolved findings exist and a consumer asks (the non-goal's trigger).
- Q5 is answered: hosted SRE agents per ADR-084.

## ADR-090: Tests are selected by what they read as well as what they call: Go's testlog is the observed input map, a local runner widens on doubt, and the push gate is the oracle (2026-10-31)

**Status.** Accepted 2026-10-31 (owner-architect, on the owner's notes of 2026-10-31: transitive dependency maps to skip unaffected tests locally with the rest at the push boundary, and a standard way to register what tests are for). **Type.** product / architecture. Design: `docs/design/test-intelligence.md` T9. Plan: `docs/plans/test-intelligence.md` wave 6 (TQ-31 to TQ-39, TQ-M7, TQ-M8). Extends ADR-051's T4 and TQ-24. Keeps ADR-063 O1 (the CI kit's depgraph owns the package closure and its hashes; fathom builds no package resolver), ADR-043 §2 (fathom ingests evidence and never runs a test: the runner is this repository's task), ADR-063 O4 (the test kit's manifest and result envelope stay the one test registry) and the table freeze (the observation is a named file source, as coverage is under ADR-051 decision 1).

**Context.** The measurements of 2026-10-31:
- Pre-push gates on a helper machine since 2026-10-26: 40 runs, 13 failed, 9 on a test, 10 distinct tests in all. Seven of the nine failed on a test that reads repository files through a path computed at run time (a plan glob, `CHANGELOG.md`, a bench reading, the ADR corpus, a walk of the source tree), not code it calls.
- `fathom tests select --safe` selected the failing test for none of the six reproducible triggers. TQ-24's literal match resolves 150 of the 1,359 file reads in this repository's tests. The other 1,209 are dynamic, most of them temp files a test wrote itself, and static analysis cannot tell the ones that reach repository files from the rest.
- Go's testlog, the record `go test`'s own cache keys on, saw the reading package for five of the six. The sixth reads a Python script a test runs as a subprocess, which the log cannot see. At package level the map is too coarse for large packages: `cmd/fathom`'s tests read 10,533 repository files outside the package, and a one-line Go edit selected 14 packages whole.
- Agents' own test runs over the 14 days before: 3,130 runs and 28.4 hours of wall time; 62% already narrowed by hand with `-run`; 9.8 hours ran whole packages or `./...`. The speed gain is real but smaller than finding the failure before a 14-minute gate and a rework round.
- `tests select` read a 14-day-old store by default and selected nothing. It never named untracked files or the old side of a rename, and a new test function was invisible until the next ingest.
- Go's test cache already skips a package by the hash of its transitive inputs (the compiled test binary plus every file and variable the log saw). The gate turns it off on purpose: a fresh clone, a scratch home and temp directory per run.

**Decision.**
1. *The observed input map.* `task test:inputs` runs the suite once without `-race`, asks each test binary for Go's testlog through `go test -exec`, and splits every package that ran 20 s or more into one process and one log per top-level test, four at a time. It writes `workspace/artifacts/test-inputs/` with the commit; `internal/analysis/testinputs` reads it. It is evidence of one run at one commit.
2. *Selection joins it.* A changed file selects every test seen opening or stat'ing it. An added, deleted or renamed file also selects every test that opened the deepest directory that already existed. A package runs whole when it was observed only whole, when its log saw a read that no test's own log explains (a TestMain read), or when its log is not whole (missing, or cut short by a panic or an exit). The changed files include untracked files and both sides of a rename. A Test function in a changed test file that the index does not hold is selected by name. With no `--store`, `tests select` reads the store the daemon records. A read made by a subprocess (a Python script a test runs, a test binary re-run as a helper) is not observed.
3. *The local runner widens on doubt.* `task test:affected` runs the selection with `task t`'s isolation. No fathom, a failed or unreadable select, or no observation (a Go edit too: a test may walk the source tree) runs `task test`. It is advice: nothing it skips is marked proven (I43, TQ-X2).
4. *The push gate is the oracle.* The pre-push gate keeps running the whole suite. When `task test` fails, `scripts/test-boundary.sh` scores the selection for the change range against the failing tests, prints one line and appends a row to `workspace/artifacts/tests-select/boundary.jsonl`; it never changes the verdict. TQ-M7 reads the rows; a miss names a dependency kind fathom does not see.
5. *Test registration stays where it is.* The registry exists: the test kit's `tests/<component>.cue` manifest, `// certifies:` markers, `fathom certify status|gaps|manifest|orphans|suggest`, the generated `docs/certifications.md`, the portfolio classes and purpose lines (TQ-6, TQ-7). The gaps are evidence and truth, not vocabulary. A suite's declared `inputs` are the CI kit's skip key, and nothing checks them against what its tests read (TQ-38). The gate's own results never become attested runs, so 13 of 73 certification targets are live (TQ-39). Both are deferred rows with triggers.

**Decision models.** None applies: every answer here is an observation (the files a run read, the tests that failed) or a computation over the graph, and a model could only guess what the log records (ADR-056 R1). Provider `none` is the whole feature; there is nothing to opt out of.

**Alternatives rejected.**
- *A fathom-native transitive hash cache that skips a test whose closure digest matches an attested pass.* Static reach misses the reads the log sees, Go's cache already keys soundly at package level, and the gate would still run everything. Wins if: TQ-M7 reads recall 1.0 over 30 days and at least 20 failures, and local reruns of unchanged selections cost more than an hour a week.
- *Package-level observation only.* It selects `cmd/fathom` whole for any Go edit. Wins if: never; per-test is the default from 20 s.
- *A static resolver for computed read paths.* Each pattern is a heuristic over 1,209 dynamic reads. Wins if: TQ-M7 records a miss through a subprocess again (TQ-M8 recorded the first), and then only for the arguments of `exec.Command` (TQ-40).
- *An incremental push gate.* Pushes land on main directly; the full gate is the only check before them. Wins if: a CI-gated merge queue protects main.
- *A hook that turns an agent's whole-package run into `task test:affected`.* It costs a line on every test command. Wins if: transcripts show whole-package runs above 5 hours a fortnight after the guidance change.
- *A second test manifest or a generated per-test catalogue.* Ten thousand purpose lines are noise; the per-target view (`docs/certifications.md`) is the reader's question. Wins if: a consumer asks for a per-test document the test kit cannot carry.

**Consequences.** TQ-M8 read four of the six triggers (seven of the eight failing tests) against none before, under its bar of five: both misses are one test's Python subprocess. The local loop finds a reader test's failure before the gate instead of at it. The observation costs about 20 minutes and 290 MB here, and a selection about 3 s more. The observation needs a refresh after tests that read files change, and every selection names how far behind HEAD it is. The CI kit's P3B-119 gets a selection with whole-package and per-test lines; its start still needs its owner's scope record.

**Revisit when.**
- TQ-M7 shows a miss: the dependency kind it names becomes a row (subprocess reads first).
- TQ-M7 reads recall 1.0 over 30 days and at least 20 failures: weigh selection in CI through the CI kit (P3B-119) and the hash cache above.
- A second repository wants `task test:affected`: the runner moves to agentic-kit.
- The table freeze lifts (RT-M1 PASS): weigh storing the observation with the index.

## ADR-091: IaC provider facts come from read-only catalogs joined at query time, not from the dependency plane (2026-11-02)

**Status.** Accepted 2026-11-02 (owner-directed, owner-architect design). **Type.** product / architecture. Design: `docs/design/iac-facts.md`. Plan: `docs/plans/iac-facts.md` (IF-). Goal G49. Evidence: `docs/assessments/2026-11-02-iac-facts-probe.md`, `docs/assessments/2026-10-26-iac-provider-schema-feasibility.md`. Amends the placement in ruling I-R5, ADR-050 decisions 4 and 8 for this one ecosystem, and I56's second clause.

**Request (2026-11-02).** "understanding Terraform and Pulumi is one thing, but understand the major providers, like the AWS provider and the GCP provider and the Azure provider and the Kubernetes provider and things like that, I would think would add far better capability."

**Context.** I-R5 deferred the provider-schema typed layer to the dependency program G18 until G18 accepted a representation and the owner reprioritized it. The owner has. The other half cannot fire usefully: ADR-050 reads dependency facts from what the toolchain left on disk, and an IaC provider on disk is a compiled binary whose schema comes only from executing it, which I56 forbids. The deferred design also asked an operator to author a hashed manifest per root, and to persist declarations behind a table freeze that holds. And a 2026-11-02 probe found the fact an agent most needs is not in the export: `tofu providers schema -json` and a bridged Pulumi schema carry no replacement fact for `random_id.byte_length`, while `tofu show -json` on a plan reports `replace_paths: [["byte_length"]]` with no cloud involved.

**Decision.**
1. *Seven facts, not a grade.* Attribute existence and type, required arguments, sensitive, deprecated, forces replacement, the replacement cascade over the repository's references, and upgrade impact between two versions. The last three are the point: a static answer to what a change does, with no credentials and no state.
2. *A catalog is a read-only input.* A deterministic zip of pruned, content-addressed resource schemas keyed by provider source and version, holding names, types and flags, without description prose. It lives in one operator-filled directory.
3. *Read at query time, stored nowhere.* One fact is a point read: one version index and one blob, under I48's point ceiling. Binding and the cascade read lockfiles and referring files, so they are budgeted tree-class work with stated caps that reports a lower bound. No table, column, cache, memo or background job. Ingest does not change. This holds under the table freeze and needs no RT-M1 pass. ADR-050 decision 8's rule against link computation on a request path stays for materialized links, and this bounded, unstored read is the stated exception.
4. *No new egress.* A catalog arrives only as a local file: `fathom iac add <path>` after the operator downloads it with their own tools, or `fathom iac import` of an operator's own export. The product has no download path and never runs a provider, `init`, a plan or a registry client, so I14 is untouched. I56's second clause now also names catalogs.
5. *Maintainers build catalogs.* `cmd/iaccatalog`, outside the product binary, runs the export and scans the provider's tagged source for replacement facts, and CI publishes catalogs with attestations.
6. *Exact version or say so.* `locked` from the lockfile, `constraint-matched` from `required_providers` and labelled, `ambiguous` counted, `unbound` with no facts. Never a silent nearest version.
7. *No new MCP tool.* Facts arrive on `symbol_context`, `review_diff` and `blast_radius`. Any edit-time hook line waits for a labs card. `fathom iac` manages catalogs only, because `fathom providers` already means decision models and "provider pack" already means a kit's pack.
8. *The board does not move.* Terraform stays L3 under ADR-048. IaC facts have their own readings against native tools, so no tooling-L4 amendment is needed.
9. *Order.* Terraform with AWS, AzureRM, Google, Kubernetes and Helm; then the Kubernetes API and CRDs for manifests; then Pulumi YAML, TypeScript and Python. A measured phase 0 can stop it (IF-M0).

**Decision models.** None applies: whether an attribute exists, forces replacement or changed between versions is read from a contract or computed over it, so a model could only guess what the data records (I62). Provider `none` is the whole feature, and adding no catalog is the opt-out.

**Alternatives rejected.**
- *Persist declarations in the dependency plane (IAC-7, IAC-8, IAC-12).* Needs SG-36, SG-37 and tables, and has nothing on disk to read without executing a binary. Wins if: a query-time read cannot meet IF-P1's bars, or a second consumer needs a joinable store after RT-M1 passes.
- *An operator export plus an authored manifest as the only path.* No adopter runs it, so nothing fires. `fathom iac import` keeps the path for private providers without the manifest. Wins if: never as the default.
- *Execute the provider or `terraform` from the product.* Forbidden by I56, I14. Wins if: never.
- *A `--from <url>` download in the product.* I56 would allow it with an operator-named source, but I14 lists the only off-host egress and this is not on it. Wins if: operators report the two-step fetch as a real barrier.
- *Embed catalogs in the binary.* Tens of megabytes per version for every adopter, most of whom use one cloud. Wins if: IF-P1 reads a small enough total and the telemetry shows most adopters use all three.
- *Serve registry docs.* The registries' own MCP servers do. A catalog holds no prose. Wins if: never.
- *Terraform L4 on the board (IAC-16).* A grade for what `validate` already answers. Wins if: a typed edge store exists and an agent benefit is measured.
- *Cover CloudFormation, Crossplane, CDK, Bicep and IAM now.* No present need beats the first five providers. F97 holds them.

**Consequences.** Provider work no longer waits on G18, RT-M1 or an L4 policy. Fathom takes on a maintained data pipeline: a catalog goes stale with each provider release, and an unbound version answers nothing, so IF-P6 must read how often exact binding would fire before anything is built on it. Replacement facts from a source scan are a static floor: a `CustomizeDiff` can force a replacement the scan cannot see, and answers say so. G18 is unchanged for ecosystems whose sources are readable. IAC-7, IAC-8, IAC-10, IAC-12, IAC-14 and IAC-16 and GAP1-33 close as superseded.

**Revisit when.**
- IF-M0 reads no-go on catalog size, version coverage or facts 5 to 7: redesign or stop.
- IF-M2 reads below its bar for a provider: that provider serves facts 1 to 4 only.
- IF-M6 reads a powered null: cut the agent surfaces and keep the CLI and `review_diff`.
- A registry or tool publishes replacement facts in its schema export: drop the source scan.
- RT-M1 passes and a consumer needs a joinable declaration store: weigh the dependency plane again.

**Amendment (2026-11-04, owner direction: CloudFormation contracts).** The owner asked for the Terraform AWS provider and CloudFormation at their highest capability. Alternatives rejected above said "No present need beats the first five providers" for CloudFormation, and F97's `Promote when` has not fired, so this is a reprioritization by the owner, not a fired trigger. New evidence supports it: `docs/assessments/2026-11-04-iac-equivalence.md` reads `createOnlyProperties` in 1,643 of 1,876 registry types, so CloudFormation states in its contract the replacement fact Terraform's export lacks. Decisions: (a) a CloudFormation catalog uses the same format, keyed by source `aws/cloudformation`, region and schema digest, built by `cmd/iaccatalog` from AWS's public registry schema file, and read only as a local file (I56 holds). (b) A template names no version, so binding reads `unversioned` and the answer states the catalog's date. (c) `createOnlyProperties` serves fact 5, and `conditionalCreateOnlyProperties` serves it as "may replace". (d) `AWS::Serverless::*` and other transform types read `unbound` until a row covers them. (e) IF-P7 reads size and licence first, and if the licence does not allow publishing, the builder still ships and an operator builds a catalog locally. No independent offline oracle exists for this fact: the resource specification's `UpdateType` agrees 99.93% across 1,872 types because the two share a source, so it only checks the reader. Plan rows: IF-P7, IF-C1 to IF-C7, IF-CM1 to IF-CM3. Terraform order is unchanged, and AWS and CloudFormation are built first. The cross-tool identity table stays forbidden by F97.

## ADR-092: Fathom's language and tool understanding is a public library in the one module, a door over internal packages with an enforced closure (2026-11-04)

**Status.** Accepted 2026-11-04 (owner-directed, owner-architect design). Amended 2026-12-23 by ADR-121 (decision 10, the last sentence of the read guarantee, Revisit when, and the reading of "MCP" in decision 4). **Type.** product / architecture. Design: `docs/design/lang-library.md`. Plan: `docs/plans/lang-library.md` (LL-). Goal G50. Evidence: `docs/assessments/2026-11-04-standalone-capabilities.md`, `docs/assessments/2026-11-04-iac-equivalence.md`.

**Request (2026-11-04).** "I do have a use case, I think, that is viable for having the language understanding being its own capability that can be used from this repo without using the rest of Fathom ... I'm not making that example use case in this project, I just want to enable it."

**Context.** The use case is the owner's own policy tool, checking one baseline against infrastructure source. Importing `internal/extractor` links 227 non-standard packages, 12 of them fathom's, through `verify` (plan rows) and `memo` (which reaches the call graph only through `graphstore.go`). Dispatch lives on `fusion.Pipeline`, which imports store and llm. Extraction keeps a Terraform resource's type and name and discards its attributes, so the door alone would not serve a policy tool. Readout already builds a whole Pipeline for one-file dispatch (`internal/readout/join_outline.go`), so a second consumer exists in this repository. P20 asks for a named consumer, and P21 for an enforced boundary before any split.

**Decision.**
1. *A public door.* `pkg/lang` takes a path and bytes and returns facts, with no store, daemon, index, git or network. `pkg/lang/iac` adds resource reads and catalogs. `pkg/lang/langtest` serves pack authors. `cmd/fathom-lang` serves tools not written in Go.
2. *The extractor stays where it is.* 299 plan rows anchor to `internal/extractor` and `internal/fusion`, and language lanes work there. A door inside the module may import internal packages. Dispatch moves to `internal/langroute` and classifiers to the leaf `internal/langclass`, and each commit that moves code behind a claimed row re-anchors that row.
3. *One module.* ADR-070 holds, and none of its triggers fired.
4. *The boundary is a test.* A closure test fails if the door reaches store, fusion, connector, MCP or `net/http`, or passes a package budget.
5. *Own public types.* No internal type appears in an exported signature. `Canonical` kinds are compatibility surface and only grow. A dialect's own `Kind` strings are not, or language breadth would freeze.
6. *Resource reads with value classes.* An attribute reads `literal`, `defaulted`, `reference`, `expression` or `unknown`. Absence comes from comparing a read with a contract. No read runs `init`, a plan, a provider or a program.
7. *Values are opt-in, and the product never opts in.* ADR-069 decision 2 holds: `Value` is empty without `WithValues`, the reader withholds what its source marks secret even with it (a read binds no contract, so withholding by a bound contract's sensitive or write-only marks is the caller's until a door binds one, LL-43), and a test fails on any product call. (Amended 2026-11-06: a read binds no contract, so withholding by a bound contract is deferred to LL-43. The rule is otherwise unchanged: `Value` is opt-in and the product never opts in.)
8. *Data packs.* `lang.WithDialects` adds a per-Reader layer of doc-engine dialects and tags dialects over embedded grammars, tried after specific built-ins and before each extension's generic fallback, merged with the built-ins before validation, its queries compiled at `New`, refused whole. The built-in router stays process-wide and immutable. The product loads none.
9. *Measured levels travel with the facts.* `Dialects()` and `Level` report what readings proved, from a generated table a test holds to the readings. A pack reads `unmeasured`.
10. *What stays out.* Baselines, the evaluator, verdicts and the crosswalk stay with the policy kit (ADR-063 O11, ADR-069 decision 5). The "no transformation or migration engine" non-goal holds.

**Decision models.** None applies: what a file declares, which class an attribute has and whether a pack is valid are read or computed, so a model could only guess at what the source records (I62). Provider `none` is the whole feature, and not importing the package is the opt-out.

**Alternatives rejected.**
- *Move the code under a new `lang/` root, with `lang/internal` so the compiler holds the boundary.* The strongest boundary, and fathom would have to use its own public API. It breaks 299 plan rows and every open language lane. Wins if: the door's API grows until fathom itself should consume only it, and lanes are quiet.
- *A nested Go module.* Smaller zip and less version pressure on a consumer. Fathom would require a tagged sibling, which `TestRepositoryIsSelfContained` refuses, and a `replace` breaks `go install`, so every language commit becomes tag then bump. Wins if: an outside consumer reports a real version conflict.
- *A separate repository.* `docs/handoff/repo-strategy.md` asks whether it could ship on a different day and whether anyone would notice. Dialects change weekly with the product. Wins if: a second outside consumer needs an independent release cadence.
- *`internal/lang` first, public later.* An outside tool cannot import `internal/`, and the consumer is outside. Wins if: never, now that a consumer is named.
- *Alias the internal types.* Less code, but `core.SymbolNode`'s ingest fields would become public surface. Wins if: never.
- *Generate one policy per language for the consumer.* Nothing would prove the copies agree. Not this repository's call, and recorded for the policy kit. Wins if: an enforcement point can only run its native format.
- *A cross-tool crosswalk in the library.* F97 forbids it before IF-M2, and the numbers show a flat table cannot express it. Wins if: IF-M2 reads PASS and a named consumer needs it inside fathom.

**Consequences.** `pkg/lang` joins the compatibility surface, so its API slows down by design, and a snapshot test makes each break deliberate. A consumer inherits fathom's Go version and module graph (Go 1.26.2, hcl 2.24, cue 0.16.1) and a 49.9 MiB module zip. Every new extractor must stay inside the closure, or the gate fails. `internal/fusion` loses about 2,100 lines of routing. Readout stops importing fusion.

**Read guarantee (decision, 2026-11-05).** Five critic rounds showed guards cannot end this: each round closed the named shapes and found new ones, because Go cannot interrupt a goroutine and the third-party parsers carry costs no guard fully predicts. So the guarantee moves to two boundaries. In process, `Reader.Extract` returns by a hard deadline, abandoning a parser that overruns and reading that file Incomplete. An abandoned parser keeps its CPU until it finishes, and a Reader past a small count of them refuses further reads rather than pile more on. `iac.ReadFile` and `iac.ReadModule` take a context and return by the same deadline, with the same abandon and busy rules, because a public read without a context could not honor this later without a breaking change (owner amendment, 2026-11-05). At the process boundary, `fathom-lang` runs its reads in a supervised child by default: a fatal stack overflow, a hang or a memory limit costs one file's result and the batch continues. Stack guards stay, since nothing in process survives a fatal overflow, and there is one HCL guard, not one per caller. Cost shapes get no new guard except where a tiny file hangs or holds gigabytes. The door promises what these two boundaries deliver, and a consumer reading hostile input uses the process boundary. `pkg/lang` itself still starts no process (F100).

**Literals in a Result (decision, 2026-11-05, amended the same day).** Secret masking by name or by place kept leaking, since neither list could be complete, and a scanner that paired quotes by text leaked too, since it cannot tell a quote that opens a literal from one in a comment, a regex or a digit separator. The rule now fails closed without pairing: a code Signature is kept up to its first quote character that is not a Rust lifetime, and the rest reads `***`. It applies only to code dialects on a list a test holds, each of whose string and char literal forms opens with a quote. Javascript, typescript (which read JSX) and scala (which reads XML literals) are also cut at their first `<`, since JSX text and XML literals open with `<` and no quote, which over-masks generics. Regex and comment bodies are not literal forms of the rule and stay in a Signature. Any other code dialect withholds its Signature, as a non-code dialect does unless its kind is on a second list a test holds, and a Signature that list keeps gets the same cut. Notes carry a reason and never echo source text. This is not a secret scanner: a value written before the first quote, a symbol name and a reference target are still returned.

**Retired pin (decision, 2026-11-04).** `TestSnapshot_NameIndexSharedByReaders` moved with the snapshot to `internal/graphmemo` as `TestGraphSnapshot_NameIndexSharedByReaders`, reading byte accounting through a helper because the group's `stats` is private to `memo`. The assertion is unchanged, and I51 now names the new test.

 **Revisit when.** An outside consumer reports a version conflict (nested module). A consumer asks for another capability (F99). LL-M6 reads over its bar on both tools (say so in the guidance, and keep the door). LL-M1 reads FAIL with CUE split (name what holds the closure). No outside consumer has imported the door by 2027-05-04 (stop adding public surface, and keep what ships).

**Amendment 2026-11-15 (architect ruling, LIB-11).** LL-M1's package bar is 80 for the door and 81 for a consumer that adds its own main package. The consumer bar rose by one from the 80 first written, for the two leaf packages the read guarantee added, `internal/readlimit` and `internal/hclbound`, each importing only the standard library and hcl. The revisit trigger on LL-M1 fired on the 2026-11-15 reading and this amendment answers it. The door now has no package headroom, so a change that adds a package to the door removes one or returns for a ruling.

**Amendment 2026-12-02 (architect ruling, T19).** The `internal/imagepin` leaf raises LL-M1 to 81 packages for the door and 82 for a consumer including its own main package. A first-party package that imports only the standard library raises both budgets by one in the bundle that adds it when its standalone leaf import test proves that closure. Any third-party package or first-party package with a non-standard import still needs a ruling. The counting population, forbidden families and 30 MiB stripped consumer bar remain as recorded. The package count is a proxy for weight. The zero-headroom bar has twice fired on small leaves. Append each raise and its measured stripped consumer size to [the closure reading](docs/bench/readings/library-roadmap/lib-11-closure-bar.md).

## ADR-093: The proof layer, sharpened: a four-case rule for where determinism wins, four planes, one answer contract, one registry of named queries (2026-11-12)

**Status.** Proposed 2026-11-12 (architect ruling, owner review pending). **Type.** product / architecture. Vision: `docs/vision/46-proof-at-the-moment-of-change.md`. Plan: `docs/plans/realignment.md` (ENG, CHG, RLN, WIR, CUT, LIB, FCT, UND, INB, TUN). Proposes goals G51 and G52, invariant I71 and principle P25 (ADR-096 proposes G53). Sharpens vision 38. Supersedes ADR-069 decision 13 (answer basis) by I71. Amends ADR-086. Adds one line to ADR-001. Its win paths are ADR-105 (the win ladder), ADR-106 (the acceptance rule for drafts) and ADR-107 (whole-program resource evidence).

**Request (2026-11-12).** "make fathom the one-stop shop for agentic development, with natural-language understanding on a deterministic engine". The architect reframed it: where does a deterministic engine change the outcome of agent-built software, and how does the whole product get there?

**Context.** A 49-lane read-only inventory, two adversarial critique passes and a rewrite found the following. Proof works: the gate caught claimed-over-verified in 180 of 436 runs in five days, and strict verify read 2,117 of 2,117 claimed rows on main. No agent-outcome win exists: the newest home bench reads 41 of 47 against grep's 44 of 47 at 1.81 times the tokens, and change tasks and bug localization are nulls. Those readings were taken on an engine that timed out, so they partly measure the bug. Pushed advice has shown no benefit, and lossy output compression is closed by measurement. The thesis "a deterministic engine understands better, cheaper and more reliably than a model at query time" is true for verdicts, unproven for context, and the evidence cannot yet tell a bad idea from a bad delivery.

**Decision.**
1. *The four-case rule.* In order of evidence: (1) verdicts and computed sets at forced channels win, and are proven. (2) Structure inside the agent's own action is untested here and default off until a reading wins. (3) Optional tools the agent may choose are level with the best lookup tools, since agents grep first. (4) Prose pushed into context has shown no benefit, and ADR-080's holdouts judge it. Every program and future is judged by this rule and by the five-clause admission test: computable from facts or attested results, a verdict or a set, an existing forced channel or verb, an oracle fathom does not own, and a named consumer or a net deletion. Clause 5 is applied row by row, to old rows and new ones alike, and a row marked FUTURE is a register entry with a trigger and not a roadmap row (ADR-105).
2. *Position kept.* Fathom stays the proof layer of vision 38. "One-stop shop" is read as the one layer other tools plug into: it reads what others compute and emits what only it can prove.
3. *Four planes, one engine.* Facts (what is true), intent (what is meant), work (what is happening) and proof (what holds, joining the other three). The planes are a data taxonomy. ADR-001's three code layers are unchanged.
4. *One answer contract (I71).* Graph tools and named queries answer with a state (holds, violated, unknown), the weakest evidence class, spans, unknowns with reasons and the read set. An empty result cannot be built without a reason. Other verbs convert as they are touched. ADR-069's answer basis is the contract's first field. Three evidence classes are added (AC-X11, ADR-105): `declared context`, `attested` and `accepted draft`. A paired or hybrid source never raises the class of an answer (I77). The contract change is a compatibility surface and takes a change note.
5. *One registry of named queries.* Typed parameters, a cost class, an oracle test and an answer in the contract. Verify oracles, lifecycle conditions, question shapes, fleet standards and attention items reference it. There is no query language.
6. *Natural language is an interface over named queries.* A question matches a closed set of named queries and the answer is rendered from cited rows. A model may classify the question through the decision port once the site passes calibration. A model never writes the answer. ADR-084 to ADR-086 are kept with their kill on 2027-03-31. ADR-086 is amended: the intent trace walks typed links once heads are typed (ADR-094), since sampled doc-link precision was about 17 of 25. The question-shape router is a new verb with its own bar and the old `ask` spine keeps its kill on 2027-01-31. ADR-073's refusal of an MCP `ask` tool holds.
7. *Compile once, prove, run forever (P25).* A check or named query proven by fixtures costs nothing per use and does not drift.
8. *Proposed goals.* G51: one team outside the owner's fleet runs the gate for four weeks and files what broke (instrument: the trial report, default under OQ2 is "fleet only" recorded on 2027-01-31). G52: reading lanes are staffed, so the roughly 310 open measurement rows are run and filed with verdict lines. G53, the engine presence bar, is proposed by ADR-096.
9. *Measures of world class, by mid-2027.* False-done fewer in the gated arm on repositories fathom does not own. Presence at 97% answered and under 1% abandoned. Local state in 2 seconds with every remote age shown. Repeated sub-agent exploration halved from 69.9%. One public benchmark reading where the fathom arm beats grep at no more than 1.25 times the tokens, with a powered null withdrawing the claim in public. The thesis itself read on the named-query set against a query-time model tool. One outside team. Minutes per landing measured, then halved.

**Decision models.** One site: `shape`, a choice among named queries for a question. With provider `none`, pattern match decides, and an unmatched question gets a refusal that names the nearest shapes. Opt-out: the existing switches. Kill: the site stays off until calibration passes, and the understanding bench reading (kill 2027-03-31) decides the rest. A model never writes an answer (I62).

**Alternatives rejected.**
- *Keep the position unsharpened.* Leaves "better than grep" and "pushed advice" claims untested and unjudged. Wins if: never, the rule costs one line per idea.
- *A fathom query language.* Wins if: never. Named queries with typed parameters cover the uses.
- *A model-written answer path.* Fails the proof position. Wins if: never on the verdict path.
- *Cut pushed advice on a clock.* ADR-080 already has an effect holdout that never auto-disables. Wins if: AD-M4 reads zero twice, then the recommendation to the owner is opt-in.

**Consequences.** Every later record cites the rule instead of re-arguing it. The answer contract is a type, so silent success shrinks to what the type allows. The proposed goals need instruments before they count, and G51 needs an owner answer (OQ2). ADR-001 gains one line: the four planes are a data taxonomy.

**Revisit when.** These are the realignment's own kill conditions.
- RT-M15 still fails after ENG-1 to ENG-6: the hook path gets only what answers in time, and the reach tier of what-if verdicts is not built (the delta tier of ADR-100 does not depend on the graph).
- The record syntax trial ties: records keep labelled heads and the question closes.
- False-done reads null on the PLAN family with adequate power: the proof position itself is re-examined before any other program continues.
- A powered null on the public benchmark reading or the named-query reading: withdraw that claim in public and plan for the proof layer without the understanding claim.

## ADR-094: Every record kind has a typed head, lifecycle conditions are computed at HEAD, data with no prose is CUE, and a trial chooses the head syntax (2026-11-12)

**Status.** Proposed 2026-11-12 (architect ruling, owner review pending). **Type.** product / architecture. Design: `docs/design/typed-records.md`. Plan: `docs/plans/typed-records.md` (REC-). Proposes invariants I70, I72, I75 and the P17 clause. Builds ADR-087 decisions 2 to 4 for every kind. Amends ADR-087, ADR-074 R1, ADR-026, ADR-018, ADR-055, the CUE non-goal and invariants I47, I52.

**Request (2026-11-12).** Make records machine-readable, with state machines, so intent can be queried and conditions evaluated. The word "state machines" is ambiguous: this record reads it as record lifecycles, and state machines in the code under analysis wait as a future (OQ14, default lifecycles).

**Context.** Plans and futures have CUE schemas. The status vocabulary and three lifecycle checks accepted on 2026-10-28 have no code. Statuses appear in four spellings and no condition is evaluable. ADR-026's condition evaluation waited on people writing annotations, and nobody did in 30 days. The draft overreached by proposing to reverse three rulings and author everything in CUE: the critique showed the kill could not fire and a cheaper design was missing.

**Decision.**
1. *Type every head.* A kind's head is typed when at least one machine consumer reads its fields. Every kind passes. This decides whether a head is typed, not the syntax it is authored in.
2. *Three containers.* Data with no prose (lanes, capabilities, standards, the named-query catalog, the knob map, reading heads, lifecycle declarations) is CUE from birth. Records with prose (decisions, invariants, goals, futures, questions, incidents, observations, asks) keep one typed head and a markdown body in one file, and until the trial reads the head is the labelled lines people write today, parsed and vetted. Plan rows stay markdown grammar v2 with new keys: `lane`, `wave`, `feature`, `gate` and `capability`.
3. *Authored against derived (I70).* A record that writes a derived field fails vet. CUE declares a vocabulary and Go implements each condition, computed at the current commit. ADR-018's rejection of authored transition tables is unchanged, with one dated note.
4. *Typed conditions.* `date`, `record`, `reading` and `manual` with a `review_by`. A one-time tool pass gives every existing condition a `review_by`, so the audit evaluates all of them by date on day one. A condition graph refuses a cycle.
5. *One loader.* `internal/records` is a leaf behind the dialect port. The plan parser is the permanent markdown dialect behind it. What is deleted is direct calls that bypass the port, proven by `gone:` rows.
6. *Ids are allocated and defined once (I72).* A link resolves, an id comes from a lane range and is defined in exactly one file. The integrator mints ids until `fathom rec new` lands, then lanes allocate, decision ids included.
7. *Vet is its own gate step (I75).* `fathom rec vet` runs at pre-commit and in the gate. The lifecycle evaluator has no side effect and no clock of its own. `fathom verify` exit codes are unchanged, so a broken decision record never reads as an unproven row.
8. *Read verbs.* `rec query`, `rec show` and `why` over typed links. No new MCP tool. `obligations` may also return the records that govern a path on request.
9. *The syntax trial.* A preregistered paired trial on shadow copies: A0 labelled lines, A1 YAML front matter, A2 a CUE block at the top of the markdown file, A3 a `.cue` file beside a markdown body. Thirty records per kind. A non-control arm is adopted only when its drop in silent errors clears the control-versus-control noise floor and first-write validity is not worse than control by more than two points. A tie goes to control. It starts when the 2026-11-17 readings are read, runs under its own spend cap (OQ10) and does not wait on the engine.
10. *Amendments.* ADR-087: decisions 2, 3 and 4 are built and generalized, its wins-if governs authored syntax only and gains a third trigger (the trial reads a win for a non-control arm), and decisions 5 and 6 stand. ADR-074 R1: rejection of CUE-as-source stands until the trial reads, and its stated costs (records three times larger, readers are models) get a measurement (REC-M4). ADR-075 is unchanged and AP-M1 is read first. The CUE non-goal keeps its rule and gains one revisit trigger: the trial reads a win. Hand-authored CUE data has been in scope since 2026-10-17, and the short prose fields of such data are data fields. P17 gains "intent heads are typed". ADR-055's feature map becomes the `capability` record kind. Invariants I47 and I52 are re-read, and under this record an invariant's rung is derived from its `enforced_by` links.
11. *Gates.* `rec vet`, lane path ownership and generated-equals-committed for rendered numbers join the gate. The markdown plan tests and I22 are kept.

**Decision models.** One site: `condition_kind`, a choice among condition kinds for a prose condition. With provider `none` every condition is `manual` with a `review_by`, the day-one state. Opt-out: the existing switches. Kill: below 50% of proposals accepted unchanged on 40. Drafting a head from a prose ask is generation, outside the port's kinds, and its acceptance is the vet. No judgment sets a ruling or a condition (I62).

**Alternatives rejected.**
- *Author every record in CUE now.* The premise overreached and the kill could not fire. Wins if: the trial reads a win for A2 or A3.
- *Hand-annotated conditions.* Failed in 30 days. Wins if: never as the only path.
- *A state machine engine for specs.* Wins if: never. Conditions are computed, not transitioned.
- *Split the decision file now.* Wins if: the conflict trigger of ADR-075 fires after AP-M1.

**Consequences.** About 400 plan titles are backfilled by tool in one main-thread batch. Adopters' plans are untouched. The labelled-line parser stays until the trial reads. A kind that cannot reach zero unparsed without rewriting keeps a counted share.

**Revisit when.**
- The syntax trial reads a win for a non-control arm: move heads kind by kind (REC-12).
- The trial ties: records keep labelled heads and the question closes.
- A second evaluator exists: the loader may move to the kit.
- More than 20% of kinds cannot reach zero unparsed.

## ADR-095: The table freeze gates on fathom's own tenancy clauses plus a per-change cost row (2026-11-12)

**Status.** Proposed 2026-11-12 (architect ruling, owner review pending). **Type.** product / architecture. Design: `docs/design/responsible-tenant.md` section 18. Plan: `docs/plans/realignment.md` (ENG-3, ENG-4). Amends ADR-049 decision 2. Conditional until a fresh tenant-clause week is read (OQ5).

**Request (2026-11-12).** Unblock the engine and the table programs. The second tenancy reading (2026-10-26) put the question on the record itself: should the freeze gate on the tenant clauses alone, with host-starved minutes reported.

**Context.** ADR-049 decision 2 forbids a new table, cache or background job until RT-M1 reads PASS. RT-M1 read FAIL on 2026-10-19 and 2026-10-26 on its availability clause. Refuse minutes were 136 to 547 a day in the first window and 140 to 265 in the second, all host-starved, mostly on the swap-volume floor. Fathom's own clauses held in both windows (2026-10-12 to 2026-10-25): no self-caused refuse minute, no exit rung, no unclean exit, peak footprint 3.47 GB under the 4 GiB mark. Shedding fell from 2,994 minutes to 307 after RT-192. No reading has been taken since.

**Decision.**
1. *Gate on what fathom controls.* The freeze lifts on the tenant clauses alone, with host-starved minutes reported next to them.
2. *Three conditions.* (a) A fresh seven-day read of the tenant clauses that starts on the deployed binary without RT-197 and runs beside the wave. RT-197 does not precede this week. (b) Each change that adds a table, cache or job carries a cost row: a cost class, an allocation ceiling, its footprint delta under shed, and the ten-times scale test that invariant I48 already asks of tools. A lint fails a change without one (ENG-3). (c) A revert trigger: a later read with a self-caused refuse minute above the bar reverts the change.
3. *A second week is the revert check.* The fresh read measures the deployed binary without RT-197; it cannot see what a later resident reload or the re-warm will spend. So a second tenant-clause week after RT-196 deploys is the check, with the footprint clause named.
4. *What it unblocks.* The graph re-warm (RT-196) and the row-level patch (RT-198), the system graph tables, the dependency plane and gate-receipt columns. It does not unblock the largest latency fix (ADR-096), which was never frozen. Stall signals need no table, because they are computed at render.
5. *Conditional record.* The amendment lands as a conditional record, and fan-out does not wait for the fresh week. The resident-only refresh-worker reload proposal remains under RT-M1, this proposed amendment and OQ5; this sequencing neither lifts the freeze nor authorizes that proposal.

**Decision models.** None applies. The clauses are measured and the cost row is a lint.

**Alternatives rejected.**
- *Keep gating on host-starved minutes too.* Blocks work on a condition fathom cannot move. Wins if: a tenant-clause week shows fathom itself causes refuse minutes.
- *Lift the freeze without a cost row.* Invites table sprawl. Wins if: never.
- *Wait for RT-M1 to pass.* It failed twice on swap that fathom does not own. Wins if: the owner answers no to OQ5, which is the default unanswered.

**Consequences.** The table count becomes a tracked number. If the owner does not answer OQ5, the engine re-warm and the table programs wait, as they do today. The change that accepts this record re-points RT-196 and RT-198 in `docs/plans/responsible-tenant.md` from RT-M1 to ENG-3 and ENG-M2. This proposal leaves those rows as they are.

**Revisit when.**
- The fresh tenant-clause week reads a self-caused refuse minute above the bar: keep the freeze.
- The post-RT-196 week reads a footprint breach: revert the change that caused it.
- The fresh read is taken on a different host than the two that held: the amendment stays conditional until a read on a matching host, and the reading says which host it used.

## ADR-096: Engine presence is the first objective: graph-backed answers arrive inside the hook deadline, and every miss is named (2026-11-12)

**Status.** Proposed 2026-11-12 (architect ruling, owner review pending). **Type.** product / architecture. Design: `docs/design/responsible-tenant.md` section 18. Plan: `docs/plans/realignment.md` (ENG-1 to ENG-11). Proposes goal G53 and principle P27. Amends ADR-041 decision 3 through the existing row RT-199 and invariant I21's evidence.

**Request (2026-11-12).** Make the engine reliable, because "an answer that arrives after the deadline is not an answer", and because every earlier bench reading was taken on a timing-out engine.

**Context.** The committed harness reading has 0% abandoned, 48.5% answered (all `verify_plan`) and pre-edit `blast_radius` declined 50 of 50 times, because a 500 ms hook cannot start a 17 to 25 second build. In the call log `blast_radius` returned an error on 57% of calls in 30 days and `obligations`, the edit loop's workhorse, was abandoned on 8.2% (1,370 of 16,654 on the edit hook). One function is 96% of the cold build. An index over constructor-scoped calls takes it under one second, identical on 25 snapshots. A package patch that equals a rebuild replaces one that differed on 13 of 24 commits. A re-warm after eviction covers the watermark moves that cause 67% of evictions. The fix has sat specified and unbuilt for seventeen days.

**Decision.**
1. *The bar, stated once.* First, RT-M15 reads PASS: at least half of hook-path graph calls answered and evictions without re-warm at most 10%. Also pre-edit `blast_radius` itself answers at least half, so the bar cannot pass on `verify_plan` alone. Then a seven-day reading on the build fleet with each hook-path tool reported apart, under 1% abandoned for every one including `obligations`, and the answered share raised toward 97% by reading. The bar is read weekly and shown on the fleet view.
2. *P27: an answer that arrives after the deadline is not an answer.*
3. *Build the specified rows.* ENG-1 (RT-195, not frozen) and ENG-2 (RT-197) are main-thread work before fan-out. ENG-11 (bound abandonment of `obligations`) runs beside them. After the freeze amendment ENG-3 and ENG-4 (RT-196, RT-199) follow, then ENG-5 (RT-M15 under scripted commit traffic), and ENG-6 (RT-198) only if RT-M15 reads under half answered. The lanes that carry them are ordered in `docs/design/parallel-lanes.md`.
4. *Report apart.* Answered, declined by name and abandoned, per tool and caller (ENG-7). Session and lane id on every call-log and hook row (ENG-9). Gate-clone verify runs recorded under the checkout they verify (ENG-10).
5. *One lookup verb on the hook path* (ENG-8). Hooks call `query_symbols`, which is off the default surface and 30% abandoned. It merges into `find_symbol` on the hook path.
6. *No new invariant.* Three of I21's four tests run against a cache with no production caller, and go with the cache. Its fourth test and I51 remain its evidence.
7. *No paid proof starts before RT-M15 passes.* Free steps (fact proofs, forward logging, readiness harnesses) start at the H0 exit.

**Decision models.** None applies. Latency and answered share are measured.

**Alternatives rejected.**
- *Accept declined hook calls as the cost of graph tools.* Every outcome reading then measures the bug. Wins if: never.
- *Wait for the freeze amendment first.* The largest fix was never frozen. Wins if: never.
- *A second store for the graph.* Violates the one-store rule of ADR-049 decision 12. Wins if: never.

**Consequences.** Outcome spend waits on RT-M15. Dead code goes: the graph cache with no production caller and its tests.

**Revisit when.**
- RT-M15 still fails after ENG-1 to ENG-6: the hook path gets only what answers in time and the reach tier of what-if verdicts is not built (ADR-093). The delta tier needs no graph and waits on CHG-8 instead (ADR-100).
- Per-RAM-class fit (RT-M10) shows the bar cannot hold on a smaller host.
- ENG-M1 reads under 1% abandoned for every tool: raise the answered bar.

## ADR-097: A channel created from now on does not push prose by default until a reading wins (2026-11-12)

**Status.** Proposed 2026-11-12 (architect ruling, owner review pending). **Type.** product / policy. Design: `docs/design/advice-delivery.md`. Plan: `docs/plans/realignment.md` (RLN) and `docs/plans/advice-delivery.md` (AD-). Proposes invariant I73 and a clause for P16. Keeps ADR-080 as the judge of pushed advice. Touches ADR-016 and ADR-036.

**Request (2026-11-12).** Decide where fathom informs the agent and where it only decides, using what the readings show.

**Context.** A first sample found 12 of 211 served rules relevant, a corrected sample 9 of 24, and the reading's verdict is that benefit cannot be judged until delivery is fixed. In the guards pilot the rule was served before the edit in 4 of 8 tasks and violated as often as control. Lossy compression and compaction carry are closed by measurement.

**Decision.**
1. *Default off.* A channel created after this record does not push prose by default without a won reading (I73). This applies to the in-band channels of ADR-093 case 2 as well. Existing channels follow ADR-080 and are not touched.
2. *Exempt, because they are proofs.* Denies on checkable rules (ADR-038), claim-moment refusals, pin lines, hazard findings and what-if verdicts.
3. *P16 gains a clause.* "Decisions are delivered by configuration. Information is pulled, or offered inside the agent's own action after a reading."
4. *ADR-080 stands.* Its holdout reading (AD-M4) reopens policy after two consecutive zero-effect readings and never auto-disables a channel.
5. *Work that follows.* Land AD-7, run AD-M1, build the holdout log (AD-20 to AD-22), read AD-M4. If AD-M4 reads zero twice, the architect's recommendation to the owner is opt-in.
6. *Obligations stay narrow.* `TestObligationsCorpusNeverWidensToIntent` is kept. Governing records reach an agent on pull, and at the edit only as checkable guards.

**Decision models.** None applies. Delivery policy is configuration and its judge is a deterministic holdout.

**Alternatives rejected.**
- *Cut pushed advice on a clock.* ADR-080 already judges it. Wins if: AD-M4 reads zero twice.
- *Turn new in-band channels on and measure after.* Repeats the pushed-advice result. Wins if: a replay reading shows a win before launch.

**Consequences.** New in-band cards ship as labs cards with replay first. Firing is never counted as helping.

**Revisit when.**
- AD-M4 reads zero effect twice in a row: policy reopens and the recommendation is opt-in.
- A labs card wins its preregistered reading: it may default on.

## ADR-098: The work plane: fathom reads and shows lane state from operator-moved files and still never schedules, assigns or acts (2026-11-12)

**Status.** Proposed 2026-11-12 (architect ruling, owner review pending). **Type.** product / scope. Design: `docs/design/fleet-picture.md`. Plan: `docs/plans/fleet-picture.md` (FLT-). Amends the dispatch non-goal, ADR-078 decision 5 and, in the open, its "Revisit when: never".

**Request (2026-11-12).** A steering view in four questions, in the order asked: the ground, progress, lanes and relations, showing what is happening across the fleet and tying it to the plan and to proof.

**Context.** No surveyed product ties fleet state to a plan and to proof. Session boards are common and none shows verified progress or overlap. The dispatch non-goal says fathom "never watches", and a lane picture watches. The first draft pulled lane state over ssh and synced issue labels, and the critique showed both break kept invariants.

**Decision.**
1. *Amend the non-goal in the open.* Fathom never schedules, retries, spawns, assigns or acts on a machine. It may read and display work state that the operator's tools record. No task tracker and no workflow engine stay as written. ADR-049 decision 4 (a view writes nothing) is the guard and is cited, not restated.
2. *Split ADR-078 decision 5.* Its "monitor" clause is amended. Scheduling, placement and host load stay refused. Lane state is not host load. It is leases, hook rows, gate receipts and git state, which are facts about work. This overrides the dispatch non-goal's "Revisit when: never", and this record says so.
3. *State is a fold over files.* Existing files plus one new lane file per machine, appended by the existing hooks, with a lane id, session id, harness, model, host label, event kind, target path and row id, and no content. The fold is computed at render over a bounded tail. A resident fold waits for the freeze amendment with its own cost row.
4. *Across machines, the operator moves files.* Invariant I14 and ADR-083 are unchanged and fathom dials nothing. It exports lane state to a local path and reads from a local path. Transport is the operator's: a synced directory (the recommendation, OQ12), git refs, or the operator's own ssh pipe. The export is content-free.
5. *Honest freshness.* Local state in under 2 seconds. Remote state as fresh as the transport, with the age of the newest row per machine shown on every panel. A daemon that is down, an unreadable file and a machine not heard from are each a named state.
6. *The board writes nothing.* No view sets a phase, a claim or an assignment. Fathom writes no issue and no label. The forge's queue is shown from a file the operator exports.
7. *Do not rebuild what harnesses ship.* Session lists, transcripts, token meters and worktree management stay with the harness and the multiplexer. The board links by lane and adds proof, intent, overlap and staleness.
8. *Build order.* Ground, progress, lanes, relations. Fix attribution (ENG-9) before any lane panel ships, because a board over a fifth of the rows would mislead. Fix the browser proof (FLT-0) before new pages land. Reuse the progress, work, sessions and operate pages, and add a lanes page and the attention list.
9. *Rendering.* New panels are projections in the console package, each a verb first (`fleet health`, `fleet lanes`, `fleet overlap`, `fleet attention`). ADR-045 keeps "pages do not move content under the reader", so the board uses notify and refresh until the kit offers a live region, which is a kit contribution with its own kit decision.
10. *Reused joins.* ADR-051's joins are reused, not rebuilt. U1 is the cost side, U5 routes lane classes to the cheapest model that proves its rows, U10 is built with the system graph, and U7 merges into the landing bundle.

**Decision models.** None applies. Every panel is computed and the stall signals stay deterministic at provider `none`.

**Alternatives rejected.**
- *Pull lane state over ssh.* Breaks I14 and ADR-083. Wins if: never.
- *Sync issue labels.* Fathom writes no issue and no label. Wins if: never.
- *A dispatch loop or kanban write-back.* Stays refused. Wins if: the owner reverses the non-goal explicitly.
- *Keep the non-goal text and build the board anyway.* Hides a reversal in code. Wins if: never.

**Consequences.** The non-goal text changes and ADR-049 decision 4 gets a test. The risk is the thin end of a tracker, and the mitigation is the text that names what stays refused.

**Revisit when.**
- A view writes a phase, a claim or an assignment: revert the view.
- The kit ships a live region: adopt it for the board.
- Threat-model answer arrives for remote and hosted channels: weigh remote transport again.

## ADR-099: The hazard engine: fathom's static work on infrastructure is value-free change and contract hazards, and the check kernel is not built now and waits on a dated yes or no (2026-11-12)

**Status.** Proposed 2026-11-12 (architect ruling, owner review pending). Amended 2026-12-23 by ADR-121 (decisions 1, 7 and 12 and the Consequences, while it stays proposed). **Type.** product / architecture. Design: `docs/design/change-hazards.md`, adopted as written. Plan: `docs/plans/change-hazards.md` (HZ-). Amends ADR-091 (adds the CDK oracle) and `iac` in `review_diff`. No revisit trigger on a record it amends has fired: this is an owner reprioritization, as the CloudFormation amendment to ADR-091 was. Re-reads ADR-092's closure budget. ADR-063 O11 is amended only if OQ3 is answered yes. ADR-092 decision 10 gains one clarifying line now (decision 12). Library roadmap: `docs/design/library-roadmap.md`.

**Request (2026-11-12).** "strengthen static analysis and policy as code on the library". Taken literally this produces a scanner, and scanners are free, mature and already in the agent's write path. The better question: what does fathom hold that a scanner does not, and what is the smallest thing that turns it into verdicts nobody else can give?

**Context.** The answer is two data assets joined: versioned provider contracts with replacement facts, and a diff of two classed fact sets. A critique killed five draft claims. Trivy's Go API carries resolvable, explicit and default on every value. `cdk diff --template` already maps the resource specification to will-replace and may-replace offline. Semgrep and Snyk ship agent hooks and Trivy ships an MCP server. Trivy expands modules statically and fathom does not, so on module-heavy code Trivy resolves more values today. No evaluator exists in fathom (the LL-M6 scorer reads a class at a rule path), and building one reverses a week-old owner decision. The CloudFormation change check exists (IF-C4) and is unmeasured. Terraform's side is specified and unbuilt (IF-13, IF-14, IF-17).

**Decision.** Reshape, narrower than the ask. Reject the policy engine and build the hazard engine.
1. *One line divides the work.* Checks that need only class, contract and change (H1 to H9) are computed in the library's implementation package and binary, where the facts already live, and the product delivers them as it delivers such findings today. A public Go API for them waits on a consumer named in writing (F99). Checks that need values (V1 to V7) belong to the owner's policy tool. Fathom keeps V checks only as bench fixtures that calibrate a kernel.
2. *The product never reads a value* (ADR-092 decision 7, I69). Hazards: H1 stateful resource replaced, H2 Terraform address renamed with no `moved` block, H3 protection attribute changed or removed, H4 `count`/`for_each` switched or key changed with no covering `moved`, H5 provability lost, H6 provider upgrade impact on attributes in use, H7 deprecated attribute in use, H8 literal on a contract-sensitive attribute, H9 sensitive value reaches an unmarked output.
3. *The fact model.* `Resource` and `Attr` with class, references as one-hop relations inside a declared read set, the contract at the bound provider version, structured blocks, and a `ChangeSet` of two fact sets by address with class transitions. Code facts are never inputs to a check. They join afterwards as ranking and scope.
4. *Verdict shape.* Violated, satisfied or unknown under strong Kleene logic. "Not applicable" is a scope outcome decided before evaluation. `all` over an empty set holds and `any` over an empty set does not, pinned in truth-table tests. `Basis` is the weakest class that decided: literal, defaulted, absent, contract or relation. Expression and unknown never decide. Absent follows per-type semantics, and absence is not a violation when an account-level default sits outside the read set, which is an unknown with that reason. Every verdict carries spans, unknowns with reasons, the check digest, the catalog digest and the read set. Relation checks conclude only in a closed read set, and an unexpanded module call makes the verdict unknown with that reason. This is ADR-093's answer contract.
5. *`iac` becomes a seventh review dimension* with `Checked` and `Reason`, so a missing catalog is a stated absence (I38). This is an output schema change with a change note. No new MCP tool.
6. *ADR-091 records `cdk diff --template`* as the independent CloudFormation replacement oracle. Replacement semantics for H1: create-only is a lower bound, conditional create-only is may-replace and maps to unknown, a type with no update handler always replaces.
7. *The check kernel* (`pkg/lang/check`, importing only `pkg/lang/iac`, rows HZ-13 to HZ-16 and HZ-18) is not built now. The owner's hedged view that scanners "should probably be part of that package" located the work in the library and handed the decision back, and it is not a written ask. Nothing would use a kernel yet: the policy tool is unbuilt and the door has had no outside importer, and waiting costs no schedule because the kernel sits after the fact rows (HZ-3, HZ-4, HZ-6) in every ordering. This is a dated refusal. OQ3 is restated as a yes or no and is read on 2027-01-31 with OQ2. It wins if the owner says yes, or the policy tool's first design names evaluation through the library, or an outside adopter asks in writing. The recommendation on a yes is the library, because class semantics without evaluation semantics are ambiguous, and the kernel then also owns the acceptance test for drafted checks (ADR-106, LIB-10). The kernel never becomes the product's evaluator: conditions, standards and named queries stay named kinds written in Go with CUE declaring the vocabulary, and no hook card runs a kernel check. The rule language, if built, is data in a closed total predicate algebra, canonical JSON with CUE as the authoring layer. Rego, CEL and CUE unification are rejected for now.
8. *Refused.* A scanner, a rule corpus, rule packs in core, code analyzers for memory and lifetime (F90), a model in the verdict path, a SARIF door (ADR-040's reasons stand), plan files in the product (I56, a plan reader exists only in the bench). The review kit ingests scanners and fathom ranks imported findings by what changed code reaches. Waivers are not fathom's (ADR-040), but the reader emits inline suppressions as facts.
9. *First uplift.* Terraform and OpenTofu with the AWS provider, the one place the thesis is unrefuted. CloudFormation is the calibrated twin. Kubernetes second, Helm third. The pre-write delta is a labs card (HZ-19) under ADR-091 decision 7.
10. *Order and stop rules.* HZ-0 to HZ-2 need no new engine and measure what exists. HZ-3 to HZ-7 are additive facts. HZ-8 to HZ-12 are the product's bet. If HZ-1 reads under its 0.85 floor against `cdk diff`, that is fixed first, and the live CloudFormation flag in `review_diff` (IF-C4) drops to advice wording until it is. If HZ-9 precision on Terraform is under 0.9, hazards get no agent surface. If HZ-17 shows Trivy decides far more at equal soundness, the kernel stays small and the advice to the policy tool is to take values from Trivy or a plan and hazards and contracts from fathom. HZ-M1 to HZ-M7 are the preregistered readings.
11. *The catalog is the moat.* Finish IF-13 and IF-6 first. Licence and publication of the catalog are the owner's call at split time (OQ4, default current licence and no publication).
12. *Placement, and one clarifying line for ADR-092 decision 10.* Computation lives in the library's implementation package and binary. Delivery lives in the product. No new public door is added. Gates are per tool: HZ-1 at 0.85 gates the live CloudFormation flag (IF-C4, whose floor nobody has read, so HZ-1 is the first reading lane of wave 1) and HZ-9 at 0.9 gates Terraform only. ADR-092 decision 10 keeps "verdicts" with the policy kit, and the library binary will emit hazards, so the record reads: a change hazard is a derived fact the library may emit, and a verdict on a caller's rule stays outside. "Scanner" means four things with four homes: hazard checks H1 to H9 (library package and binary, now for the rows that feed replay), the check kernel (the library, on a yes to OQ3), rule corpora, baselines, severity, pass or fail and waivers (outside fathom and outside the library, value checks as fixtures only) and scanner-finding import (the review kit ingests, the product ranks by reach, ADR-040 and ADR-088). Rule corpora stay outside because every rule change would otherwise become a library release and breadth would drift to the mean.
13. *The infrastructure plan (AC-X14).* IF-M2's `needs` are amended to IF-13, IF-15 and the library binary's hazard entry (LIB-7), since the plan bound it to IF-14 and IF-16, product rows that open only after HZ-9 reads 0.9. HZ-1 becomes a reading row of its own in the hazard plan (`docs/plans/change-hazards.md`): oracle `cdk diff` on template pairs, floor 0.85, needs IF-C4 only. It is the floor of the live CloudFormation flag. IF-CM3 is unchanged and still needs IF-13.
14. *A census comes first.* Whether the fleet holds Terraform or CloudFormation is unverified, and this repository is the only evidence for "none". The census (UND-1) answers it before OQ15 asks the owner for an outside adopter.

**Decision models.** None applies. The H checks are class, contract and change joins with nothing to judge. A model must not resolve an unknown or judge a security property (I62). Drafting a check from prose is generation, outside the port's kinds, and belongs to the policy tool as an authoring aid.

**Alternatives rejected.**
- *A scanner or a policy engine in core.* Free, mature scanners beat it on breadth. Wins if: never as drift toward the mean.
- *Rego as the authoring language.* Wins if: an adopter brings a corpus they will not rewrite.
- *CEL.* The strongest alternative. Wins if: a Kubernetes adopter wants admission policy expressions run locally unchanged.
- *CUE unification as the evaluator.* Breaks a non-goal and the door's closure. Wins if: over 20% of proposed checks cannot be said in the algebra.
- *A SARIF door.* Wins if: ADR-040's three reasons are answered.
- *Plan files in the product.* Wins if: I56 is amended by the owner. Not proposed.

**Consequences.** The product holds no secret because it reads no value. Breadth stays with scanners. An incumbent could close the Terraform gap in a release, and the mitigation is the catalog. Public surface grows on a door with no outside import until 2027-05-04, so surface additions are limited to what a named consumer needs. ADR-092's closure budget (80 packages against a bar of 80) is re-read and a release containing the door is tagged.

**Revisit when.**
- HZ-1 reads under 0.85 against `cdk diff`: fix it before any other hazard row.
- HZ-9 precision on Terraform reads under 0.9: no agent surface for hazards.
- HZ-17 shows Trivy decides far more at equal soundness: keep the kernel small.
- The owner answers OQ3 yes, or the policy tool's first design names evaluation through the library, or an outside adopter asks in writing: schedule HZ-13 to HZ-16 and HZ-18 and amend ADR-063 O11 and ADR-092 decision 10 in that change.
- 2027-01-31: OQ3 and OQ15 are read with OQ2. With no answer the kernel stays unbuilt and the entries that need T-IaC stay closed.
- An incumbent ships versioned replacement contracts: the catalog moat is gone, reread.

## ADR-100: Proof at the moment of change: what-if verdicts at the edit as labs cards, and a proof-carrying landing (2026-11-12)

**Status.** Proposed 2026-11-12 (architect ruling, owner review pending). **Type.** product / architecture. Vision: `docs/vision/46-proof-at-the-moment-of-change.md`. Plan: `docs/plans/realignment.md` (CHG-1 to CHG-12). Extends ADR-081, touches ADR-038 and ADR-067. The flagship.

**Request (2026-11-12).** Tied to the one-stop-shop ask: make the product something nobody else can do, at a forced channel.

**Context.** Delivery at the edit is table stakes, since scanners already ship edit hooks. What is not table stakes is what the verdict is computed from, and that it speaks only on a transition. Every part exists or is specified: conservation, the pre-edit hook, the pre-write delta card, exact-tree receipts, tests selected by reads. In the 30 days before the append-point fixes, 263 of 523 merges conflicted (247 on append points, 63 inside one function). A landing carries no proof today and the integrator re-runs identical trees.

**Decision.**
1. *At the edit.* What-if verdicts on the proposed text before it is written: a conserved surface lost, a wiring break, a replacement hazard, a duplicate of an existing symbol. Each speaks only on a transition, fits the payload cap of I35 and runs inside the 500 ms pre-edit cap. Each starts as a replay card (CHG-1) reporting eligible, fired, right and noise against the post-write signal for the same hazard. It is built only if it passes replay with lower noise (CHG-2). The infrastructure card is HZ-19 and keeps its gate. The edit half has two tiers (CHG-1, CHG-2). The delta tier is an internal fact delta for the code card kinds, starting with a removed exported symbol or route. It needs no graph, so it does not wait on engine presence, and it waits on the hook prerequisites (CHG-8) and a replay card per verdict. The reach tier needs the graph, and the rule that no what-if verdict can be trusted at the edit before RT-M15 reads PASS applies to this tier only.
2. *At the landing.* A lane's push carries a bundle: an exact-tree gate receipt, verify verdicts, the affected-test set and its overlap with what main reaches. The integrator accepts in seconds and CI samples full runs as the outside oracle. A sampled run that disagrees with a bundle is an incident (CHG-5, CHG-6). ADR-081 is extended and exact-tree acceptance turns on.
3. *Overlap forecast.* Used to order merges. PG-3 owns it and the fleet view renders it (CHG-7). F82's replay found 63 same-function conflicts.
4. *Tests.* A suspect set on a red test, and shell unwrap so wrapped test runs are seen (83% unseen in the baseline) (CHG-3). Strength floors for agent-written tests through attested results, with fathom running nothing (CHG-4). ADR-067: attested execution evidence becomes an input to `wired`, because static reach was wrong both ways in CV-M13. ADR-090 is unchanged until TQ-M8 reads PASS.
5. *Landing needs no harness parity.* Only the edit half does.
6. *Hook prerequisites (CHG-8).* A cold-latency reading per dialect inside the hook budget with no daemon (E21, a reading that runs in wave 1), and rebuilding the proposed file from the edit fragments for every harness's edit forms (E20, entered in the hooks lane after BEN-4 and ahead of FLT-3). Every what-if card needs them.
7. *Guardrail deletion (CHG-9).* A conserved surface: a uniquely named gate item in a non-test file can be an inventory item, and deleting it is a loss unless a prior row declares it, with a declaration inside the change reported self-declared (I45, ADR-105). Entry: a replay card over history shows deletions are rare and mostly declared. Limits found in the code: test files are skipped, configured items carry no detail so a weakening in place is invisible, items are deduplicated by key, and whether a job is required lives in branch settings outside the read set.
8. *Rules compiled once (CHG-10 to CHG-12).* First a reading of served prose rules ranked by firings, then the tenancy lint's checks as rule data, then a rule drafted from one incident, under the acceptance rule of ADR-106. A person accepts every rule and fathom never writes the file.
9. *Stop rule.* A what-if verdict that fails replay is not built. Denies on checkable rules stay under ADR-038 and are exempt from ADR-097.

**Decision models.** None applies. Each verdict is computed from facts and contracts.

**Alternatives rejected.**
- *Inform with prose at the edit.* Case 4 of ADR-093. Wins if: a replay reading shows a win.
- *Re-run the identical tree at every landing.* Costs minutes per landing for no new information. Wins if: a sampled run disagrees with a bundle often enough to void the bundle.
- *A merge queue first.* Wins if: a CI-gated merge queue exists (ADR-090's own wins-if), which is the path to a lighter lane gate.

**Consequences.** Replay logging must exist before any card can be judged. The landing half depends on gate receipts being turned on, and they are built and off.

**Revisit when.**
- Fewer than two what-if verdicts pass replay inside the pre-edit deadline: the edit half is not built.
- A replay card over history shows guardrail deletions are common and mostly undeclared, or the opposite: CHG-9 is reread.
- A sampled CI run disagrees with a bundle: incident, and reread CHG-6.
- TQ-M8 reads PASS: lighten the lane gate.

## ADR-101: One proof program: capability cards, three proofs in order, proof liveness (2026-11-12)

**Status.** Proposed 2026-11-12 (architect ruling, owner review pending). **Type.** process / architecture. Design: `docs/design/proof-program.md`. Plan: `docs/plans/proof-program.md` (BEN-). Proposes invariant I74. Merges the programs of ADR-031 to ADR-034 and ADR-082 into one, and keeps ADR-080 and ADR-085.

**Request (2026-11-12).** Prove each capability alone, then together, then tune, and never let proof go stale.

**Context.** The free layers are excellent. The paid layer has not produced a number anyone could tune by: the scenario ledger holds 893 rows and about $486 of spend, with no row showing fathom ahead of grep on the registered criterion and about $183 on rows flagged with an instrument defect. 660 of 893 rows have two trials, the model is recorded as an alias, and in the first round the wired arm ran with no tools connected. The comparison is too coarse (all of fathom against grep) and the engine contaminated the readings. Delivery cannot be replayed from what is logged today. A reading carries no fingerprint of what it measured. Bench code is about 120,000 lines with tests across six commands, and about 310 open plan rows are readings, most runnable and unassigned.

**Decision.**
1. *The unit is a capability card.* A CUE record with surface keys, the claim in one sentence, the stratum where an effect is predicted, the stratum where none is, and three proofs. A shipped surface with no card fails a closure check.
2. *Three proofs, each gating the next.* Fact proof (is the answer right, $0, an outside oracle on a pinned corpus and a holdout). Delivery proof (does it reach the agent in time and get acted on, against the base rate with the capability held out, by forward logging). Outcome proof (does the task end better, paid and paired). No outcome spend is approved for a card whose delivery proof is under its bar.
3. *Outcomes in order of how well determinism can move them.* False-done, collateral damage, task success, tokens to green and cost per success, minutes per landing. Outcome proof is an ablation inside the wired arm. The whole-product comparison against an agent with grep stays as one headline arm per release.
4. *Proof liveness (I74).* Every reading is a record with an input fingerprint: corpus digest, fathom commit, extractor epoch, harness and model pins, and the reach set. It derives live, stale or void. A release note or guide may not state a claim whose reading is stale. This is certificate liveness (I43) applied to every number fathom publishes.
5. *One program.* The strengths bench, bench prep, feature labs, the context bench and the review bench merge into one command outside the product binary with one driver, one ledger and a unique key per cell. The home bench stops being a source of claims. The ambient A/B, if the owner agrees (OQ6), is succeeded by ADR-080's deterministic holdouts.
6. *Readiness before spend.* No paid cell runs until the scripted harnesses pass: null, oracle, wrong patch, flake, scripted wired and scripted grep. Paid steps need a wire stamp on every cell, those harnesses, RT-M15 passing, a signed preregistration and an approved spend row. A reading that never calls the daemon is excused from RT-M15 and from the wire stamp, and only from those (AC-X13, ADR-105). Budgets are per card, approved by row, with the cap in the driver. The first paid dollar goes to false-done on tasks with rows that are false by construction.
7. *Together, then tuning.* With three cards at outcome proof, one combined run (all on, all off, all minus each card that cleared the noise floor). A full factorial is refused on cost. Every knob is data with the reading that set it. Tune on a development split, confirm once on held-out data, and a second read of a held-out split demotes it.
8. *The flywheel.* An observation closes with a verdict, a fix carries its own red-to-green commit, the card's stale readings re-run and the card's condition updates on the fleet view.
9. *Reading lanes.* The open measurement rows are staffed as lanes that run one preregistered measurement and file it with its verdict line.
10. *Kept practices.* Preregistration, oracles fathom does not own, no model judge on any primary metric, published nulls, no pilot cited before its second reading, an incomplete run never reports a win, firing never counted as helping, and a zero-effect holdout reopens policy without auto-disabling (ADR-080). A feature map becomes the `capability` kind (ADR-094). A secondary grader on the understanding bench (off by default, valid only at an agreement of 0.6 or better with person labels) is the one model site.
11. *Two public benchmarks on ground fathom does not own.* BEN-10 is hazard replay: public history labelled by a plan, with arms for fathom, scanners and a model reviewer, labels published with the bias of synthesized state stated. Entry: HZ-9 reads 0.9 and the subject bank (BEN-5, which gets a lane). BEN-11 is a reading benchmark: a model's reading of a config or infrastructure file graded against the tool's own evaluator, under three rules (preregistered questions an agent needs, native-tier oracles only, no oracle written by fathom's authors). Entry: BEN-5, the paid gate and the library's fixtures (LIB-14). The model arms of both never call the daemon and so use the clause of decision 6.
12. *Cards and measures sharpened.* The what-if card splits into a delta-tier card and a reach-tier card, both waiting on CHG-8. Guardrail deletion (CHG-9) and the lifetime rows (RL-M0 to RL-M2, ADR-107) get cards with their own readings. The thesis arm adds conceptual questions with a hand key beside enumerate-all questions. The review family reports the same model with and without the evidence pack. The advice card reports the share of prose firings compiled to checks. BEN-9 and FCT-8 gain the catalog digest and version binding on a hazard fact, so liveness covers it.

**Decision models.** One site: a secondary grader on the understanding bench. With provider `none` the primary anchor match stands alone. Opt-out: off by default. Kill: agreement under 0.6 with person labels. No model judge on any primary metric.

**Alternatives rejected.**
- *All of fathom against grep as the only comparison.* A null does not say which part failed. Wins if: never as the only comparison.
- *A full factorial.* Refused on cost. Wins if: the power table prices it affordably.
- *Replay delivery from old logs.* Hook rows do not record the cited target and the hook log keeps about a week. Wins if: old sessions carry enough for a card, and then it is labelled replay.
- *More approvals instead of readiness harnesses.* Wins if: never, the harnesses are deterministic and cheap.

**Consequences.** Three things must be built before delivery proof exists: the deterministic holdout log, the cited target on every hook row, and an archive for the hook log. Stale readings re-run in the gate when free and queue with a cost estimate when paid.

**Revisit when.**
- A card's delivery proof reads under its bar: no outcome spend for that card.
- False-done reads null on the PLAN family with adequate power: re-examine the proof position (ADR-093).
- A paired power table shows the budget cannot reach any card's effect size: reduce to fact and delivery proof only.

## ADR-102: Every harness that builds fathom is measured (2026-11-12)

**Status.** Proposed 2026-11-12 (architect ruling, owner review pending). **Type.** process. Plan: `docs/plans/proof-program.md` (BEN-) and `docs/plans/realignment.md` (WIR). Amends ADR-029 decision 6.

**Request (2026-11-12).** Wire the product into every harness that builds it, and prove it, with the build fleet's own cost in view.

**Context.** ADR-029 decision 6 keeps measurement to one harness. The build fleet uses two. A second harness has 8 hand-pasted hook entries and 16 of 28 capabilities absent. One harness's demotion clock expired and the page still prints tier A. No reading can say fathom was wired without a wire stamp.

**Decision.**
1. *Every harness that builds fathom gets* a wire stamp per session, a cost reading and a bench arm. An absent capability is named in the descriptor.
2. *The harness matrix is rendered, not typed.* The tier a page prints follows the demotion clock.
3. *Cost per proven row per harness and model* (ADR-051's scorecard, U5) routes lane classes to the cheapest model that proves its rows.
4. *The managed daemon and Linux.* The managed daemon is macOS only while cloud lanes run Linux, and CI is the only Linux witness. A service unit, a Linux reading and required CI are rows in existing programs (PG-8 of `docs/plans/realignment.md`), not a new program.
5. *Security rows.* Release archives carry a build-provenance attestation from the release workflow, and a stranger has not yet read one. The full endpoint exposes writes and model spend with no auth. `ingest`, `compile_layer`, `remove_service` and `rename_service` leave the unauthenticated endpoint and stay as CLI verbs. The attestation reading and the endpoint change are rows in the wiring program (WIR-6, WIR-7).

**Decision models.** None applies. A stamp is a recorded fact and the matrix is rendered.

**Alternatives rejected.**
- *Keep measurement to one harness.* A harness with 16 of 28 capabilities absent is measured by guess. Wins if: only one harness builds fathom.
- *Wire both harnesses by hand.* Drifts. Wins if: never.

**Consequences.** Every bench cell names the harness and the capabilities present. Single-harness readings are labelled as such.

**Revisit when.**
- Only one harness builds fathom: decision 6 of ADR-029 applies again.
- A harness ships a feature that makes a capability card redundant: close the card and say so.

## ADR-103: Ruling classes: what the architect records, what waits for the owner (2026-11-12)

**Status.** Proposed 2026-11-12 (architect ruling, owner review pending). **Type.** process / policy. Plan: `docs/plans/realignment.md` (RLN). Revisits `docs/intent/autonomy.md` by reference. That file is not edited while this record is proposed. The change that accepts it edits the file. Its revisit trigger has fired: a CI runner and outside lanes exist (OQ9).

**Request (2026-11-12).** The owner asked the architect to decide, and will inspect before acceptance.

**Context.** Readings are the bottleneck and rulings second. About 310 of 903 open plan rows are measurements, about 67 of those name the owner, a ruling or spend, and the rest can be run today with nobody assigned. On the queue, 4 of 108 items wait on a ruling. Separately, nine goals are past review with no verdict and 22 questions are open. Scheduled readings pass unread: the intent-practice readings are due 2026-11-17 and a lifecycle reading 2026-12-15.

**Decision.**
1. *Class A: recorded by the architect, reversible by the owner.* A reading's verdict against its preregistered bar, a goal review, and a cut whose kill fired. Each is a record the owner can reverse.
2. *Class B: a weekly batch of typed questions.* Each has a recommendation and a default that applies after seven days.
3. *Class C: owner only.* Spend above a cap, licence, publication and anything irreversible.
4. *The weekly batch lists every Class A ruling made that week,* so drift is visible.
5. *ReviewDue* is a condition on every goal, reading and record, shown on the attention list (ADR-094).
6. *An `ask` record kind* holds the raw words, the uplifted ask and links to what it spawned. This realignment's eleven asks are filed first.
7. *Reading lanes* are a lane class from the first wave (ADR-101).
8. *Branch protection.* A protected main with required CI and a second integrator are proposed, with the second integrator not yet needed (OQ9, default classes adopted and main unprotected).

**Decision models.** None applies. The classes are process.

**Alternatives rejected.**
- *Every ruling waits for the owner.* Leaves 22 questions and nine reviews open. Wins if: the owner reverses a Class A ruling often enough to show drift.
- *Architect decides everything.* Class C stays owner-only: spend, licence, publication and irreversibility. Wins if: never.

**Consequences.** Delegated rulings may drift from what the owner wants, and the mitigation is that each is reversible and listed weekly. `docs/intent/autonomy.md` needs an edit by the change that accepts this record.

**Revisit when.**
- The owner reverses more than a few Class A rulings in one batch: tighten Class A.
- A second contributor arrives and needs a contributor guide: extend the ladder.
- A protected main with required CI is adopted: update the autonomy file again.

## ADR-104: Subtraction has the rank of a build program: cuts where a kill fired, owner-reviewed preference cuts, parks, and a kept list (2026-11-12)

**Status.** Proposed 2026-11-12 (architect ruling, owner review pending). **Type.** product / scope. Plan: `docs/plans/realignment.md` (CUT). Proposes principle P26 and retires invariant I5 with ADR-006. Amends ADR-006, ADR-071, ADR-042, ADR-056, ADR-073, ADR-023, ADR-028 and goals past review.

**Request (2026-11-12).** Revisit rejected and deferred ideas, combine backlog items into better ones, and say what to remove.

**Context.** About 496,000 non-test Go lines exist after five months, 144,000 of them in one `package main`. Several kills have fired and the code remains.

**Decision.**
1. *Cuts where a kill fired* (each with a `gone:` row and a reopening condition). Readouts' lossy lean rules, read-outline as a lossy view, saved raw output and dedupe view (RO-M0 CUT at 0.535% against 4%, RO-M19 STOP at 0.40% against 1%). Carry-across at compaction (CA-M1 STOP, 0.5 re-reads against 2). The `route` and `rank_within_tier` decision sites (45.7% right at 0.9 confidence, minus 0.19 paired mean). `internal/concern`, `internal/graph`, `internal/lookup`, `internal/journal`, `internal/resultcache`, `internal/scenariobenchwired` and the cached call graph with no production caller (no product importer). `gen-status-cue` and the `gen-claude-md` alias. Designs for work already cut are marked retired. The home bench as a source of claims. The legacy single-file friction log after its entries are split.
2. *Preference cuts, for the owner (OQ6, default stay frozen).* Assess lanes (ADR-046) and the hidden `assess` and `research` verbs, frozen "until an owner pull" with readings never run. Goal G2, the ambient A/B and its verbs `arm`, `rate`, `retro` and `flywheel`, with zero admissible treatment units since August. Law 12 stays.
3. *Parked, with the clock or trigger named.* Index snapshots (reopen on a named team consumer), incident maps and telemetry links stage B (until a consumer is named), concern-fact waves 3 and 4 and the platform rows (kill 2027-01-31), portable receipts waves 3 to 5, Claude Code mods phases 2 to 4 (kill 2027-01-31), and the old `ask` spine (kill 2027-01-31). `cmd/fathom` as one package is parked, since verbs register per file and a split would unbind 563 claimed rows.
4. *Smaller amendments.* PG-9 (library and catalogs) leaves the main roadmap for the library roadmap (`docs/design/library-roadmap.md`), and the product-side rows (the spec-tool check as packaging, LIB-6) move to PG-8. The register entry for a product reader of the library through the public door (SP-D2) stays a register entry, since hazards are called directly and the door has other readers. UND-4 decides whether the config drift analyzer, which only its own test imports, is wired under fleet standards or cut here. ADR-006 retires to historical and `internal/concern` is deleted (55 of 58 tools exempt, no product importer), and I5 retires with it. ADR-042, ADR-056 and ADR-073 keep the port and withdraw the `route` and `rank_within_tier` sites, with one record for the futures behind the unrun kill screen. ADR-071's lossy track is withdrawn. ADR-023 gains a committed-baseline regression gate. ADR-028 is kept and the operator guidance that sends agents to a removed docs reader is fixed. ADR-052 has no change now, and a permissive licence is decided at split time. ADR-068 waves 3 to 5 follow their own consumer gates. ADR-069 decisions 11, 12, 14 and 15 stay parked. Invariant I21's evidence is repointed (ADR-096) and I58 is re-read.
5. *Surface.* The 8-tool default surface and law 4 are kept. Eleven extended tools with zero or near-zero calls in 30 days leave the extended surface and stay as CLI: `outline`, `find_callers`, `repo_map`, `references`, `pack_context`, `localize`, `test_impact`, `staleness_report`, `findings_near`, `rename_service`, `cross_repo_callers`. Each returns on off-surface demand (SR-M3 has been open for 45 days). `pkg/platform` leaves the compatibility surface and `pkg/client` is a door or not a promise. Console pages with no views in the 30-day log are cut (FLT-9).
6. *Goals past review.* G3's bet closes (4 of 20 units) and the threads stay. G4 closes. G7 waves 1 and 2 are removed as met in August. G9 closes with its FAIL recorded, succeeded by the proof program. G11 merges into the answer contract and G12 closes. G13 merges into the fleet picture. G14 is kept and re-scoped. G2 is under decision 2. The architect may record these verdicts under ADR-103 (OQ7, default recorded as architect rulings, reversible).
7. *P26: one rule, one source.* A number or a list in prose is rendered or tested. Hand-typed numbers in README, overview and early-tester notes are fixed (README says 37 and 63 where the board says 45 and 74). Minutes per gated landing, lines in `package main` and every count in README or a guide become tested numbers once measured.
8. *Each build program names what it deletes.* Lines per wave is a tracked number.
9. *Kept, so nobody cuts it by accident.* Done means proven and wired (ADR-018 with its 2026-09-28 amendment). The honesty floor (ADR-027, I38). Pure Go, one binary, one embedded store, no second store (ADR-020, ADR-025, ADR-066, ADR-049 decision 12). The non-goals on connectors, with the clause that operator-placed files are the only door for outside facts, and on CUE as an engine, chat, a hosted backend, a token dashboard, grep blocking, a separate spec repository, a transformation engine and the Node toolchain. The 8-tool default surface (ADR-053). The decision port, default none, consented and killable (ADR-073). Preregistration, oracles fathom does not own, published nulls (ADR-031, ADR-033, ADR-085). Fathom never acts on what it does not own (law 15, I63, ADR-060, ADR-089). Org-agnostic, loopback, no downloads (ADR-011, ADR-083, I56). The tenancy ladder (ADR-047). The public door pattern (ADR-092) and the kit boundaries (ADR-063). ADR-051's joins. Continuity threads. The invariants I8, I17, I59, I43, I44, I45, I57, I62, I63 (proof spine) and I10, I14, I56, I64, I66 (trust boundary).

**Decision models.** None applies. Each cut is computed from a fired kill or is a scope call.

**Alternatives rejected.**
- *Withdraw index snapshots and fold threads into lanes.* The first stays parked as its own kill prescribes, and the second was a preference with no fired kill. Wins if: a named consumer or a reading says otherwise.
- *Split the 144,000-line command package before fan-out.* Verbs already register per file and the split unbinds 563 claimed rows. Wins if: future F98's trigger fires.
- *Cut on a calendar.* Wins if: never. Every cut says whether a kill fired or it is preference.

**Consequences.** Git keeps history, so nothing is archived. A `gone:` row proves each deletion. Preference cuts wait on the owner and do not hold up fan-out.

**Revisit when.**
- A parked item's named consumer appears or its clock arrives.
- An extended tool cut returns on off-surface demand.
- The owner answers OQ6: cut or keep the preference items.

## ADR-105: The win ladder: every loss of deterministic backing gets a path, a measurement and a date, and a paired or hybrid source never raises an evidence class (2026-11-12)

**Status.** Proposed 2026-11-12 (architect ruling, owner review pending). **Type.** product / architecture. Design: `docs/design/beyond-determinism.md`. Plans: `docs/plans/realignment.md` (CHG-8 to CHG-12, FCT-10, FCT-11) and `docs/plans/proof-program.md` (BEN-10, BEN-11). Proposes invariant I77. Amends ADR-093 (decision 4 gains three evidence classes), ADR-101 (decision 6 gains one clause on the paid gate) and ADR-100 (conservation may read guardrail items). Adds vision decision V-D14.

**Request (2026-11-12).** The owner asked what to do where deterministic backing does not win today, with a ladder of paths: make it deterministic, make it hybrid, pair with another tool, or refuse with a wins-if and a date. The architect reframed it: which of the losses listed in vision 46 section 4 can be turned into a win, how would each be proven, and which have a consumer today?

**Context.** Every measured model judgment inside fathom missed its bar: routing was right 45.7% of the time at a stated confidence of 0.9 or more, reranking read a paired mean of -0.19, and on five real questions the model table was right once at 1.39 times the context. The one model use that works is batch authoring behind a deterministic gate: the layer compiler cost $27.50 for 4,025 claims and its gate rejected 56% of what the model proposed. Pairing is half built and unread: six foreign coverage formats parse and have no reading (TQ-M3), `review_diff` takes Go profiles only, and `mutation-killed` tops the strength ladder with nothing corroborating it at ingest. The sixteen targets are V-N1 to V-N10 of vision 46 and the policy review's A-N1 to A-N6, where V-N10 has two halves (rule breadth is A-N1, value resolution is A-N2).

**Decision.**
1. *Targets, not refusals (BY-L1).* Each of the fifteen targets (V-N10 counts as its two halves, A-N1 and A-N2) gets a path, a measurement that proves the win, and either a scheduled row or a trigger. A refusal needs a reason, a wins-if and a date. Counted honestly: ten targets have scheduled work, one is refused with a wins-if (V-N5, lossy output compression), and four wait on a trigger (V-N8, A-N1 which is the first half of V-N10, A-N4 and A-N6). Three of those four name T-IaC.
2. *T-IaC is the trigger for infrastructure register entries.* It holds when a fleet repository has Terraform or CloudFormation, or the owner's policy tool imports the library, or an outside adopter is named in writing. A census of the fleet (UND-1, file presence slice) comes before the owner is asked. OQ15 asks for the outside adopter, and an entry that names a second condition still needs it.
3. *The weakest evidence class wins (BY-L2, I77).* A paired or hybrid source can lower the evidence class of an answer and never raise it. ADR-093's answer contract gains three classes (AC-X11): `declared context` (a declared or placed baseline, or a list a person keeps, such as stateful types), `attested` (a producer, a commit and an age) and `accepted draft` (a drafted check with its receipt, ADR-106). This is a compatibility surface change and takes a change note.
4. *A model never resolves an unknown, writes a verdict, sets a status or extends a fact list at run time (BY-L3).* It may draft, rank inside a tier, or phrase a cited set. This is I62 and ADR-056 rule R7, kept.
5. *Two drafters, no judge (BY-L5).* At run time the caller is the model: fathom scaffolds the agent that is already there with a cited set, the unknowns and a bounded question. For batch authoring the drafter is the layer compiler's pipeline, which exists, is pinned and priced. Both end at the acceptance rule of ADR-106. The decision port gains no kind and no judged site, and F53 is untouched.
6. *Oracle before input (BY-L6).* An outside source grades fathom on the bench before the product ingests it. A plan grades plan-free hazards, a SCIP index grades call extraction, runtime edges grade static links.
7. *No new store and no fetch (BY-L7).* A paired input is a file the operator placed, with a producer, a commit and a time. It enters through an envelope that exists (attested test results, the review kit outbox, catalogs) or is read at request time. This is I56 and ADR-051 decision 1, kept.
8. *Win first where a consumer exists (BY-L8).* A path with no consumer today is a register entry with a trigger, a `[-]` row with `disposition: deferred` and a `trigger:`, and not a roadmap row. Clause 5 of ADR-093's admission test is applied row by row, old rows and new ones alike. A row marked FUTURE is a register entry.
9. *The paid gate gains one clause (AC-X13).* A reading that never calls the daemon is excused from RT-M15 and from the wire stamp, and only from those. It still needs the readiness harnesses, a signed preregistration and an approved spend row. This covers the model arms of BEN-10 and BEN-11.
10. *Guardrail deletion is a conserved surface (AC-X15, CHG-9).* Conservation takes repository-configured patterns, so a uniquely named gate item in a non-test file (a pipeline job, a hook entry, a lint rule) can be an inventory item. Deleting it is a loss unless a prior row declares it, and a declaration added inside the change is reported self-declared (I45, cited and not changed). Only deletion is proposed. Additions such as a new skip are not conservation, and a list of bad-on-sight patterns is a rule corpus that ADR-069 decision 5 gives the review kit. It enters as ENTRY behind a replay card showing deletions are rare and mostly declared. Resource addresses as inventory keys enter only on T-IaC.
11. *Test the thesis on ground fathom does not own, in this order.* The public hazard benchmark with scanner and model arms (BEN-10), the reading benchmark under three rules (BEN-11: preregistered questions an agent needs, native-tier oracles only, no oracle written by fathom's authors), the meaning-search arm on conceptual questions (UND-M2), review with and without the evidence pack, and accepted rules against fixture-tested rules (CHG-10). Each can lose and each is published either way.
12. *Pairings are finished on the rows that own them.* TQ-M3 is read now (FCT-10), the mutation join and a JUnit reader for attested results go to CHG-4, foreign coverage in `review_diff` and attested analyzer and runtime output to FCT-6, a doctor row for an absent indexer to FCT-1, a `referenced` criterion for configuration symbols to FCT-11 (never satisfies `wired`, I57).
13. *Re-reads.* 2027-01-31 for V-N4 with OQ3, OQ15 and OQ2. 2027-03-31 for V-N1 to V-N3, V-N6, V-N7, A-N1, A-N6 and the four standing refusals below. 2027-06-30 for A-N3. A-N2 is re-read after the decidability reading.
14. *Not amended now.* ADR-063 O11 changes only on a yes to OQ3, and I56 only when an attested plan summary leaves the bench. Kept and cited as constraints: ADR-038's refusal of a model judge at the edit, ADR-040, ADR-044 with I45, ADR-067 decision 12, ADR-069 decisions 2 and 5, ADR-080, ADR-092 decisions 7 and 8, F53, F90, F97, F99, I57, I62.

**Decision models.** None applies as a new site. The ladder adds no kind and no judged site to the decision port, and F53 is untouched. Drafting a rule or a record from prose is generation, outside the port's kinds, and ends at ADR-106. With provider `none` nothing here changes. Opt-out: not applicable. Kill: not applicable, because no judged site exists.

**Alternatives rejected.**
- *A new decision-port kind for drafting.* The session agent drafts single rules and fathom admits them. Wins if: RL-8's first rule is accepted and the firing ranking shows a class of prose rules of one kind. Then caller drafts and compiler drafts are compared on the same rules.
- *A model resolving an unknown value.* Wins if: a held-out reading against plan values shows the guess right at 0.99 or better, and then only as a labelled hint beside the unknown. Re-read 2027-03-31.
- *A model reading provider source to guess replacement.* Wins if: its guess beats the conditional-unknown floor at equal precision on replay. Re-read 2027-03-31.
- *Prose explanations of hazards.* Wins if: an ADR-080 holdout shows fewer undeclared replacements with the prose than with the finding alone. Re-read 2027-03-31.
- *A cached model judgment that decides a verdict.* Wins if: never. It is I62.
- *Lossy rewriting of tool output.* Wins if: a harness exposes a result-rewrite hook and a lossless fold (repeated frames, templated log lines) reads no accuracy loss. Re-read 2027-01-31.

**Consequences.** Every loss on the two lists has an owner row or a dated trigger. The register can become a graveyard nobody re-reads, so every entry names its trigger and OQ3 and OQ15 are read on 2027-01-31. A self-declared loss is not waved through, because I45 already refuses to excuse it. Fifteen targets can dilute the core, so the readings that start now (TQ-M3, the firing ranking, the cold-latency reading, the census) come before any build row. The answer contract change needs a change note.

**Revisit when.**
- The acceptance rule never gets an instance because incidents with a clear causing commit are rare: V-N4 stays on path 1 and the holdouts, recorded 2027-01-31.
- A powered null on a public benchmark arm (BEN-10 or BEN-11): that claim is withdrawn in public.
- A wins-if above is met on 2027-03-31: reopen that refusal.
- The owner answers OQ15: the register entries that name T-IaC open, each against its own second condition.

## ADR-106: The acceptance rule for drafted checks: fidelity to outside labels, strength against derived mutants, and a person's acceptance, and a draft with no outside label is advice (2026-11-12)

**Status.** Proposed 2026-11-12 (architect ruling, owner review pending). **Type.** product / architecture. Design: `docs/design/beyond-determinism.md`. Plan: `docs/plans/realignment.md` (CHG-10 to CHG-12). Proposes invariant I76. ADR-073 gains no kind. F53 is untouched.

**Request (2026-11-12).** The owner's example of a hybrid was a check drafted once by a model and proven forever. The architect reframed it: what must be true before a drafted check may be used, so that a model's wrong guess cannot become a rule fathom serves?

**Context.** Nothing proves a draft today. There are four guard check kinds, which take no arguments beyond scopes, and five layer rule kinds, and seven rules are enforced in this repository. Deterministic proposers exist and end at a person editing a file: `intent adr-rules`, `intent export --guard` and `findings candidates`. `rules replay` runs three layer rule kinds over a Go import graph and replays no guard check. This repository's 200-commit replay caught nothing, so history holds no known-bad commit for those rules, and no mutant deriver exists for rule kinds. No published number says how accurate a model-drafted rule is.

**Decision.**
1. *The rule (I76).* A drafted check is never served before it passes this rule. Three things must hold before use. Fidelity: it agrees with labels fathom did not derive and the drafter did not write. Those are a public labelled set, the commit that caused an incident, or examples a person confirmed, with a stated minimum count. Replay over history is not a label and only measures noise. Strength: every mutant derived from the check is killed with the predicted transition. Strength alone proves that each clause matters, and a misread sentence kills its own mutants. Acceptance: a person accepts the rule and writes it into the repository, and fathom never writes that file. The test is a precondition for the person's decision and never a replacement.
2. *Advice and gating.* A draft with no outside label is advice and cannot gate. So is a draft whose kind has no mutant deriver yet. The receipt binds the draft, label and catalog digests and reads stale when one moves. An accepted draft carries the evidence class `accepted draft` (ADR-105).
3. *Path 1 first (CHG-10).* A reading ranks the served prose rules by firings and records what the proposers that exist already offer for each. Its kill: fewer than five of the top twenty map to a kind that exists or that a lane could write. Then RL-9 restates this repository's tenancy lint checks as rule data, syntactic first, since typed versions are gate-only under ADR-038. Then RL-8: a rule drafted from one incident. A person accepts every rule.
4. *The first instance needs two more rows.* CHG-11 widens rule replay from Go import rules as far as the first rule's kind needs, and the rule must fire on the causing commit with the replay's noise reported. CHG-12 derives mutants for that kind, and every derived mutant must be killed with its predicted transition. Until CHG-12 exists an accepted rule is advice and cannot gate.
5. *Two drafters, no judge (ADR-105 decision 5).* At run time the caller drafts from a scaffold of cited rows. For batch authoring the layer compiler's pipeline drafts. Both end here.
6. *The infrastructure instance* needs the check kernel and waits on OQ3. Public labelled sets exist for it.

**Decision models.** None applies as a judged site. Drafting a check from an incident or a review comment is generation, outside the port's kinds (ADR-073 gains no kind), and its acceptance is the three-part rule, never a model. With provider `none` no draft is produced and the proposers that exist stay. Opt-out: drafting is the caller's act and fathom has no switch to turn off. Kill: held-out accuracy at or below shipped prose-to-rule tools or a model at query time, with cost per evaluation and the same answer twice reported.

**Alternatives rejected.**
- *Accept on replay alone.* Replay measures noise and not correctness. Wins if: never.
- *A model judge of drafts.* ADR-038 refuses a model judge at the edit and I62 keeps models off the verdict path. Wins if: never.
- *A compiler pack for batch drafts now.* Wins if: RL-8's first rule is accepted and the firing ranking shows a class of prose rules of one kind. Then caller drafts and compiler drafts are compared on the same rules.
- *Fathom writes the accepted rule into the repository.* Fathom never acts on what it does not own (I63). Wins if: never.

**Consequences.** The rule is a plan and not a result until CHG-11 and CHG-12 exist. A check that is wrong in a way no label covers can still pass, so a check with no outside label cannot gate, a person decides, and adjudicated disagreements become labels. The rule may never get an instance because incidents with a clear causing commit are rare.

**Revisit when.**
- No incident with a clear causing commit by 2027-01-31: V-N4 stays on path 1 and the holdouts, recorded that day.
- The CHG-10 reading hits its kill: the port of the tenancy lint is not built.
- RL-8's first rule is accepted and one kind dominates the firing ranking: compare caller and compiler drafts.
- The kernel is built (OQ3 yes): the infrastructure instance is scheduled against this rule.

## ADR-107: Whole-program resource evidence for Go: lifetime site facts, leak-detector coverage, growth and bound hazards and acquire-release pairing, with F90 amended for those two checks only (2026-11-12)

**Status.** Proposed 2026-11-12 (architect ruling, owner review pending). **Type.** product / scope. Design: `docs/design/library-roadmap.md` (LP-5), `docs/design/beyond-determinism.md` (A-N3). Plan: `docs/plans/realignment.md`. Amends the rejection in future F90 ("a general best-practice linter") and the refusal of code analyzers in `docs/design/change-hazards.md` (N3 and D12), for RL-3 and RL-4 only.

**Request (2026-11-12).** The owner noticed that change hazards were the only library capability proposed and asked about best practices, memory, connections, files, goroutines, locks, cloud resources, Kubernetes requests and limits, cost waste and anti-patterns. The architect found the earlier refusal of code analyzers too blunt.

**Context.** F90 rejects a general best-practice linter and names fathom's lane as cross-file and cross-repo evidence, with dead code, architecture conformance and risk as examples. Whole-program resource evidence fits that description but is not among the examples. Fathom already built the first instance by hand: its own gate runs a tenancy lint that flags bare `go` statements, package-level maps, commands started without a context, a background context on request paths and whole reads in handlers, with an allowlist that may only shrink. That is RL-4 written for one repository, and it is the bar a computed version must beat on this repository's history. No leak detector is in use in the fleet today, and the common linters are per type and per function.

**Decision.**
1. *Three tiers.* Ingest and grade what analyzers and runtimes already report, for every language (RL-1, RL-6 through FCT-6). Compute where a typed whole-program graph and reach decide the answer, for Go first. Compile once the project rules the agent drafts and fathom admits (ADR-106).
2. *The amendment is narrow.* F90's rejection, N3 and D12 are amended for RL-3 (acquire and release pairing across functions, three-valued) and RL-4 (growth and bound hazards: a request-reachable insert into a long-lived container that nothing deletes from, a request-reachable spawn with no visible bound, a `defer` or timer made in a loop, work started with nothing that can stop it). Per-function best practice stays with linters. A built-in best-practice corpus stays refused. Control flow and def-use for languages other than Go stays refused. Both are re-read 2027-06-30.
3. *Order.* RL-2 first: lifetime site facts from syntax, the only surface added to the door, with a reading against the tenancy lint's own findings (RL-M0) and the lint's port to rule data (RL-9). Then RL-5, leak-detector coverage: which spawn sites a test reaches under a leak detector, which reports a number and has no kill. Then RL-4 and RL-3, each after this record and a cost reading.
4. *Where it runs.* Typed pairing and whole-program joins run in the product's typed pass at ingest, not in the door: the door's budget is spent, and `go/packages` runs the toolchain. None of it runs on the hook path. RL-3 also waits on the engine presence bar (ADR-096). RL-4 waits on RL-2 and on the store's cost gate. Fathom runs nothing, so RL-5 needs the operator to turn on the runtime's leak profile in tests.
5. *Escape is always an unknown with a reason.* A model never resolves an escape or any other unknown. For languages other than Go, only site facts and ingest.
6. *Kills.* RL-M1 for RL-3: public fix commits that add a missing release are the labels, and recall on the parent at matched noise on the fixed head must exceed the union of the linters. RL-M2 for RL-4: audit precision under 0.7, or no gain over the tenancy lint, cuts the check, and the reading is published. Both can lose.

**Decision models.** None applies. Site facts, pairing and growth hazards are computed from the typed graph and reach, and escape is an unknown with a reason (I62).

**Alternatives rejected.**
- *A built-in best-practice corpus.* Wins if: a fleet language has no analyzer worth ingesting. Re-read 2027-06-30.
- *Own per-function analyzers.* Linters own them. Wins if: never.
- *Control flow beyond Go.* Wins if: typed edges are default for three languages and a consumer fleet is not Go. Re-read 2027-06-30.
- *Leave F90 unamended and only ingest.* Loses the whole-program facts that a per-function linter cannot state ("no delete anywhere", reach). Wins if: RL-M1 and RL-M2 both read at their kills.

**Consequences.** Only RL-2 is door surface. A whole-program lifetime check costs a lot and can lose to the linters, so each heavy check has its kill and cheap site facts and detector coverage come first. Futures F90 is amended in the change that accepts this record.

**Revisit when.**
- RL-M1 or RL-M2 reads at its kill: that check is cut.
- The cost reading for the typed pass or the ingest join is over the store's cost gate: the check does not enter.
- 2027-06-30: control flow beyond Go and the best-practice corpus are re-read.

## ADR-108: Benchmark validity applies equally to wins and refusals (2026-11-14)

**Status.** Proposed 2026-11-14 (architect ruling on owner direction).
**Type.** process / measurement. Design: `docs/design/bench-environments.md`, BV-D1 and BV-D2.
Assessment: `docs/assessments/2026-11-14-benchmark-validity.md`.
Plan: `docs/plans/bench-environments.md`, ENV-6 and ENV-R1 to ENV-R18.
This proposes amendments to benchmark-dependent conclusions, without changing their independent constraints.

**Context.** The proof program records instrument defects, small trial counts and model aliases in earlier experiments (`docs/design/proof-program.md`, BN-F2 to BN-F8).
The scenario ledger preserves thirty run identities and explicit instrument-defect fields (`docs/bench/scenarios-ledger.jsonl`, run_id keys).
ADR-085 already requires power, independent anchors and underpowered verdicts rather than program kills.
The owner requires the same validity rule for positive and negative claims.

**Decision.**
1. *BV-D1, validity.* A VALID reading records the exact product commit, build digest, input fingerprint, harness version and resolved model identity.
   Its product measurement is at most thirty calendar days old when cited, and every relevant reach-set and input pin remains unchanged.
   Any relevant change makes the reading STALE immediately, regardless of its age.
   Each arm passes a scripted W0 to W3 and W6 preflight before its agent acts.
   Registration and a successful scripted surface call prove the environment, independently of treatment behavior.
   A failed preflight makes the entire comparison pair VOID before outcome scoring.
   Historical wiring evidence must establish registration and reachability rather than voluntary agent use.
   Its admitted environment meets every required concept count within every claimed stratum.
   Its preregistered effective trial counts and stopping rule are met, and no relevant instrument defect remains unresolved.
2. *Failure classes preserve every failed prerequisite.* Missing instrument, model or wiring evidence produces VOID as the primary class.
   Version failures produce STALE, environment failures produce UNFIT, and insufficient trials produce UNDERPOWERED.
   The evaluator retains every failure flag, using that order only to select the primary class.
   An unknown prerequisite never becomes an inferred passing prerequisite.
   Model-free arms explicitly record `none` and provide native invocation receipts instead of invented model or daemon receipts.
3. *Assigned-arm analysis preserves correction 1 and BX-40.* These rules remain binding from `docs/design/bench-prep.md:36` and its Scoring by assignment section.
   W4 surface use and W5 acted-on are treatment outcomes and never determine cell exclusion.
   Every non-use cell keeps its actual assigned-arm outcome in the primary estimate.
   The assigned-arm estimate alone supports headlines and empirical rulings.
   Low W4 or W5 remains a delivery finding against the wiring profile.
   A use-conditioned secondary is labelled "biased toward fathom: selects on tool use" and supports neither headlines nor rulings.
4. *BV-D2, evidence symmetry.* A claimed win and a benchmark-based refusal require the same VALID evidence.
   A ruling supported only by invalid readings becomes UNTESTED and receives a linked re-test row.
   Independent licence, cost, ownership or incumbent-tool reasons can sustain their explicitly bounded ruling.
   The audit separates those reasons from unsupported empirical premises.
   Reopening an empirical conclusion authorizes neither feature activation nor paid experiments.
5. *Reuse existing instruments and retain historical evidence.* BEN-9 owns reading liveness and release-claim freshness checks.
   ENV-6 imports legacy dependencies without overwriting historical ledger entries.
   Every reopened empirical premise requires a fresh measurement, never re-imported VOID evidence.
   ADR-110 and WPF own the wiring conformance checks consumed by these readings.
   Native arms retain daemon-free exceptions while proving their declared native invocation profile.
6. *Rulings change only through their record owner.* The architect applies Table 2 dispositions to ADR, scope and future records.
   Existing independent boundaries remain effective while their empirical premises are re-tested.
   Valid nulls and losses are published with the same visibility as wins.

**Decision models.** No model decides validity, adequacy, a primary label or a ruling.
The evaluator uses typed requirements and attested receipts with provider `none`.
No model invocation exists here, so opt-out is complete without another switch.
Experimental agents remain subjects rather than primary evidence graders.
The optional calibrated secondary grader remains governed by ADR-085.

**Alternatives rejected.**
- *Treat every old null as a refusal.* This confuses a failed instrument with a failed capability and contradicts ADR-085's underpowered rule.
- *Apply validity checks only to claimed wins.* This gives unsupported negative claims a privilege that unsupported positive claims lack.
- *Recover missing pins from contemporary assumptions.* This invents provenance that the committed receipts cannot establish.

**Consequences.** Previously quoted findings remain inspectable as historical observations with explicit validity limits.
Unsupported performance conclusions reopen without implying that the opposite conclusion has been demonstrated.
Thirty-day expiry can require fresh readings even when the implementation appears unchanged.
A stale paid reading queues for explicit approval, and its public claim remains withheld until confirmation.
Independent constraints remain binding until their own record owner changes them.
Agent non-use can lower an assigned-arm effect without invalidating a healthy preflight environment.

**Revisit when.**
- A measured revalidation backlog shows that thirty-day expiry prevents otherwise useful claims from remaining current.
- A re-test establishes a VALID result that changes an audited empirical ruling.
- An instrument defect invalidates a previously VALID reading after its publication.

## ADR-109: Benchmark environments earn admission through typed concept coverage (2026-11-14)

**Status.** Proposed 2026-11-14 (architect ruling on owner direction).
**Type.** process / architecture. Design: `docs/design/bench-environments.md`, BE-D1 to BE-D9.
Plan: `docs/plans/bench-environments.md`, ENV-1 to ENV-6 and ENV-A1 to ENV-A18.
This extends BEN-5 admission and proposes replacing its inherited upper size ceiling.

**Context.** Existing public-subject preparation has pinned receipts but incomplete formal admission (`docs/bench/readings/bench-prep/apps-r2.md:3`).
The proof program already owns capability cards, task families, readiness harnesses and delivery logging (`docs/plans/proof-program.md`, BEN-2 to BEN-5).
Fauxtown already supplies a cross-service answer key, and the cost harness already generates replicated fixture fleets (`internal/connector/testdata/fauxtown/links.answer.json:3`, `internal/mcp/costtest/fleet.go`, BuildFleet).
Neither asset alone establishes adequate independent environments for every capability.

**Decision.**
1. *BE-D1, separate three evidence tiers.* Public repositories supply external outcome evidence on pinned commits.
   Constructed multi-repository fleets supply deterministic seeded truths and controlled scale experiments.
   Fathom and the owner fleet supply smoke runs that never contribute to benchmark counts or power.
2. *BE-D2 and BE-D3, require concepts before trials.* Every capability and task family declares required concepts and independent checkers.
   Every claimed concept requires at least thirty independent positive and thirty matched negative witnesses per environment and stratum.
   The design's concept table adds requirements without lowering that common floor.
   The adequacy checker refuses missing concepts, insufficient counts, stale pins and unknown witnesses before admitting a cell.
   Admission counts never replace the power analysis that determines effective trial counts.
3. *BE-D4, declare scale as an explicit vector.* The design defines numerical line, file, repository and reachable-history classes.
   Every card names the axes and classes it claims, and every claimed class needs two independent eligible environments.
   Public outcome claims additionally require two eligible public repositories rather than generated replicas.
   Replace C2's 150,000-line upper ceiling in `docs/design/bench-prep.md:169` with those classes and measured resource caps while preserving C1 and C3 through C7.
4. *BE-D5, reuse existing subjects and fleet assets.* The portfolio starts with twelve receipt-backed public candidates and six explicitly unverified gap candidates.
   Every environment gets its own bounded data-lane admission row with a witnessed pass or refusal.
   Extend fauxtown through a deterministic generator that writes independent repositories, commit histories and seed-derived answer keys before ingest.
   Native tools and tests check those keys without using fathom's index as truth.
5. *BE-D6, preserve baseline parity and held-out independence.* Headline comparisons use a grep-capable agent with the same resolved model, harness, permissions and budget.
   Each arm proves W0 to W3 and W6 through ADR-110's scripted preflight receipts.
   W4 and W5 remain treatment outcomes under correction 1 and BX-40, never admission exclusions.
   Prefer commits after a documented model cutoff, and publish unknown cutoff status rather than guessing.
   Repository-level splits separate development from held-out confirmation, and any repeated held-out access demotes that repository.
6. *BE-D7, keep wiring under one owner.* ADR-110 and WPF define conformance and wiring-profile experiments.
   Environment admission consumes their declared receipt interface without implementing another ladder.
7. *BE-D8, begin free proofs without authorizing spend.* Free proofs start immediately on November 14.
   Week one begins on November 16, with schema, admission and concept counts continuing alongside native readings.
   Week three is the earliest paid shakedown window, conditional on every named readiness gate passing.
   Paid cells require deployed ENG-1, the six BEN-2 harnesses, delivery logging and a passing card funnel, admitted coverage, per-arm conformance, signed preregistration and approved capped spend.
   Requiring ENG-1 for native paid arms is intentionally stricter than ADR-105 decision 9.
   Daemon arms additionally require their existing engine-presence proof, while native arms retain only their daemon-specific exceptions.
   The schedule does not wait for ENG-2, all capabilities, every candidate, the full library roadmap or an outside adopter.
8. *BE-D9, author inputs and derive admission.* Environments, concepts, witnesses and coverage are typed data under the typed-records design.
   Requirements and measured receipts are inputs, while adequacy, validity and freshness are derived using an injected clock.
   No scheduler, automatic download or deferred product feature is added by environment admission.
   The checker, generator and each CLI mode have separate file owners and explicit consumer dependencies.
   Fresh re-tests name executable free measurements or their own preregistration and approved spend rows.

**Decision models.** Adequacy uses deterministic counts and independent receipts with provider `none`.
No model chooses admission, assigns a primary label or changes a ruling.
No new judged site exists, so no additional opt-out mechanism is needed.
Paid agents remain experimental subjects governed by existing preregistration and spend controls.

**Alternatives rejected.**
- *Choose repositories only by their source size.* Size cannot establish that an environment carries the concept being measured.
- *Count generated replicas as independent public subjects.* Shared construction cannot support the same external-validity claim as independent public repositories.
- *Wait until the whole portfolio is admitted.* Individual capability readings can proceed once their own declared coverage and readiness gates pass.

**Consequences.** Current preparation candidates remain candidates until their individual admission receipts pass.
Large and infrastructure claims can remain untested when two suitable public environments cannot be admitted.
The new upper-size policy needs the architect's explicit amendment to existing subject-admission records.
The paid schedule adds an ENG-1 prerequisite even for native arms, while preserving their daemon-specific wiring exceptions.
This specification changes no existing record or running benchmark instrument by itself.

**Revisit when.**
- Two independent environments cannot be admitted for a claimed capability class after the first bounded search.
- Seeded-fleet results disagree materially with independently labelled public-repository results.
- Measured resource caps exclude a proposed large class before its first valid reading.

## ADR-110: No reading without proven wiring, and feature knobs change only on readings (2026-11-14)

**Status.** Proposed 2026-11-14 (architect ruling on owner direction).
**Type.** product / evidence / process.
Designs: `docs/design/wiring-proof.md`, `docs/design/feature-tuning.md`.
Plans: `docs/plans/wiring-proof.md`, `docs/plans/feature-tuning.md`.
Proposes bounded amendments to ADR-029 decision 6, ADR-101 decision 6 and ADR-105 decision 9.

**Request (2026-11-14).** Prove correct wiring before benchmarking, experiment with wiring at no provider cost, tune maps and semantic layers, and keep freshness and resource use measured.

**Context.** Doctor already checks registration, binary freshness and observed hooks (`cmd/fathom/doctor.go:248`). Adoption already reads call usage and version eras (`cmd/fathom/instrument_adoption.go:113`, `:313`). Session stamps and deterministic firing joins remain authored work (`docs/plans/wiring-receipts.md#WR-4`, `WR-12`). The proof program already orders fact, delivery and outcome proof (`docs/design/proof-program.md#BN-D2`), requires scripted readiness before spend (BN-D12), and treats text knobs as data (BN-D8). Correction 1 preserves actual outcomes under assigned arms even when the agent never calls the surface (`docs/design/bench-prep.md:371`). BX-40 retains that primary analysis and the zero-call line (`docs/plans/bench-prep.md#BX-40`). Maps already use thread storage and anchor resolution (`cmd/fathom/mapstore.go:133`, `internal/explmap/expand.go:66`). Those mechanisms are reused rather than replaced.

**Decision.**
1. *WP-D1, conformance by harness.* Every declared harness profile carries separate environment and delivery results for the same conformance ladder. W0 proves installation and the product revision served. W1 proves registration and an answered scripted surface probe in that cell's environment. W2 proves startup primer delivery before agent actions. W3 proves every declared hook fired during preflight. W6 proves freshness and resource bounds under a fixed scripted preflight workload. Both arms complete W0-W3 and W6 before either agent acts. W4 measures agent use at independently eligible moments. W5 measures agent action on targets within preregistered k calls. W4 and W5 remain outcomes rather than admission requirements. Probe calls never contribute to agent-use outcome counts. Missing environment inputs remain unknown rather than manufactured passes. Later answer and resource diagnostics cannot retroactively void preflight-valid cells.
2. *WP-D2, admission before outcomes.* Preserve correction 1 and BX-40 without narrowing their assigned-arm analysis. Every benchmark arm preregisters environment requirements over W0-W3 and W6 only. A failed or unknown required preflight check voids the whole pair before agent actions. The validity function accepts no agent-use or action fields. A healthy-preflight cell with no surface use retains its actual assigned-arm outcome. Low W4 or W5 is a finding against the profile and never an exclusion. The headline estimate always uses outcomes under assigned arms. Non-use appears in the delivery funnel and zero-call line. A use-conditioned estimate is secondary only and labelled biased toward the product. That secondary supports neither a headline nor a ruling. Baselines prove their permitted tools, startup content, absent treatment channels and environment evidence. Daemon-free arms retain ADR-105 decision 9's exemption from daemon stamps and RT-M15 only. They still prove applicable baseline environment checks and scripted readiness. "Surface registered and called" means the scripted preflight call answered in that cell's environment. For old readings, registered-and-reachable evidence substantiates the surface requirement without requiring agent use. Void counts and failed delivery funnels remain visible beside valid results.
3. *WP-D3, effective profiles are data.* A profile references existing labs and knob records for surfaces, stanzas, descriptions, hooks, skills, prime content, map injection and in-band anchors. Its digest binds effective contents, pins, declared channels and budgets. WR stamps, WIR parity, BEN readiness and LAB event writers remain their existing owners. This record creates no competing ledger or daemon table.
4. *WP-D4, delivery before paid outcomes.* Profile experiments first read eligible, fired, delivered and acted-on stages at zero provider cost. Every preflight-valid cell remains included under its assigned arm, including genuine non-use. Low W4 and W5 guide profile changes rather than cell exclusions. Historical replay cannot select live knobs without its existing validation reading. At most two development profiles with positive delivery evidence proceed toward separately authorized outcomes. No successful delivery reading changes a default by itself. Existing readiness, preregistration and spend conditions remain binding.
5. *WP-D5, every harness needs scripted proof.* BEN-2 gains conformance adapters for Claude Code, Codex CLI, actual cloud harnesses and Codex inside WSL. LAB-7 remains the shared transcript decoding owner. The proposed ADR-029 amendment permits deterministic conformance and delivery accounting for these harnesses. It does not authorize the deferred paid fork or stanza experiments. Fixture traces prove adapter behavior and never substitute for observed installation or real hook firing. Missing cloud or WSL observations remain explicitly unknown.
6. *FT-D1, feature purpose cards.* Maps, semantic layers, freshness, resource envelope and edit obligations each receive one purpose card referencing existing labs or quality instruments. Every card carries purpose metrics, knobs, a zero-cost reading, an acceptance bar and a kill condition. Existing surface membership remains owned by the original lab cards. Firing never becomes the objective for selecting any knob.
7. *FT-D2, maps and orientation.* Map readings measure repeated derivation, tokens through the first oracle-correct edit, useful question coverage and answer-time anchor freshness. The optional orientation brief renders existing maps and facts through deterministic templates. Every asserted sentence names its anchor, revision and evidence class. Unknown ownership remains unknown instead of becoming inferred intent. The brief creates no map store or committed generated repository document. Live maps and pack-carried maps retain their existing future conditions.
8. *FT-D3 and FT-D4, correctness and tenancy.* Semantic layer readings measure oracle precision, eligible use and pack authoring cost separately. Freshness readings measure answer-time index age, HEAD contradictions and refresh latency separately. Resource readings measure daemon footprint, correlated CPU seconds per ingest and hook tail latency. Existing tenant clauses retain their original observation windows and verdicts. Missing CPU attribution remains unknown rather than process-wide usage assigned to one ingest.
9. *FT-D5, changes follow evidence.* Obligations readings preserve scoped correctness, clean-file silence and existing payload ceilings. They compare acted-on delivery with its held-out base rate. LAB-36 records knob decisions, while TUN-1 and TUN-3 retain typed records and confirmation. TUN-2 continues requiring outcome proof before changing defaults. A null reading rejects the proposed variant without hiding its measured result.

**Decision models.** No new judged site applies to this record. Conformance, orientation rendering and primary feature metrics remain deterministic with provider `none`. There is no model calibration band for these verdicts. Operators opt out by leaving experimental profiles disabled. A model cannot fill an unknown event, infer an absent owner or grade primary correctness. Existing compiler generation and the deferred WR-17 residual remain governed by their current records.

**Alternatives rejected.**
- Installation alone cannot distinguish delivered advice from configured channels (`docs/design/proof-program.md#BN-D2`).
- A whole-product baseline without its own channel evidence cannot prove the intended comparison (`docs/plans/wiring-receipts.md#H1`).
- A second map store duplicates current thread-backed resolution (`cmd/fathom/mapstore.go:133`).
- Enabling defaults after a firing increase violates the existing outcome gate (`docs/plans/realignment.md#TUN-2`).

**Consequences.** Environment failures can void pairs only through scripted preflight before agent actions. Genuine agent non-use remains measured rather than excluded. Publishing every void reason and zero-call line exposes environment failures and weak delivery separately. Preserving assigned-arm outcomes prevents selection on successful tool use. Codex and WSL coverage remain unproven until their own observations exist. Five bounded cards add measurements without creating another experiment runner. Orientation can fail its reading and remain disabled without promoting any map future. Existing tenant windows may delay outcome readiness without blocking free adapter proofs.

**Revisit when.**
- A supported harness cannot expose the evidence needed for a declared rung.
- A conformance adapter misses a construction-labelled wiring fault or falsely accepts its broken control.
- A registered orientation reading reaches its kill condition or requires live-map functionality.
- A profile improves delivery while worsening oracle correctness or exceeding its resource envelope.
- An existing baseline or daemon-free exception cannot be represented without changing its meaning.

## ADR-111: Contributor lanes use independently grounded issues, explicit claims and integrator-owned waves (2026-11-14)

**Status.** Proposed 2026-11-14 (architect ruling on owner direction). **Type.** process / policy.
Guide: `docs/guides/contributor-lanes.md`, CT-D1 to CT-D8. Plan: `docs/plans/contributor-model.md`, CTR-1 to CTR-13.
Amends the operating boundary in `docs/intent/autonomy.md` and the proposed ADR-103 ruling classes.
Reuses `docs/design/parallel-lanes.md`, PL-D1 to PL-D12 and section 5.

**Request (2026-11-14).** The owner wants a second contributor to begin by writing and reviewing issues,
while agent sessions on several machines take work prepared ahead and the architect checks in periodically.
The contributor brief supplies the binding rulings CT-D1 to CT-D8.

**Context.** The existing ladder omits stewarding and explicitly requests the contributor guide, owners file
and queue helper (`docs/design/parallel-lanes.md:148-169`). Issue #139 sections 1 to 7 define priorities,
manual claims and batch landing, while issue #11 rules 1 and 12 define branch and pull-request behavior.
The autonomy record allows agents to push main freely and names a second maintainer as a revisit condition
(`docs/intent/autonomy.md`, Branch model and final line). The current contributor direction activates review
of that boundary, without establishing that a second contributor already has maintainer rights.

**Decision.**
1. *CT-D1 roles.* Architect, integrator, steward, lane worker and critic are distinct responsibilities that one person may combine. The steward writes and grounds issues without receiving merge rights. Independent grounding requires a steward other than the issue author. Independent criticism requires someone other than the implementing worker.
2. *CT-D2 readiness.* An issue carries plan rows, class, owned files, handed contracts, proof command, needs, machine, size and advised tier. It becomes ready only after independent grounding resolves its rows, checks its files and premise, witnesses its intended red proof and excludes claimed ownership overlap. New output files are explicitly declared as new paths. Environment failures never substitute for the intended failing assertion.
3. *CT-D3 claims.* A claim combines assignee, claimed label and comment naming machine role, session and branch. One session may hold only one claim at a time. The parallel-lanes caps remain unchanged for engine, language and machine load. A steward releases a claim after 48 hours without a branch push, preserving its last known head for continuation. Missing push evidence produces unknown age and manual inspection rather than automatic release.
4. *CT-D4 integration.* Each issue uses one lane branch and one pull request referencing its issue. The body says Closes when the pull request completes the issue's rows, and Part of otherwise. Outside contributors work from their own forks into main. The integrator requires green current-head CI, independent criticism and the path check before batch landing. Each wave includes one integration batch, green CI, a tag and consolidation.
5. *CT-D5 synchronization.* Workers rebase onto main at session start and before their pull request. Workers resolve their own conflicts within their frozen owned paths. On acceptance, only the integrator may move main for lane work under this model. This amends the free-main-push permission in docs/intent/autonomy.md for lane work. The integrator rebases each batch to preserve linear history. A published branch requiring history rewriting returns for authorized integrator recovery. No blanket force-push permission follows from the rebase requirement.
6. *CT-D6 check-ins.* The architect checks in weekly and at each wave boundary using a fixed computed checklist. Its inputs are plan status, queue counts, CI, filed readings and claim age. The architect posts rulings on the decisions issue for incorporation into contracts. The collector reports missing evidence honestly and never posts or schedules work itself.
7. *CT-D7 onboarding.* The existing ladder gains independent stewarding before its first reading lane. Stewarding needs git, gh and an agent with independently inspectable proof evidence. Windows lanes execute in WSL2 and still obey machine-specific requirements. Native Windows runtime support remains unknown until separately witnessed. CTR-8 supplies the missing WSL2 contributor-route reading.
8. *CT-D8 public boundary.* Fork pull requests receive no repository or provider secrets. Public issues and artifacts contain only public-safe evidence and role-based machine descriptions. Operator-side scripts inspect snapshots and propose actions without changing forge state. Fathom itself never assigns, claims, schedules or merges this work.

**Decision models.** No judged decision-model site applies to deterministic ownership and queue bookkeeping. Provider `none` supplies the entire proposed runtime behavior. Agents may draft issues while independent evidence establishes readiness. Manual stewardship remains the opt-out from the proposed helper. CTR fixture bars measure false readiness, false release and unsafe merge eligibility without provider calls.

**Alternatives rejected.**
- Self-grounding would remove the independent premise check required by CT-D2.
- Session comments resetting expiry would violate CT-D3's explicit push-based progress condition.
- A scheduler inside fathom would cross ADR-098's proposed read-only work-plane boundary.

**Consequences.** The architect must amend autonomy before integrator-only main access becomes coherent. Issues #11 and #139 require coordinated amendments before this guide replaces their conflicting instructions. Existing labels can support the model without inventing new role labels. The path gate remains planned until CTR-3 and CTR-4 provide implementation evidence. A draft CODEOWNERS file provides review routing rather than exclusive lane ownership. Forge branch-protection settings remain unknown and require integrator inspection before enforcement claims.

**Revisit when.**
- A second integrator is appointed or required-check enforcement changes.
- A claim race survives the required post-claim overlap recheck.
- The WSL2 witness fails an otherwise valid Linux lane proof.
- A weekly check-in lacks trustworthy push evidence for claim expiry.

## ADR-112: The understanding library equips scanner builders, with attested outside use and existing kernel work behind confirmation (2026-11-14)

**Status.** Accepted 2026-12-23, proposed 2026-11-14 (architect ruling on owner direction). Amended 2026-12-23 by ADR-121 (decisions 3 and 4 and the fourth revisit trigger). **Type.** product / architecture. Design: `docs/design/library-builder-kit.md`. Plan: `docs/plans/library-builder-kit.md` (LBK). Builds on ADR-092 and the library roadmap. Proposes the narrow library amendment to ADR-092 decision 10 and ADR-063 O11 already contemplated by the hazard design, leaving the product prohibition intact.

**Request (2026-11-14).** Prepare the standalone understanding tool for scanner builders whose checks need highly deterministic facts. The owner reports an outside consumer, attested by the owner. That evidence is classified as attested, unseen.

**Context.** ADR-092 made the existing public door conditional on an outside importer by 2027-05-04 (`ADR.md`, ADR-092, Revisit when). Older roadmap prose says the consumer is unbuilt (`docs/design/library-roadmap.md:22`). The door already has API snapshots and closure tests (`pkg/lang/api_test.go:19`, `pkg/lang/closure_test.go:101`). The present test kit grades dialect packs (`pkg/lang/langtest/langtest.go:52`). The hazard plan already specifies the optional kernel and its measurements (`docs/plans/change-hazards.md`, HZ-13 to HZ-16, HZ-18). LIB-10 owns draft acceptance (`docs/plans/library-roadmap.md`, LIB-10).

**Decision.**
1. The outside-import condition is met by owner attestation, classified as attested, unseen. This permits continued development of the existing public door against explicit consumer needs. It proves neither observed accuracy nor observed performance, and it identifies no additional consumer.
2. The library supplies primitives, a check kernel, a consumer test kit and a cookbook. Consumers retain rule content, baselines, severity, waivers and their reporting decisions. Small reference checks remain examples and tests, never a default scanning corpus. The base never acquires a dependency on its consumer checks.
3. The architect answers OQ3 yes on this evidence, subject to the owner's one-line confirmation. Confirmation remains pending until that line is actually recorded by the architect. After the existing fact rows HZ-3, HZ-4 and HZ-6, the existing kernel rows HZ-13 to HZ-16, HZ-18 and LIB-10 run without added requirements. The architect reconciles their scheduling prose and deferred disposition without changing their proof contracts.
4. The requirements sheet records five fields without revealing private consumer details. Until answered, requirements come from hazard fixtures and three in-repository reference consumers. Those consumers demonstrate Terraform change hazards, Go lifetime site facts and infrastructure policy authored in CUE. The Go example never substitutes syntax for the typed pairing and growth checks of ADR-107. The CUE example authors canonical check data and never introduces another evaluator.
5. Builder support extends the existing API snapshots, binary JSON contracts and dialect test kit. Consumer-case grading adapts existing mutation and acceptance artifacts instead of implementing them again. Performance ceilings are established by a baseline and frozen before an independent reread. The cookbook's one-day target is tested before being advertised as a demonstrated result.
6. OQ4 remains open, and content lacking a redistribution licence stays unpublished. Catalog publication retains IF-6, IF-11 and the existing signed-release conditions. Attested import does not satisfy an outside gate trial, every register trigger or an independent release-cadence requirement.
7. The gap survey ranks ten candidates from the judged census and existing win paths. Every market-absence statement remains a hypothesis until checked against pinned primary evidence. The survey adds no resolver, cache, lifecycle engine or scanner corpus by implication.

**Decision models.** No new judged site applies because the kit computes facts and compares deterministic outputs. Provider `none` supports the complete specified builder path, and not invoking the kit is the opt-out. Draft generation remains outside the judgment port and follows ADR-106 before any acceptance. Existing kernel readings and LIB-10 grade correctness, while LBK-10 and LBK-12 can refute performance and usability claims. A model never resolves unknowns or judges security properties for serving.

**Alternatives rejected.**
- Competing through a built-in rule corpus duplicates the scanner breadth the existing design rejects (`docs/design/change-hazards.md:90`). Revisit only under the recorded best-practice corpus trigger, rather than treating the attestation as that trigger.
- Rebuilding kernel work as builder-kit rows duplicates contracts the hazard plan already owns. Revisit only if the existing owner identifies a specific unsatisfied builder requirement.
- Treating unseen use as a measured success would erase the evidence boundary. Revisit only when an independently inspectable reading can support the particular claim.

**Consequences.** The no-import sunset no longer applies to the attested outside use, but its other independent triggers remain intact. The architect updates older absence claims when accepting this record, while preserving uncertainty about requirements and observed results. The kernel is an explicit library exception and never authorizes product resource-rule evaluation or product value reads. Existing library release, closure, licensing and typed-lifetime gates continue to control their own work. New LBK rows supply builder support around those programs and claim no implementation results.

**Revisit when.**
- The owner supplies the requirements sheet or confirms the OQ3 line, so the architect reconciles the recorded evidence and schedule.
- The attestation is withdrawn or clarified to exclude importing the door, so ADR-092's import condition must be judged again.
- The builder trial misses its one-day target or independent performance exceeds a frozen budget, so the advertised claim remains withheld.
- A requested capability needs another public door, so F99 is applied to that specific consumer request.

## ADR-113: One repository holds a family of tools, with enforced import boundaries and names chosen when splits are justified (2026-11-14)

**Status.** Proposed 2026-11-14 (architect ruling on owner direction). **Type.** product / architecture. Design: `docs/design/library-builder-kit.md`, LK-D7. Plan: `docs/plans/library-builder-kit.md`, LBK-13 and LBK-14. Builds on ADR-092 and the existing records and bench programs. Retains the one-module decision and its recorded split triggers.

**Request (2026-11-14).** Treat fathom as a family whose tools need not all carry one name, while keeping them in one repository now.

**Context.** The product command and understanding command already have separate entry points (`cmd/fathom/main.go:22`, `cmd/fathom-lang/main.go:115`). The understanding door already enforces an import closure (`pkg/lang/closure_test.go:101`). Typed records are designed as a leaf without store imports (`docs/design/typed-records.md:133`). The bench plan owns merging the driver into a command outside the product (`docs/plans/proof-program.md`, BEN-1). ADR-092 records version conflict and independent release cadence as separate module and repository triggers.

**Decision.**
1. One repository and one module continue to hold the current tool family. The proof-layer product keeps its existing name, and the understanding binary keeps its existing name. Other member names are chosen when their actual splits are justified.
2. The proof-layer product consumes understanding facts and joins them with its evidence planes. The understanding library and binary carry hazard facts and the caller-driven check kernel. Consumer rule corpora remain outside the shared engine and its default release behavior.
3. The existing public door keeps its enforced dependency and side-effect boundaries. The base never imports checks, and the kernel retains its own closure contract. Whole-program lifetime pairing and growth stay in the product's typed pass under ADR-107, rather than being forced into the daemon-free door.
4. Provider catalogs are versioned and digested data with licence provenance and publication gates. The family description grants no redistribution permission and introduces no automatic provider downloads.
5. Typed records begin as a leaf behind their existing port without a store dependency. The bench driver becomes a separate tool only after its already-planned merge. These are boundary requirements on the existing programs, rather than authorization to build duplicate packages or drivers.
6. Family import tests enforce the allowed directions and exercise seeded forbidden transitive edges. Current members are checked first, and records and the merged driver join after their owning rows land. Missing expected members fail an eligible check rather than being silently skipped. The tests distinguish production driver dependencies from benchmark subjects that legitimately import the library.
7. No new repository appears until an existing recorded trigger is actually met. A reported version conflict reopens the nested-module option under ADR-092. A second outside consumer needing independent release cadence reopens the repository option under that record. The present attestation satisfies neither condition by itself.

**Decision models.** No judged site applies because import direction and member presence are deterministic checks. Provider `none` supports every family boundary, and no model call is part of enforcement. There is no runtime opt-out from a boundary test that claims a member is ready. Seeded forbidden edges and missing-member cases provide the falsifying measurements for these claims.

**Alternatives rejected.**
- Separate repositories now would manufacture packaging work before a recorded split trigger fires. Revisit when the consumer and cadence evidence required by ADR-092 actually exists.
- One brand for every future tool would decide names before their users and release boundaries are known. Revisit when a concrete member needs a separately named distribution.
- Directory names alone cannot prove that a transitive import respects the declared family boundary. Revisit only if compiler-enforced package isolation replaces the equivalent test without weakening its negative cases.

**Consequences.** Shared releases remain possible while boundary tests expose accidental coupling before a split becomes expensive. Typed records and the merged driver remain owned by their current plans, so this record adds only boundary coverage. New names and repositories remain decisions for actual split time rather than prerequisites for this program. The architect reconciles the family description with existing strategy records when accepting this draft.

**Revisit when.**
- An outside consumer reports a real version conflict, so the nested-module alternative receives a concrete compatibility case.
- A second outside consumer needs independent release cadence, so repository strategy is reconsidered against that evidence.
- The records port or merged bench driver lands, so LBK-14 checks the actual package paths and required members.
- A family test needs a permanent exception, so the architect records the specific dependency and its justification before weakening enforcement.

## ADR-114: Standalone dependency edges disclose unknowns per file (2026-11-18)

**Status.** Accepted 2026-11-18 (owner direction, owner-architect ruling). Amended 2026-12-23 by ADR-121 (one clause of Revisit when). **Type.** product / architecture. Design: `docs/design/dependency-edges.md`. Plan: `docs/plans/dependency-edges.md` (DEP-). Contract: `docs/contracts/dependency-edges.md`.

**Request (2026-11-18).** “I want the package to support exactly what you described” and “move this up”.

**Context.** The CI kit needs direct dependencies for safe cache decisions. Undetected missing declarations can reuse stale results. The standalone library already has symbol, call, reference and unresolved evidence.

**Decision.**
1. DEP-D1. Add direct dependency edges in `pkg/lang/deps`. A reader detects imports, includes, embeds, build inputs and related file constructs, then resolves each to a target or discloses a typed unknown.
2. DEP-D2. Complete means every dependency construct in a file was detected and resolved. Unknown reasons and evidence sources use closed sets. An empty evidence-source array grants no trust. Consumers widen or run on an incomplete closure.
3. DEP-D3. Keep closure and hashing with the CI kit's dependency graph (ADR-063 O1). The public door and binary serialize direct facts for a data-only exchange. The grading harness may compute reachability.
4. DEP-D4. Keep one closure engine. The owner approved its move on 2026-11-18. The first passing reading prompts relocation planning. DEP-P1a moves the existing engine into the family at `pkg/depgraph` after two of DEP-M1 through DEP-M3 pass B1 and B2 and the architect accepts the public door. DEP-P1b switches the existing consumer and amends its boundary in a separate program. ADR-115 records the phased delivery.
5. DEP-D5. Support data packs, registered Go resolvers and declared edges. Disclose provenance on each edge. Readers without passing evidence are unmeasured. Their files are incomplete unless the consumer opts in by dialect name and the output records that trust. Provide an extension conformance helper.
6. DEP-D6. ADR-090 continues to own observed test reads. The consumer fires TQ-38. DEP-8 owns the audit that joins declarations, static edges and observed reads after the readings and a consumer integration.
7. DEP-D7. Admit dialects at preregistered bars. A B1 or B2 miss leaves that dialect detect-only and its files incomplete.

**DEP-D2 amendment (2026-12-02, LX-64).** The closed unknown-code set includes `outside-tree` for a proof that no tracked file in the tree supplies the name. A build or a lockfile can identify its provider. `external-unpinned` asserts an external package and requires evidence of its absence from the tree. LX-64 registers the reason. Readers gain admission in their own rows.

**DEP-D2 amendment (2026-12-06, LX-73g).** When an incomplete file carries
`complete_kinds` and has unknowns, no unknown can hide, add or change an edge
of a listed kind. Each construct of those kinds in the file's source has a
resolved edge. The built-in Go reader admits the import and embed pair when
every unknown emission concerns package membership under the LX-73g rule.

**Conformance.** ADR-011 and ADR-066 apply. The product runs no toolchain, serializes no absolute path and produces byte-identical output across runs and checkout paths. ADR-092 holds the `pkg/lang` closure at 80. ADR-112 supplies the builder precedent. The door meets Vision 46 §7: held facts, a set and verdict, existing library and binary, independent oracles, and a named consumer.

**Decision models.** None applies. Repository bytes and resolution inputs determine the facts, and independent runs grade them. Provider `none` supports the whole path. Consumers opt in by invoking the door.

**Consequence.** The generic closure and hashing engine at `pkg/depgraph` was moved from the CI kit's module.
Declared-edge JSON is the exchange format between the understanding door and the engine. Each keeps its own import closure.

Owner approval on 2026-11-18 amends ADR-063 O1. The closure engine is now a standalone member of
fathom's tool family. Fathom still builds no package resolver. Real resolvers stay with their consumers.
DEP-P1b owns the consumer switch and the other repository's boundary amendment.

**Revisit when.** A dialect misses B1 or B2, the `pkg/lang` door exceeds 80 packages, or a consumer needs a new closed-set member. Reopen the closure boundary at DEP-P1's recorded trigger. Reopen the under-keying audit and further dialects at the triggers on DEP-8 and DEP-9.


## ADR-115: Library capabilities can ship with a wired first use and a dated keep-or-cut reading (2026-11-18)

**Status.** Accepted 2026-11-18 (owner direction, owner-architect ruling). Amended 2026-12-23 by ADR-121 (decisions 1 to 3 and Revisit when). **Type.** product / architecture. Amends Vision 46 §7 clause 5 for members of the standalone library family. Design: `docs/design/dependency-edges.md`. Plan: `docs/plans/dependency-edges.md`.

**Request (2026-11-18).** “How can we have consumers if we don't offer it? That's the problem with the trigger on consumer concept” and “Spec and implement everything that is 4,3,2 and better”.

**Context.** Requiring an outside consumer for a capability before anyone can use it blocks its first use. The admission rule still needs evidence beyond a test that only imports its own analyzer.

**Decision.**
1. A library capability meets clause 5 if it has a named consumer, ships with a first use wired in the same change and a dated keep-or-cut reading, or deletes more than it adds. Clauses 1 through 4 and the default product tool and hook boundary keep their existing requirements.
2. The reading counts real uses after 30 days: gate runs that evaluated the capability, outside imports and findings acted on. Below its preregistered bar the capability is cut or demoted. Its reading records that decision.
3. The library roadmap register records value, effort and risk. The owner selects entries. The current cut is value at least 4, effort at most 3 and risk at most 2. ADJ-5 and ADJ-6 qualify and are selected.
4. ADJ-5 evaluates direct import boundaries. Its first use is the family rules in the gate, compared with the existing Go import checks on seeded violations. BND-M1 checks for a clearer caught violation or an outside use.
5. ADJ-6 compares declared workflow coverage against static inputs and the family closure engine. Its first wiring is a fixture because the repository's workflows have no path filters. PF-M1 starts its 30-day window at first real wiring. DEP-P1a must land before PF work starts.
6. DEP-P1a moves the one engine's generic core into the family at `pkg/depgraph` after the two-reading B1/B2 bar and architect review. The CI kit continues to use its current copy until DEP-P1b switches the consumer in a separate program. Direct edge data crosses the family boundary through the declared-edge export.

**Decision models.** None applies. The boundary and filter verdicts are deterministic, and the keep-or-cut readings count observed uses. Provider `none` covers the whole path.

**Revisit when.** BND-M1 or PF-M1 reads below its preregistered bar, or an admission through first use stops evaluating the capability it was built to exercise.

## ADR-116: The understanding library gets helpers and a row export, not a query language (2026-11-23)

**Status.** Accepted 2026-11-23 (owner-architect ruling). Amended 2026-12-23 by ADR-121 (decision 4, two of its alternatives and Revisit when). **Type.** product / architecture.
Design: [library roadmap §5](docs/design/library-roadmap.md#lp-8-consumer-helpers-adr-116) and [§7](docs/design/library-roadmap.md#consumer-helpers-adr-116).
Plans: [LP-8](docs/plans/library-roadmap.md#lp-8-consumer-helpers) and
[PG-1](docs/plans/realignment.md#pg-1-engine-presence).

**Context.** The owner asked for a rated register of consumer helpers and a decision on a library query language. I69 and ADR-092 decision 1 keep a read stateless, with bytes in and facts out. ADR-093 decision 5 keeps one registry of named queries and rejects a product query language. ADR-068 applies the same boundary to receipts, and [Vision 29 §4](docs/vision/29-verbs-not-lookups.md#4-what-fathom-refuses-from-the-do-not-list-now-doctrine) keeps a general query DSL out. ADR-092 decision 10 keeps the library's scope narrow. Library roadmap §7 keeps the language server and library MCP surface refused. [F99](docs/intent/futures/f98-f99.md#f99-further-public-doors) governs further public doors.

Builder kit [LK-D1](docs/design/library-builder-kit.md#lk-d1-attestation-meets-the-import-condition-not-every-trigger), [LK-D2](docs/design/library-builder-kit.md#lk-d2-ship-building-blocks-not-a-scanner-corpus), [LK-D4](docs/design/library-builder-kit.md#lk-d4-use-three-reference-consumers-until-requirements-arrive) and [LK-D6](docs/design/library-builder-kit.md#lk-d6-make-the-builder-path-stable-and-measurable) keep the outside import attested and unseen, the library focused on building blocks, and proofs on the API snapshots and binary goldens. The owner asks on a consumer's behalf. The LBK-2 requirements sheet is unanswered, so the ratings are architect estimates. No ADR revisit condition has fired.

**Decision.**

1. Keep the library free of a query language. A stateless read supplies facts. Cross-read indexing belongs to the product. The planned declarative layer is the caller-authored check kernel (HZ-13 to HZ-16 and LK-D4). Consumers can use existing SQL and jq skills without learning a new prompt vocabulary.
2. Schedule HLP-3 as a provisional JSON Lines row export from `extract` with a published schema. The named export use meets the U-52 trigger. HLP-3 supersedes LREG-22.
3. Scope scheduled helpers to pure functions over a Result or thin output modes. Each helper joins the API snapshot or binary goldens. The boundary excludes stores, processes, cache files, additional value reads and new dialect behavior.
4. Record the ranked register using value at least 4, effort at most 3 and risk at most 2 as the selection bar. Schedule HLP-1, HLP-3, HLP-2 and HLP-4 in that order. The owner must lift the pause before work starts. Keep the other entries with their triggers or refusal conditions.
5. Defer the point-lookup audit (ENG-12) and SQLite planner-statistics work (ENG-13) on the engine program.

**Decision models.** None applies. Every helper is computed from a read.

**Alternatives rejected.**

- *Library query language.* It adds a language at a stateless boundary. Wins if a consumer shows a question that HLP-3 rows plus SQL or jq cannot express at acceptable cost.
- *Library MCP server.* The product owns the MCP surface. Wins if a named consumer asks in writing ([library use census](docs/assessments/2026-11-12-library-uses.md#spin-offs-community-and-the-code-side)).
- *In-memory index in the library.* It overlaps the product index and the E16 resolver. Wins if FCT-11's census shows use and a consumer needs cross-read lookups without the product.

**Consequences.** Consumers can plan against four scoped helpers with acceptance bars set before implementation. The export's schema is provisional. The product keeps responsibility for indexed queries and MCP. Both programs remain paused.

**Revisit when.** A consumer shows a question the HLP-3 row export plus SQL or jq cannot express at acceptable cost, a written consumer requirement reorders the table, or the HLP-3 surface has gone unused for one release after shipping.

## ADR-117: Dependency edges identify packages supplied by the toolchain (2026-12-01)

**Status.** Accepted 2026-12-01 (owner-architect ruling, GO-D2). **Type.** product / architecture.
Plan: [Go dependency admission](docs/plans/dependency-edges.md#go-dependency-admission-lx-13).
Amends ADR-114's resolution and completeness contract in GOD-2a.

**Context.** COV-M3 found that the Go reader emits `external-unpinned` for imports the Go toolchain
supplies. A repository can constrain its toolchain, while the actual build chooses the installed
version. I69 keeps the reader independent of that installation.

**Decision.** Add `runtime` to the dependency resolution set. Its target is an exact package identity
supplied by the language toolchain and its `Version` is empty. It needs no `external-unpinned` unknown.
For Go this applies only when the import's first element has no dot, the path is outside the main
module, no required or replaced module matches its path prefix, and the module context is
unambiguous. A closed inventory contains the packages importable across the pinned Go 1.27.4
non-cgo targets in both default and nojsonv2 modes. The reader, SDK and boundary use one membership
predicate. The exchanged schema uses a disjunction generated from that inventory. Built-in reads
and declarations supply runtime evidence. Preserve the existing cgo handling. Apply the class to Go
in this wave and grade it against the native oracle, including whether the target is standard. Go
remains unmeasured until GOD-M1 passes the preregistered admission bars.

**Alternatives rejected.**

- Keep toolchain packages unpinned. This prevents Go admission on files that import them. Wins if a
  consumer needs toolchain-hermetic completeness and no weaker contract suffices.
- Pin to `go` or `toolchain`. These constraints do not record the exact executable used for a build.
  Wins if the source manifest carries an exact toolchain identity enforced by the build.

**Consequences.** A complete file can carry runtime dependencies. Completeness does not pin the
toolchain. A consumer that needs hermetic inputs adds the toolchain it builds with. JavaScript
`node:` builtins and the Python standard library keep their existing class. GOD-R1 reconsiders them
if Go passes admission with `runtime`.

**Decision models.** None applies. The reader computes the class from repository evidence.

**Revisit when.** A consumer reports a wrong decision caused by an unpinned toolchain.

## ADR-118: Capability evidence and parity for the standalone understanding library (2026-12-01)

**Status.** Accepted 2026-12-01 (owner direction, architect ruling). Amended 2026-12-23 by ADR-121 (LX-D2's T18 floor, LX-D9 and Revisit when). **Type.** product / architecture.
Design: [library excellence](docs/design/library-excellence.md).
Plan: [library excellence](docs/plans/library-excellence.md).
Research: [capability research](docs/assessments/2026-12-01-library-capability-research.md).

**Request (2026-12-01, paraphrased).** Make the standalone understanding library excellent first.
Give common languages and tools the full set of relevant capabilities, with the plan and specification
recorded before the build.

**Context.** The level table describes dialect reading quality. Consumers also need to know which facts
their tools can use. The outside importer is attested and unseen. The owner's request fires ADR-092's
capability trigger. I69, ADR-114 and ADR-116 continue to govern the standalone boundary, disclosure
and the choice of named views. This record extends ADR-116's original helper scope only for the named
new dialect facts and bounded tree reads in the design.

**Decision.**

1. LX-D1. Use a closed fact registry (`read`, `span`, `signature`, `refline`, `unresolved`,
   `check`, `docspan`, `links`, `deps`, `resources`, `inputs` and descriptive `module`).
   Each view declares the facts it needs. A decision record governs additions to the registry.
2. LX-D2. Generate the dialect matrix from evidence and expose it through `DialectInfo` and
   `fathom-lang capabilities`. States are proven, partial with measured coverage and a reason,
   ceiling with a reason and missing input, unmeasured, and not applicable. Compute view states from
   their prerequisites. The matrix is provisional and separate from the dialect level grades.
   Under T17, a proven links cell needs at least 200 native-attested sites. A measured result
   below that floor is partial and leads its reading with the count. The native population
   and all emitted sites have separate denominators. Under T18, before building a joiner, census
   the pinned corpus without writing it. Count the share its admitted plain forms can decide.
   Escalate below 20 percent before building.
3. LX-D3. Gate every applicable ring 1 pair. List any unmeasured pair in a debt file with its
   closing plan row. Require a state for all ring 1 dialects whenever a fact is added. A release
   fails when its debt covers a fact capability that an earlier release already shipped.
4. LX-D4. Use the two explicit rings in design §4. Ring 2 enters the same gate once ring 1 is green.
5. LX-D5. Read a tree through an `fs.FS` in memory with deterministic order, hard limits and
   explicit skips. Name-based cross-file matches are candidates with a strategy. The product owns
   resolved, typed and persisted answers.
6. LX-D6. Build syntax checks, tree views, structural delta, doc spans and bounded read windows
   first. Treat claims that need types, flow or build state as candidates or refuse them.
7. LX-D7. Record a ceiling with a census of what blocks a sound result and what would decide it.
8. LX-D8. Fix the acceptance bar before each reading and report misses as misses. Agent outcome
   claims require their own bench evidence.
9. LX-D9. Select by value at least 4, effort at most 3 and risk at most 2. Ring 1 parity is
   owner-prioritized and may proceed above that bar with a census first and a ceiling as an outcome.

**Alternatives rejected.** A second level scale would combine quality and capability and obscure their
evidence. A general query language and persisted tree index remain outside the door under ADR-116.

**Consequences.** LREG-20 and LREG-21 move to LX-5 and LX-27. HLP-6 moves to LX-4, and LX-1 with the
LX-7 readability recipe covers HLP-9. HLP-15 follows the matrix and gate within wave A. Provider and API
contract rows retain their own triggers. The Go runtime class has a separately reserved decision record.

**Decision models.** None applies. Facts, states and gates are computed from source and graded against
tests or pinned oracles. Provider `none` covers the implementation. Consumers opt in by invoking a view.

**Revisit when.** Ring 1 debt clears and the gate can extend to ring 2, a named use needs another fact
capability, or a calibration shows a published evidence class overstates coverage.

**Amendment 2026-12-01.** The design's ring 1 applicability table now governs the parity gate.
The `module` capability is descriptive and creates no debt. LX-10 and LX-12 cover the applicable
reference-line and unresolved pairs, and LX-28 to LX-32 own the remaining tool gaps.

**Amendment 2026-12-02 (F21).** LX-5a ships exact delta and document-scope residuals. LX-5b
censuses rename and attribution strategies after LX-43 under LU-D5. LX-4 proves request- and
reply-side cancellation for the shared supervisor. When review two finds a class review one missed,
that FIX gives the narrowing the integrator would recommend at the cap. The lane can take it immediately.

**Amendment 2026-12-02 (F26).** The five-round line-based delta trial reads MISS. Line ranges cannot
establish symbol ownership of an edit on a shared line. The rebuild depends on LX-54 exact-node
fingerprints and a native-node grader. LX-42 starts with exact file changes, then adds per-file delta
when that dependency is ready. LX-5a stays open and LX-5b remains after LX-43.

**Amendment 2026-12-02 (T22).** For a tool format, cross-file relations including file loads belong
to the links capability. Deps applies where a dependency reader reports relations outside links,
including language dependencies and Dockerfile build inputs. Compose, GitHub Actions and Kustomize
therefore read not-applicable for deps and keep their native link evidence. Kubernetes retains the
T12-R4 disposition. Helm, Terraform and CloudFormation retain the outstanding T12-R5 evidence.
LX-40c grades closures over the three pilot families' existing link arcs. A specification-fixed
default independent of other input is plain. Inherited and merged choices remain outside that scope.

**Amendment 2026-12-02 (T23).** T23 approves bounded tree reading and find in LX-4a under one acquired root,
with untrusted tree contents and a static filesystem during one read. LX-4c owns shared cancellation
and scoped SIGINT. LX-4b annotates witnessed paths and unambiguous line fields after both land.
The integrator sequences LX-4a and LX-3 by readiness. The first on main owns the single door
path-position function, which the other adopts.

**Amendments 2026-12-02 (T24, T25).** LX-32a admits Kubernetes YAML block mappings through
one decoded root decision. Plain `apiVersion` and `kind` select Kubernetes, competing roots
are refused, and flow-style roots carry an explicit unknown. T25 preserves the incumbent
route and output for every `.json` input in both modes. The differential covers the six pins,
CloudFormation goldens and all prior JSON controls. The reading and matrix reason disclose
the JSON population and scope. LX-32b owns decoding, root ambiguity and decoder-offset spans.

Image fields require an admitted grammar with zero false admissions against the pinned oracle.
Excluded references are explicitly unknown with all six fields empty. The four earlier corpus
receipts hold at 516 of 527 file agreements and 731 authored occurrences out of 733 native objects.
The final review compares the six-pin YAML replay with r4 and verifies the JSON differential.
Dockerfile output retains its separate byte-parity bar.

## ADR-119: Bounded standalone views for library use cases (2026-12-02)

**Status.** Accepted 2026-12-02 (owner direction, architect ruling). Amended 2026-12-23 by ADR-121 (one clause of Revisit when). **Type.** product / architecture.
Design [library use cases](docs/design/library-use-cases.md).
Plan [library excellence](docs/plans/library-excellence.md#use-case-wave).

**Context.** Consumers need dependency and impact maps, policy inputs, structural review and SQL
relationships and cross-format refactoring. ADR-092 and I69 keep the standalone boundary offline and stateless. ADR-114
requires explicit unknowns. ADR-116's row export can express these relationships. ADR-118
governs fact capability additions and measured admission.

**Decision.**

1. LU-D1. Ship facts, pure views, versioned exports and executable examples for existing consumers.
   Prove policy input with pinned OPA and Conftest, SQL with SQLite and DuckDB, bill of materials
   output with CycloneDX tooling, and graph export with a DOT golden and grammar test
   for LX-40.
2. LU-D2. Use bounded graph algorithms over dependency edges, links and written order edges,
   starting from the existing depgraph package. F19 adds a filter over import, embed, config-ref
   and build-input arcs. F33 sets the default to import, embed and build-input, with config-ref opt-in.
   The report states the selection.
   LX-42 and LX-43 include config-ref arcs by default in reverse.
3. LU-D3. Name the files and unknowns that prevent completeness. Reverse closure is stopped
   by skipped or unread tree files and files outside the set whose unknowns may name a tree
   file. A checked-in table classifies each unknown code with its reason and defaults to may
   when uncertain. A code enters the cannot class only if every emitter proves absence.
   F18 puts external-unpinned in the may class because a JavaScript workspace package can
   name a file within the tree. LX-40's reading reports the matching workspace count and
   LX-R27 records the follow-up. The exact core stops at a directory edge. Its later expansion adds only direct
   regular files, excluding _test.go, and discloses each file reached only that way and a directory-dependency stop. The result can
   then have both extra and missing entries. Other incomplete closures are lower bounds. F125 admits the
   unconditional Go directory expansion as exact in forward dependency-only closure with import
   and optional embed. Each member is a direct regular non-test Go file and each incoming followed
   edge is a built-in Go import. Every importer must have a governing manifest free of local
   replacements. `package-member` names each added arc. Conditional or refused directories keep
   `directory-dependency`. Default kinds and the other graph walks keep the directory stopper.
   F142 adds expansion of Go conditional directories under an explicit `-go-config` for
   the same forward dependency scope. A directory expands only when its members are known
   for that configuration and all other directory admission checks pass. Dotted tags are
   left undecided. The report names the configuration and refused directories keep their stop.
4. LU-D4. Verdict-shaped answers use yes, no and unknown. Expression and unknown values
   produce unknown in rule evaluation.
5. LU-D5. Candidate rows carry their strategy and measured precision for the language.
   Admission requires that strategy's named bar. F21 places exact matches, plain forms and closed
   admissions in the first bundle. Candidate, hint and inferred attribution layers follow separately.
6. LU-D6. A change takes two trees as directories or fs.FS inputs. The caller supplies each
   snapshot and the cookbook demonstrates acquisition.
7. LU-D7. Add fileclass, fingerprint and unit to the approved fact capability list. Register closure,
   cycles, paths, rollup, treedelta, review, neighbors, facts, sbom, occurrences and pathrefs as
   views. Add SQL DDL output to rows and DOT output to closure.
8. LU-D8. Derive each dialect's view state from the registered prerequisites. Mixed trees carry
   per-file gaps in required facts. The initial matrix records the views as planned.
9. LU-D9. Plan rename and move edits with file, line, column range, role and strategy for
   each site. The caller applies the edits. Verify structural preservation as yes, no or
   unknown for symbol set and dependency edges modulo the rename or move, signatures,
   syntax validity and external inputs. The library never edits files or asserts behavior
   preservation. The cookbook routes a typed-language rename to its language server and
   shows the library's cross-format planning and build-free verification.

**Alternatives considered.** A query engine, policy engine and persisted graph would duplicate
established consumers and cross the standalone boundary. The row and facts exports let those
consumers express the approved queries and decisions with their own engines.

**Consequences.** Promote LX-R2, LX-R6 and LX-R10 through the specified candidate and census
rows. Reserve LX-R18 through LX-R28. Helm chart units in LX-41 use a stated location basis. The pinned
native grade covers accepted charts. Refused charts get location units outside the grade. The design records the use cases, lane order and admissible
bars before implementation. Views that compose earlier views deliver when their sources land.
The approved fileclass and fingerprint facts enter the runtime matrix with LX-44 and LX-54
respectively. LX-54 adds optional fingerprint fields to lang.Symbol. Token reads are confined
to the standalone engine route, which uses one output struct and gates engine changes one at a
time. LX-42 and LX-43 use the hashes for moved-unchanged, renamed-unchanged and changed symbols.
LX-49 adds a duplicate-body query. LX-55 starts with a census. LX-40a adds any-of prerequisites,
lowering-only per-view evidence and distinct view debt (F22). LX-56 marks implied membership on rich
and declared edges, preserving written-import boundaries and existing pair bytes (F23). F24 schedules
closed JSON and tsconfig admissions and the Python root census. The initial LX-40 views ship with partial evidence and LX-56 debt
while the native closure claim remains open. Re-read after the Python initializer correction and
Go admission.

**Amendment 2026-12-02 (F31).** A filtered closure may use a reached file's optional scoped
edge-kind completeness. The scalar all-kind attestation keeps its meaning. LX-58 admits only
the sorted JSON embed and import scope. F31 assigned consumption to the first graph follow-up
after LX-40 and LX-58 land. Tree completeness awaited its census ruling.

**Amendment 2026-12-02 (T21).** Later position-bearing views share one authored byte range.
Zero-based start and end offsets identify the range. One-based lines and UTF-8 byte columns
carry the same exclusive end. Existing line fields hold and the schema states the units.
LX-55a ships lexical occurrence ranges and separate comment and string counts. LX-55b
adds measured written local path operands. LU-D5 retains roles, identity and planning until the
resolved precision and sealed move-pool evidence are available.

**Amendment 2026-12-02 (F33).** LU-D2 defaults to load arcs. Lane cap lands LX-40d after LX-40
and LX-58, as one bundle with two commits. The first owns F31 kind-scoped consumption. The
second adds separate `tree_complete` and table-classed stoppers in both directions.
Scalar `complete` still uses its existing contract. Require exact native tree-file closure per language
on every tree-complete result, with the share reported first. LX-63 admits literal valid UTF-8
paths without control characters. LX-61 supplies the JavaScript absence proof before
`external-unpinned` changes class. LX-57 and LX-62 remain reserved pending those rows and the two
F33 notes. LX-40b and LX-41 keep Go at package granularity.

**Amendment 2026-12-03 (T36).** A view can cap the evidence state inherited
by reader dialects outside the generated dialect table. A fallback cap needs
a reason and an open debt row. It lowers the derived state and retains the
view's existing runnable contract. A per-dialect evidence cap requires a
fallback cap for its view. The LAND-84 audit found generic read evidence
gave `rows` a proven state for 85 unregistered built-in dialects. Their
fallback records LX-49 as the row-export reading. Existing graph views
already derive an unmeasured fallback state.

**Decision models.** None applies. The views use deterministic source facts and pinned oracle
grading with provider none. Consumers opt in by invoking the views.

**Amendment 2026-12-12 (F223).** The `rows` fallback cap of T36 is withdrawn. `view.Rows` reshapes
the result with no branch on the dialect (HLP-3). Every listed dialect's samples round-trip, and
their join positions hold the E2 rule under test. LX-49 grades the query kit on three languages and
could not lift the capped cells. The cap mechanism stays.

**Decision models.** None applies: the state is derived from deterministic facts with provider none.

**Amendment 2026-12-03 (F57 D1).** Unit membership is a per-dialect fact capability named `unit`.
Its state records how the library partitions files into units against the ecosystem's native listing
on a pinned corpus. Bundle 1 covers Go packages, Go test units and Go modules. The `rollup` view
needs `read`, `deps` and `unit`. The `module` fact describes a file-level symbol.
Every ring 1 dialect carries `unit` as unmeasured debt. Rust, Java and the C-family dialects close
that debt with LX-14, LX-15 and LX-16 respectively. The remaining ring 1 debt closes with LX-41.
**Decision models.** None applies. Membership is a rule over the tree graded against native
listings. Provider `none` is the whole feature.

**Revisit when.** An attested consumer cannot express an approved relationship through the
rows export, or a replay shows that the completeness or precision evidence produced a wrong
consumer decision.

## ADR-120: The agentic-kit mirror holds only fathom's closure (2026-12-03)

**Status.** Accepted 2026-12-03 (owner decision, issue #413). **Type.** dependency / distribution.
Amends ADR-019 ("full mirror"), ADR-070 decision 8 ("agentic-kit's mirror stays a full copy") and, for the closure
check only, ADR-070 decision 5 ("fathom's gates never format, vet or test kit code").
Plan: `docs/plans/distribution.md` (DS-5). Reading:
`docs/bench/readings/ds-5-agentic-kit-closure-count-2026-12-03.md`.

**Context.** This repository is public, and since ADR-070 each kit mirror is packages of fathom's module, so
whatever a mirror holds ships in every module zip the Go proxy caches. ADR-070 decision 8 reduced the app-kit mirror
to fathom's build closure; the agentic-kit mirror stayed a whole copy, 2,454 files, of which fathom's Go code reaches
about 30 of some 230 package directories.

**Decision.**

1. The agentic-kit mirror holds only fathom's closure, computed by the same script as app-kit's
   (`scripts/kit-closure.sh`, now taking `--kit`), from the tree as it stands, never a hand list: (a) the kit packages
   in `go list -deps -test` of fathom's own packages; (b) the dependencies of every command fathom runs out of the
   mirror (`cmd/release-notes`, which the changelog check runs), (a) and (b) over five fixed GOOS/GOARCH pairs with
   each package's non-test files and `go:embed` targets; (c) every mirror path a non-Go file outside `third_party/`
   names, a name the mirror lacks failing, except a per-kit list of cited names that are not mirror files (`LICENSE`
   as ADR-019 quotes it, an elided path in a config comment, the renamed `go.mod`, `go.work`, `go.work.sum`) and the
   fixture names in `scripts/vendor-check_test.sh` and `testdata/`; a glob over the mirror root is a scope and keeps
   nothing; (d) the provenance and identity files and `fathom-pack/`; (e) the kit files a test of fathom reads by path
   (the decision tests `internal/decide/hexagonal_test.go` parses, the adapters read from every non-test `.go` file
   of `internal/decide` whatever its build constraints; two schemas `internal/semantic/producers_test.go` and
   `schema/labs/schema_test.go` compile); and, to a fixed point, for every kept `_test.go` from any source: the
   non-test files of its own package, that package's `testdata/`, the files of its directory it names by a string
   literal and the kit packages it imports with their dependencies, and for every kept `.cue` file the `.cue` files of
   each package of the kit's own CUE module it imports, with `cue.mod/module.cue`. So `go mod tidy` still resolves
   the module and a kept test compiles and runs. These test rules cover both kits: app-kit's keep list holds test
   files its stylesheet source globs name, and a new import in a kept app-kit test file widens app-kit's keep list.
   A reference through a symlink keeps the regular file it reaches; a symlink stays while its target is a kept file
   or a directory that keeps one (`.agents/skills` stays).
2. One committed include list, `third_party/agentic-kit.include` (a path or glob inside the mirror, a tab, a
   reason), keeps directories this repository's agents and readers are sent to by name, which (c) does not keep. A
   line that matches nothing or more than 50 files fails, and so does one over the mirror root or with a glob
   character in its first segment. It is seeded with `docs/project-intent/` only.
3. The list is committed as `third_party/agentic-kit.keep`; `task sync-kit` reduces a fresh copy to it whenever a
   kit has a keep list, `task vendor-check` compares only its paths, and `task scripts-check` runs `--check` for both
   kits. First run: 2,454 paths to 244 files and the one symlink. app-kit's keep list is unchanged byte for byte.
4. `--check` also runs `go build` and `go vet` over each reduced mirror, so a kept file whose package or import the
   closure dropped fails the gate and not a stranger's build. This narrows ADR-070 decision 5 for the closure check
   only: fathom's own fmt, vet and test steps still skip `third_party/`, and kit tests still run in the kit's CI (a
   `go test` of the reduced mirror is run by hand, not in the gate).

**Consequences.** The mirror is this repository's closure: it builds and vets on its own, and it is not a working
copy of the kit (work on the kit happens in the kit). A mirror path this repository starts to cite must be in the
mirror: the check fails on a name the mirror does not hold, and a new import or test reading a pruned file widens the
computed closure. A re-sync (`task sync-kit`, from the pinned commit) restores anything. Docs inside the kept files
may name pruned kit files; the pull request lists them and none is acted on. A file already pushed stays in the
history of a public repository; history is not rewritten, for ADR-070 decision 8's reasons. I15 compares both mirrors
on their keep lists.

**Decision models.** None applies: the closure is computed from `go list`, the repository's own text and a committed
list, with nothing to judge; provider `none` is the only path.

**Revisit when.** agentic-kit is published publicly (require its tagged module; the mirror goes), or the include list
grows past a handful of lines (the directory references it serves need a rule of their own).

**Addendum 2026-12-05 (LX-68, issue 433): a second reading beside the closure.** `scripts/kit-needs-check.sh`,
run by `task scripts-check` after both `kit-closure.sh --check` runs, reads each reduced mirror with `fathom-lang
needs -check` on a scratch copy of the tracked tree: the mirror is the provider, the command fathom runs out of it
(`cmd/release-notes`, `cmd/appkit`) is an `-entry`, and every path `kit-closure.sh --reasons` keeps for a reason
among (c), (d), (e) or include is a `-declared` line with those reasons. It fails unless the verdict is `pass`: the
reading is complete, nothing is absent, every file is proven or declared, and every declaration names a provider
file. What stays independent: the view's proof, without a toolchain, of every file kept only for reason a or b, and
absent under the any-tag rule. Files with reasons c, d, e or include are trusted from `kit-closure.sh`: for them the
check says only that they exist. Nothing is committed beside the keep list, and `kit-closure.sh` is not changed. What
it does not see: a file removed from a directory that still exists (the view's unit is the directory as found;
`kit-closure.sh --check` catches it here, since the tree lacks a manifest file); what a declared file needs (it is
not read); anything `complete` does not cover (a module outside the tree importing back, a `go.work` above the
root); and a reference that is not a Go import, declared and not proven (LX-69 closes at a ceiling with those
slices unbuilt, addendum 2026-12-12). Reading:
`docs/bench/readings/library-excellence/lx-68-needs-check.md`. Decision models: none applies; every answer is a set
comparison over files the view read.

**Addendum 2026-12-05 (LX-69a, issue 440): what a written path proves.** `kit-needs-check.sh` passes `fathom-lang
needs -written`, excluding `third_party/` and the kit's `SCAN_EXCLUDE` pathspecs of `kit-closure.sh` (a
`**/testdata/**` pathspec expanded to the outermost `testdata` directories). A non-Go mirror file whose path, written
from the repository root, occurs in a file outside the mirror and the exclusions is proven by that line (reason
`written path`), so its (c) declaration turns redundant: 17 on agentic-kit, 7 on app-kit. A Go file is never proven
this way; it is proven only as a member of a needed directory. Every (c) path stays declared, and `kit-closure.sh`
is not changed. A written path proves that the file is named, not that it is read or run: a name in a comment, a
changelog or a string counts; a file that lists the mirror's files (the keep lists, a manifest, a reading) would
prove every file it lists, which is why the caller excludes it; with a root below the repository root a
repository-root spelling can name a file of another tree; and a name that names nothing is counted
(`written_missing`), never a verdict. Relative spellings, globs, directories, CUE and stylesheet imports and test
reads stay declared: LX-69 closes at a ceiling with them unbuilt (addendum 2026-12-12), and the plan's LX-69e is the
F108 narrowing of conformance retention, not a reader of test reads. Reading: `docs/bench/readings/library-excellence/lx-69a-written-paths.md`.
Decision models: none applies; an occurrence is a byte comparison.

**Amendment 2026-12-06 (F108 and F108a, LX-69e).** For the consumer's conformance
source read, source (e) keeps only kit test files that call
`decisiontest.RunConformance` through the recorded import path. The
consumer test and closure generator share that predicate, including
import alias handling. Keeping a test file no longer keeps its whole
`testdata/` directory. Files that an independent closure source reaches
remain. Imports and package files of retained kit tests still support
build, vet and tidy. The consumer compiles retained tests through the
reduced-mirror check, and the kit runs its tests in its own gate.
The historical HK-3 inventory cites the upstream test at the recorded
pin. The ordinary written-path rule still applies to mirror citations.

**Addendum 2026-12-06 (F113, LX-70b).** Under `needs -check -exposure`,
a resolved consumer Go import supplies the exported package-level names
written as qualified identifiers through its known alias. A file that
refuses the alias or syntax check adds a reason and leaves a lower bound.
Blank imports are counted separately. The denominator is the provider's
exported package-level declarations from admitted non-test Go files,
excluding files that name the ignore tag. For an exact set an omitted name means
“not written by the consumer as a qualified name”. Method, field,
embedding, re-export, reflection and string uses are outside the reading.
A removal decision requires separate evidence. Decision models: none
applies; the report compares source names and records refusals.

**Addendum 2026-12-12 (LX-69, F179, F192, F214): references that are not Go imports close at a ceiling.** The unit
is the files of the 28 declared files (app-kit 7, agentic-kit 21) that an unbuilt slice would prove. No slice proves
10: relative spellings 1, test reads 6, following from a declared file 1, CUE imports 0, a command run from a script
or task file 0, patterns 1, directories 0. Directories cover 16 files as direct members and all 28 nested, with the
two provider roots, and prove none: under N5 a directory name is an edge whose target cannot be decided. Patterns
cover all 28 and 21 through a positive pattern. Under the literal reading 16 are provable, all through the guard
scope that names everything under the agentic-kit mirror. A pattern whose match set under its own reader is
everything under one directory is a directory name: in `internal/filter`, the reader of guard scopes, `D/**` and the
bare anchored `D` match the same files when D holds none of `*`, `?` and `[`. That rule was applied after the count,
and the reading prints both numbers. For patterns the reopen trigger fires when patterns that are not directory
names under that rule together prove 10 or more of the declared files; a check repeats the reading's method, and no
tool computes it. LX-69 also reopens when a kit is added, when the declared count rises above the pin of LX-69g
(`declared_count` in `scripts/kit-needs-check_test.sh`, 7 and 21, which fails the gate when a pin grows a directory
the builder keeps whole), or when the "Revisit when" above fires. The population is the two mirrors in this tree. No
reader is built. Reading: `docs/bench/readings/library-excellence/lx-69-non-go-references.md`. Decision models: none
applies; the ceiling is a count over files the view read.

## ADR-121: The standalone library builds capability ahead of consumers (2026-12-23)

**Status.** Accepted 2026-12-23 (owner direction, architect ruling under the owner's delegation of 2026-12-22). **Type.** product / architecture.
Design: [library vision](docs/design/library-vision.md) (canonical waves W0 to W6, its sections 1 and 6) and
[library platform](docs/design/library-platform.md). Data: `docs/design/library-vision-data.json`.
Plan: [library platform](docs/plans/library-platform.md) (LP2-).
Scope: the understanding library, meaning `pkg/lang` and its subpackages, `pkg/depgraph` and its subpackages, the
`fathom-lang` binary and the consumer helpers. Other members of the library family keep ADR-115 as written.
Answers OQ3 yes. Amends P20, I69, Vision 46 §7 clause 5 and its kill-date anchors, F97, F99, F100 (promoted), four
reading notes and the Node carve-out in the non-goals, ADR-063 O11, ADR-092 decision 10, its read guarantee and its
revisit, ADR-099 decisions 1, 7 and 12 and its Consequences, ADR-112 decisions 3 and 4 and its fourth revisit trigger,
ADR-114's revisit, ADR-115 decisions 1 to 3 and its revisit, ADR-116 decision 4, two of its alternatives and its
revisit, ADR-118 LX-D2 (the T18 floor), LX-D9 and its revisit, and ADR-119's revisit. The clause map lists every clause
amended. Clauses it does not list are kept.

**Request (2026-12-23).** "I want the next roadmap of how to execute this vision and make it ready for different tools
to utilize it for all sorts of different reason. I dont want to wait for specific subscribers or particular use cases
because they can't build the project unless the capability exists. ... speculate further ... its optimized vision and
roadmap for it on how to make this tool just absolutely excellent, and inspire even more capabilities, think about even
more use cases for it, and then also plan the roadmap on how to enable those sorts of use cases. In the future, we can
start actually building these different use cases out in different projects, but the capability set needs to be there,
and I believe this is a unique and really powerful feature set ... roadmap those features out and sort by how useful the
change is, how hard it is, what the risk is ... I want to have that plan ready to go and durable".
On 2026-12-22 the owner wrote: "I'll take your recommendations as the owner, architect, designer, and expert of this
project. You can make these decisions for me." (recorded here, from the owner's message of 2026-12-22)

**Context.** The library reads 121 dialects offline, each with a measured level (`pkg/lang/levels.json`), through 31
`fathom-lang` verbs and the proven helpers HLP-1, HLP-3, HLP-4 and HLP-15, and its answers state where they stop. What
holds it back is not parsing. No tag contains it: the newest release block is 0.26.0 of 2026-10-28, ADR-092 is dated
2026-11-04, 167 change fragments wait unreleased, and LIB-1 and LL-M7 are open. Gaps travel in nine shapes with no
record that says whether absence may be stated. Symbol, package and tree identity stop at a few languages. Graph
composition, rollup, review, SBOM and the SQL kit live in the binary's `package main`
(`docs/design/library-vision.md` §2).

Capability waits on consumers throughout the records. P20 asks for a named consumer. Vision 46 §7 clause 5 and F99
ask for a named consumer or ADR-115's wired first use with a 30-day use count. F100 and F97 wait on a consumer or
adopter naming a need in writing. ADR-092 and G50 stop new public surface if no outside module imports the door by
2027-05-04. ADR-099 holds the hazard Go API for a written consumer, the check kernel for the owner's ask, and limits
surface additions to what a named consumer needs until 2027-05-04. ADR-112 decision 3 held OQ3 for the owner's
one-line confirmation. ADR-115 decision 3, ADR-116 decision 4 and ADR-118 LX-D9 select only above a value, effort and
risk bar the owner applies. The revisit lines of ADR-114, ADR-116, ADR-117, ADR-118 and ADR-119 name a consumer. In the
registers, 21 of 31 entries in the library roadmap's section 7 and 9 of 26 in library excellence section 9 wait wholly
or partly on a consumer, an adopter, an importer or T-IaC (computed over the trigger column, 2026-12-23).

ADR-115 named the problem ("How can we have consumers if we don't offer it?") and kept a cut by counted use. With no
tag there is no version for an outside module to pin, LL-M7 has never read, and the only outside use is attested and
unseen, so a 30-day count measures release state, not worth. The owner's direction removes the consumer wait. It does
not remove the evidence: the library's edge is that its facts carry their gaps, its outputs are deterministic, and no
claim ships without a measurement.

OQ3 asks whether the check kernel is built in the library. The architect answered yes on 2026-11-14 and ADR-112
decision 3 waited on the owner's recorded line. The owner did not write "yes to OQ3". The owner delegated design
decisions to the architect on 2026-12-22, which makes the architect's yes the recorded answer.

ADR-099 and ADR-113 are still proposed. This record leans on four of their clauses and adopts them as its own rulings
(clause map) rather than accepting either record whole.

The ranking behind the plan (36 scored capabilities, 56 use cases, `docs/design/library-vision-data.json`) comes from
model-judged scores and critic findings, not outside use. It orders the work. It admits and cuts nothing. Capabilities
C37 to C39 were added after scoring and carry no score.

**Decision.**

1. LV-D1 *Capability is built ahead of named consumers.* A surface of the understanding library is admitted when all
   three hold. (a) A filed correctness reading passes its preregistered bar against an oracle fathom does not own: a
   native tool, recorded output of one, or real history. Seeded mutants and property tests may add to that reading and
   never replace it. (b) A first use is wired into `fathom-lang` or into a cookbook recipe the gate executes. (c) Its
   closure cost is measured in the bundle that adds it under ADR-092's T19 rule. A surface is cut in the next release,
   with a change note, when its reading sits below its bar for two releases or a decision record finds its maintenance
   cost exceeds its worth. Use counts come from public importer listings, are recorded beside each reading and never
   cut anything. Every trigger that waits on a consumer, adopter, importer, written ask or owner selection stops gating
   library capability (the clause map lists each). Where a trigger also names evidence, the evidence half still gates.
   A use case reads Ready only when its readiness probe, a gate-executed recipe over public surfaces only, passes.
   Registry additions governed here (ADR-118 LX-D1), each entering unmeasured: `coverage`, `segment`, `role`
   (extending fileclass and unit), `address`, `lineage`, `package`, `surface`, `suppression`, `policymatch`, `slot`,
   `callarg`, `supplychain`, `lockfile`, `licence`, `pathpattern`, `command`, `agentconfig`. Any other addition needs
   its own decision record.
2. LV-D2 *Order.* The release comes first: LIB-1 over green Linux CI, LIB-12's hosted notice, LL-M7 from a clean outside
   module. Then dependency order, then priority (reach over effort plus risk), with one delivery rule ahead of
   priority: every existing verb reaches Go, CLI, JSON-RPC and MCP callers, and the npm and Python wrappers ship, by the
   end of W1. This supersedes the order and held list of the first uplift plan and the owner selection of ADR-115
   decision 3, ADR-116 decision 4 and ADR-118 LX-D9. Their value, effort and risk ratings stay as ratings.
3. LV-D3 *Library work proceeds in the wave order of `docs/design/library-vision.md` section 6, which the platform plan
   follows.* ADR-116's pause on HLP-1 to HLP-4 was lifted on 2026-11-23. No other library program is paused.
4. LV-D4 *F100 is built* as `pkg/lang/supervise`, whose `Supervised` reader re-execs a supervisor entry point (a one-line
   hook in the embedder's main, or a `fathom-lang` binary pinned by digest). If the hook is not installed and no pinned
   binary is given, `Supervised` fails closed with a typed error and never reads in-process. The plain `Reader`, and
   every package the door, `view`, `coverage`, `change`, `claim`, `export` and `gittree` import, start no process. Only
   binaries and embedders that choose the process boundary import `supervise`. The name avoids shadowing the standard
   library's `runtime`.
5. LV-D5 *`fathom-lang serve`* answers JSON-RPC 2.0 over stdio. Methods are the verbs, every request names a tree
   digest, and answers are byte-equal to the one-shot verbs on the materialized tree. A session holds the base tree it
   opened and in-memory overlays derived from it (path-to-bytes changes, deletions or a unified diff, refused on context
   mismatch), each named by its own digest, none written to disk or kept after the session. An overlay is an immutable
   tree the caller names, not a synced editor document. A stdio MCP mode is generated from the same tool table. Both
   live in `pkg/lang/supervise`, reach no `internal/mcp`, no `net/http` and no socket, and write only to a caller-given
   writer or cache directory. In I69 and ADR-092 decision 4, "MCP" means fathom's `internal/mcp` and any MCP client or
   network transport. The stdio MCP mode generated from the tool table, in `pkg/lang/supervise` only, is the one
   exception. No package the door imports may contain it. I69 and the closure test's forbidden families apply to
   `supervise` and to every new package under `pkg/lang` and `pkg/depgraph`, each with its own allowed set in the
   closure test. The product keeps the indexed, cross-repository MCP surface.
6. LV-D6 *`pkg/depgraph` and `pkg/depgraph/compose` enter the compatibility surface at the provisional tier* with the
   first library tag. `InputKey` keeps byte compatibility. DEP-P1b still owns the CI kit's switch (ADR-114 DEP-D4).
7. LV-D7 *Three contract tiers.* Experimental is emitted only behind an explicit flag. Provisional may change in a
   minor release with a change note. Stable needs a reading at its bar and two releases without a break, and removal
   needs a contract major after one deprecated minor. The contract version is separate from the module version (one
   module, ADR-070). Every binary output carries one envelope: schema id, schema version, tier, provenance header,
   coverage, payload. For outputs that exist today, the envelope fields are added at the top level beside the current
   fields and nothing moves under `payload`. A Go package declares its tier in its package doc and in the API
   snapshot, and an experimental Go package lives under an `x/` path. Surfaces listed before this record settle by
   their recorded rule.
8. LV-D8 *OQ3 is answered yes, and typed claims live in the library.* HZ-13 to HZ-16, HZ-18 and LIB-10 are scheduled
   after HZ-3, HZ-4 and HZ-6, with their proof contracts unchanged except one element of HZ-14: the kernel's package
   is `pkg/lang/claim`, beside the claim checker, because `check` is a verb with no package. `pkg/lang/claim` imports
   only `pkg/lang`, `pkg/lang/iac` and `pkg/lang/coverage`. It evaluates facts, arcs and coverage records the caller
   supplies, never imports `pkg/depgraph`, `compose`, `supervise` or `export`, and keeps its own closure test (ADR-113
   decision 3). Claim kinds are structural and compose only through all, any, not and forall over a named set, as data,
   with no variables, recursion or user joins. A claim that a requirement, control or policy is met is a verdict and is
   refused (library vision LV-N3), so LP2-51 carries no `requirement-met` kind. ADR-092 decision 10 and ADR-063 O11
   now read: evaluation semantics, meaning the caller-driven kernel and the claim checker, may live in the library.
   Rule content, baselines, severity, waivers, crosswalks and the decision whether a violated check fails anything stay
   outside it. The kernel returns, per caller-supplied check, holds, violated or unknown with grounds and coverage
   (ADR-119 LU-D4). The product evaluates no resource rule and never reads a value (OQ3 part 2 and ADR-092 decision 7,
   kept).
9. LV-D9 *Non-goal readings.* "No transformation or migration engine" means rule-driven rewriting. Rename and move
   plans, edit receipts and the three-way splice are pure functions that return bytes or plans, write no file and
   assert no behavior preservation (ADR-119 LU-D9, as ADR-071 read the non-goal for readouts, and ADR-044 decision 1).
   `serve` is not an IDE language service: no document sync, push diagnostics, completion or language-server protocol.
   Law 4's no-net-tool-growth governs the product's MCP, hook and CLI surfaces. `fathom-lang` and the executed cookbook
   are the library's channel. A supervised read child or a batch shard belongs to one invocation the caller started,
   and `fathom-lang` never retries, schedules or resumes on its own.
10. LV-D10 *Held unchanged.* One module, with ADR-092's and ADR-113's split triggers. The T19 closure rule. ADR-114's
    per-file unknowns. ADR-116 decision 1 (no query language). ADR-119 LU-D3 completeness and LU-D9. No policy engine,
    rule corpus, resolver, toolchain run, plan, network or model at any site. No persisted or cross-snapshot index,
    daemon or hosted service in the library. OQ4: licence and catalog publication stay the owner's, with IF-6 and IF-11.
    Performance claims are baselined and frozen before they are advertised (ADR-112 decision 5). Market-absence
    statements stay hypotheses until checked against pinned primary evidence (ADR-112 decision 7).
11. LV-D11 *Node carve-out.* A Go release tool may assemble npm and Python wrapper packages around the static
    `fathom-lang` binaries: a manifest, a launcher of at most 50 lines a test holds, and TypeScript and Python type
    declarations generated as text from the embedded schemas. Fathom's build, gate and CI install, run and compile no
    Node, npm, TypeScript or pip. The first publication to a package registry is a release step the owner approves.
    Publication uses the registry's HTTP API from the Go release tool, or a manual owner step outside CI. Neither runs
    `npm`, `npx` or `pip`.
12. LV-D12 *T-IaC and OQ15 gate product delivery only.* Library computation that named T-IaC, OQ15 or "a consumer asks"
    no longer waits on it. Register entries that the platform plan supersedes flip to refused with a reason naming their
    LP2 row (its conflict table). The rest move on the evidence half of their trigger alone.
13. LV-D13 *Values stay withheld.* ADR-092 decision 7 holds. A slot value, a sizing number included, is returned only
    under `WithValues`, only from a closed allowlist of non-secret slots, and never to the product. A key name a pack
    call table declares is a name, emitted like a symbol name, and the threat model (LP2-34) states that exception
    before LP2-54 ships. A digest is emitted only for a file, a tree or a span holding no withheld scalar, because an
    unkeyed digest of a low-entropy value can be guessed offline. The seeded-secret corpus (LP2-31) grows with every new
    JSON field and checks every emitted digest against its seeds.
14. LV-D14 *A census share no longer blocks a correct reader.* The T18 census still runs before a joiner's first build.
    A share below 20 percent no longer stops a joiner whose precision bar passes: it ships with the matrix cell partial
    and the share leading its reading.
15. LV-D15 *Depth is worked from the first day.* Dialects are brought to named profiles in bands, through a harness whose grader decides and whose runner starts the cheapest model that suits the cell (`docs/design/language-bringup.md`). The harness is repository tooling. Fathom still never schedules or places work.
16. LV-D16 *Support is stated per version cohort.* A file that declares a version newer than the newest proven cohort reads partial with the ground `version-unmeasured`.
17. LV-D17 *Breadth before polish.* A row lands on main when its own proof passes, marked experimental where it is used. The corpus readings, more dialects and the reviewers' smaller notes of a wave are done together in one tuning pass once the wave's rows are in place. A surface leaves experimental only with its reading at bar, so LV-D1's admission rule is unchanged.

*Clause map.* "Amended" names the new reading. Clauses the map does not list are kept. Some kept clauses are listed
where this record relies on them.

| Record | Clause | Ruling |
|---|---|---|
| P20 | the library-family sentence | Amended: the understanding library builds ahead of named consumers under LV-D1. Other family members keep ADR-115. |
| Invariant I69 | whole invariant | Amended (LV-D5): "MCP" reads as `internal/mcp`, and only `pkg/lang/supervise` may hold the stdio MCP mode generated from the verb table. No package the door imports may. |
| Vision 46 §7 | clause 5 and the paragraph after it | Amended: clause 5 is met by LV-D1. Use counts are recorded and never cut. |
| Vision 46 §7 | clause 3 | Kept, read for the library as LV-D9: a new `fathom-lang` verb adds no tool to the product's default surface. |
| Vision 46 §7 | clause 4 | Kept. LV-D1 (a) requires an oracle fathom does not own. |
| Vision 46 roadmap | kill-date anchors | Amended: the 2027-05-04 library door sunset is struck. The other anchors are kept. |
| Vision 46 §12 | OQ3 | Answered yes (LV-D8). |
| Vision 46 §12 | OQ15 | Narrowed: satisfies T-IaC for product delivery only (LV-D12). |
| F99 | Do not build, Promote when, Drop if | Amended for understanding-library packages: LV-D1 admits and cuts them. Doors carved from product code keep F99 as written. |
| F100 | whole entry | Promoted (LV-D4). Its "Do not build" line is kept: the plain `Reader` starts no process. |
| F97 | Promote when | Amended for the library: the named-adopter half is void. IF-M2 still gates catalogs beyond the three. IAM statement facts are reader facts, not a contract catalog. |
| Non-goals | no IDE language services | Kept, with a note (LV-D9). |
| Non-goals | no transformation or migration engine | Kept, with a note (LV-D9). |
| Non-goals | no tool without call-log justification, no net tool growth | Kept, with a note scoping it to the product's surfaces (LV-D9). |
| Non-goals | no dispatch loop | Kept, with a note (LV-D9). |
| Non-goals | no Node toolchain | Carve-out widened by this record (LV-D11). |
| G50 | Kill | Amended: the 2027-05-04 no-importer sunset is struck. The kill becomes LL-M1 failing with no ruling, or two consecutive library tags cutting more surfaces than they keep. |
| ADR-044 | decision 1 | Kept, read as LV-D9: the splice returns bytes or a plan and writes nothing. |
| ADR-063 | O11 | Amended for the library only (LV-D8). The product never evaluates a resource rule. |
| ADR-092 | decision 4 | Kept, with "MCP" read as in LV-D5. Its forbidden families extend to every new package under `pkg/lang` and `pkg/depgraph`. |
| ADR-092 | decision 7 | Kept, restated in LV-D13. |
| ADR-092 | decision 10 | Amended (LV-D8). Its non-goal sentence is kept as read in LV-D9. |
| ADR-092 | read guarantee | Amended in its last sentence only: `pkg/lang/supervise` may start a supervised child, and the plain `Reader` still starts none (LV-D4). The deadline, abandon and busy rules and the stack guards are kept. |
| ADR-092 | Revisit when | Struck: "A consumer asks for another capability (F99)" and "No outside consumer has imported the door by 2027-05-04". Kept: the version conflict, LL-M6 and LL-M1 triggers. |
| ADR-099 | Status | Stays proposed. This record adopts, as its own rulings, ADR-099 decisions 8 and 12 as amended here. |
| ADR-099 | decision 1 | Amended in one sentence: the public Go API for hazard facts is scheduled as LP2-50, not held for a written consumer. |
| ADR-099 | decision 7 | Answered: the kernel is built, in `pkg/lang/claim` (LV-D8). Its no-product-evaluator and closed-algebra lines are kept. |
| ADR-099 | decision 8 | Adopted unchanged. A SARIF door means ingesting scanner findings. SARIF written from library outputs is an export, which ADR-040 called "a fine export later". |
| ADR-099 | decision 12 | Amended: new public packages under `pkg/lang` and `pkg/depgraph` follow LV-D1. A caller-supplied check is evaluated in `pkg/lang/claim` (LV-D8). Delivery stays in the product. |
| ADR-099 | Consequences | The named-consumer limit to 2027-05-04 is struck. |
| ADR-099 | Revisit when | The OQ3 trigger fired. The 2027-01-31 reading keeps its OQ15 half for product delivery. |
| ADR-112 | decision 1 | Kept as the evidence class (attested, unseen). It is no longer needed as a gate. |
| ADR-112 | decision 3 | Amended: the confirmation it waited on is the owner's delegation of 2026-12-22, and the kernel's package moves to `pkg/lang/claim`. |
| ADR-112 | decision 4 | Amended: the requirements sheet informs order and is not a gate. Requirements come from the use-case atlas and the three reference consumers. No private consumer detail is recorded (kept). |
| ADR-112 | decision 7 | Kept. The library vision marks each market-absence statement as a hypothesis. |
| ADR-112 | Status | Proposed becomes Accepted 2026-12-23 as amended. Its first revisit trigger fired. |
| ADR-112 | Revisit when | First trigger fired. Fourth amended: a request for another public door from the understanding library follows LV-D1, not F99. |
| ADR-113 | Status | Stays proposed. This record adopts, as its own rulings, ADR-113 decision 3 (the kernel's own closure contract) and decision 6 (family import tests with seeded forbidden transitive edges). |
| ADR-114 | Revisit when | Amended in one clause: "a consumer needs a new closed-set member" becomes "a reading finds a construct no closed-set member names". |
| ADR-114 (via `docs/intent/scope.md`) | `pkg/depgraph` outside the surface until DEP-P1b | Amended (LV-D6). |
| ADR-115 | decision 1 | Amended for the understanding library: admission is LV-D1. Other family members keep it. |
| ADR-115 | decision 2 | Amended for the understanding library: use counts are recorded and never cut. The cut is LV-D1's. |
| ADR-115 | decision 3 | Amended: ratings stay, the bar no longer excludes, and order follows LV-D2. |
| ADR-115 | decisions 4, 5 and 6 | Kept. BND-M1 and PF-M1 are use readings. Under LV-D1 their counts are recorded and never cut. ADJ-5 and ADJ-6 stay admitted through their wired first uses (the boundary gate, the fixture). |
| ADR-115 | Revisit when | Amended: the BND-M1 and PF-M1 trigger is void. The first-use trigger is kept. |
| ADR-116 | decision 3 | Kept for view helpers. Processes live only in `pkg/lang/supervise` (LV-D4), and new fact behavior enters through ADR-118's registry. |
| ADR-116 | decision 4 | Amended: order follows LV-D2. |
| ADR-116 | alternative: library MCP server | Amended: the stdio MCP mode of LV-D5 is admitted. A library MCP server with an index or persistence stays refused. |
| ADR-116 | alternative: in-memory index | Narrowed: a session holds one base tree and its in-memory overlays, each named by digest, none persisted. No index across sessions. |
| ADR-116 | Revisit when | Struck: "a written consumer requirement reorders the table" and "the HLP-3 surface has gone unused for one release". Amended: a cookbook recipe or reading, not a consumer, shows a question rows plus SQL or jq cannot express at acceptable cost. |
| ADR-117 | alternative and revisit | Kept: a consumer's wrong-decision report is evidence, not a gate. |
| ADR-118 | LX-D1 | Kept. LV-D1 names the registry additions this record governs. |
| ADR-118 | LX-D2 | Amended in the T18 escalation below 20 percent only (LV-D14). The T17 floor is kept. |
| ADR-118 | LX-D5 | Kept. Name-based cross-file joins (C24, C38 and C39 joins) are candidates with a named strategy. |
| ADR-118 | LX-D9 | Amended: the bar orders and no longer excludes (LV-D2). |
| ADR-118 | Revisit when | Amended: "a named use needs another fact capability" becomes "a plan row needs another fact capability". |
| ADR-119 | LU-D1 and LU-D7 | Kept. LU-D1's "existing consumers" are the established engines (OPA, Conftest, SQLite, DuckDB, CycloneDX tooling), not named users. LU-D7's registry grows through the additions in LV-D1. |
| ADR-119 | Revisit when | Amended in one clause: "An attested consumer cannot express" becomes "A cookbook recipe cannot express". The replay clause is kept. |

**Decision models.** None applies. Every record the library emits is computed from bytes and graded by oracles, and
law L3 of the library vision bars a model at any site, so provider `none` is the whole path and there is nothing to opt
out of. A consumer may put a model on top of the library's output, in the consumer. The measurement that proves no model
entered is the reproducibility reading LP2-7: equal inputs and an equal reader give byte-equal outputs across runs and
machines. The ranking that orders the work came from judged scores, and no judged score admits, cuts or gates a surface.

**Alternatives rejected.**
- *Keep the consumer gates (ADR-115 as written).* Before a tag, counted use is zero by construction. Wins if: two
  consecutive library tags cut more surfaces than they keep, which would show that readings alone admit what does not
  hold.
- *Admit on a reading alone, with no wired first use.* A surface no verb or executed recipe reaches is dead code (I59).
  Wins if: never.
- *Admit on a property test or self-generated mutants alone.* Both are oracles fathom owns, and Vision 46 §7 clause 4
  asks for one it does not. Wins if: never as the sole evidence.
- *Ship each surface stable from the start.* It freezes designs no caller has tried. Wins if: never. A tier costs one
  schema field.
- *Answer OQ3 no and ship truth tables as fixtures only.* Class semantics without evaluation semantics are ambiguous,
  and they change together. Wins if: the kernel's recorded maintenance cost exceeds its worth under LV-D1, or claim
  data needs variables.
- *A library MCP server with an index or persistence.* It duplicates the product. Wins if: a cookbook recipe cannot be
  answered within one session over one base tree and its overlays at a stated cost.
- *A read-only language-server projection of `serve`.* Editor change notifications would make the library hold
  document state, which the kept IDE non-goal refuses. Plugin authors map `serve` answers to their editor. Wins if:
  that non-goal is revisited by its own record.
- *A nested module or a separate repository for the platform.* Wins if: ADR-092's version-conflict trigger or ADR-113's
  independent-cadence trigger fires.
- *Cut on use counts.* Wins if: never as the sole rule. Counts are recorded beside every reading.

**Consequences.** The landing edits the Status line of each amended record (ADR-063, ADR-092, ADR-099, ADR-112,
ADR-114, ADR-115, ADR-116, ADR-118 and ADR-119), the decisions index, and the intent, vision and design text listed in
the landing's edit list. Register rows the platform plan supersedes flip to refused with a reason naming their LP2 row.
New packages (`coverage`, `compose`, `change`, `claim`, `export`, `supervise`, `gittree`) spend closure budget, and each
joins the closure test with its own allowed set. The door has zero headroom, so the identity work stays pure functions
in `pkg/lang`, and each package re-reads the budget in the bundle that adds it. The product does not change: it never
opts into values, never evaluates a resource rule and keeps its MCP surface. No surface claims adoption. Readings and
wired first uses are the only evidence any surface carries, and the outside importer stays attested and unseen. The
risk that well-measured surfaces go uncalled is real and accepted. Tiers and the two-release cut bound its cost.

**Revisit when.**
- Two consecutive library tags cut more surfaces than they keep (LV-D1).
- A wave's exit proof fails twice (LV-D2).
- Gate or CI capacity cannot carry a wave beside product work (LV-D3).
- The re-exec hook cannot be made to work on a supported platform, or `Supervised` is found reading in-process (LV-D4).
- MCP specification churn costs more than one change per release (LV-D5).
- An embedder reports a break the provisional tier did not announce (LV-D6).
- A stable surface needs a contract major within a year of its promotion (LV-D7).
- A recipe the kit needs cannot be expressed in SQL over rows within a stated cost, or claim data needs variables (LV-D8).
- A splice result is committed wrong by a caller and traced to the library (LV-D9).
- A wrapper package needs a step that runs Node or pip in build, gate or CI (LV-D11).
- A coverage reading finds one false `vouched`, or the seeded-secret corpus finds one leak or one guessable digest:
  that family demotes, and the cut rule applies to it.
- The first stable contract major: the one-module decision is read again.

## ADR-122: Allow more grammar memory in one supervised CLI child (2026-12-28)

**Status.** Accepted 2026-12-28 for LX-54t, provisional. **Type.** product / architecture.
Amends rule 6 of `docs/design/lang-library.md` for the standalone command only.

**Context.** The LX-54q revisit fired. A dense TypeScript source and a second
registered input, a large Python dictionary, hit the grammar limit inside the
file limit. The public reader has no process it can kill. The CLI already has
a child watchdog, a deadline and a parent that can kill and reap a child.
Parallel tree reads and the result cache make a process-wide increase unsafe.

**Decision.** The operator can opt in to 65 through 256 whole MiB per grammar
module on extract, at, outline, window, links and inventory. A request for
64 MiB preserves the default. No library option, daemon setting or served
request can raise it. A raise requires a separate process. Archive shards,
in-process reads and WASI are excluded. A raised tree uses one worker.
A caller asking for more workers gets a usage error. The choice of limit is
part of the file cache key, including for a lowered engine.

The parent and child each check the budget before a raised read.
The child also checks the immediate parent PID passed at launch. This
catches accidental direct invocation. It does not authenticate a local caller. Budget
one slot per live module, one grow copy, and two slots per operation that
could reach the hard backstop before the parent kills the child. Divide the
per-file deadline plus the kill margin by the live backstop, rounding down.
Cap the raised tree worker's per-file deadline at the ordinary 30 seconds.
Keep the whole-tree deadline independent of the per-file deadline.
Reserve at least 1 GiB for other
allocations, or 3.65 times the module size with a 25 percent margin rounded
up to MiB, whichever is greater. At the default timings a 256 MiB request
requires 3,984 MiB. This is an admission estimate. The watchdog enforces
the actual process ceiling. The raised child uses Go's default collector
settings and sets the allocator limit before opening any runtime. A hard
backstop ends that child after the answer is flushed. The parent reaps it
before accepting another read.

**Alternatives.** Raising all processes would expose every library consumer
to additional memory pressure. It would need a kill boundary in the library.
Multiple raised workers require measured aggregate admission first.

**Decision models.** None. The user's explicit budget, file limits and
supervision timings determine admission with provider none.

**Revisit when.** A registered file still hits the raised ceiling, observed
overhead exceeds the reserve, a raise is needed on another path, or the
allocator, parser pool, collector, watchdog, backstop or restart policy changes.
