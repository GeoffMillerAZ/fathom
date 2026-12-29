# Scope: current boundaries

Part of the scope router, `../scope.md` (the goal index, the compatibility surface and every section's member).

## Current boundaries

- Standalone grammar memory (ADR-122, provisional). Only the six supervised
  CLI commands named in ADR-122 can opt in above the 64 MiB default. A
  raised read has one worker. The library and daemon retain their limits.

- Languages: Go via `go/parser`; every tree-sitter language (Python, JS/TS, Ruby, Kotlin,
  Java, C, C++, C#, Rust, Scala, PHP, Bash, Lua, …) on wazero (`internal/extractor/tsengine`,
  ADR-048), no CGO (ADR-066); HCL, Kubernetes YAML, CUE, Markdown, `go.mod` natively; tool identity for
  Helm, kustomize, compose, OpenAPI, generated files. Evidence: `docs/architecture.md`
  "Extraction", ADR-021.
- Surfaces: 57 CLI verbs (`fathom help`, counted 2026-09-02; ADR-029 adds `harness`);
  MCP over stdio and HTTP with the full registry, an eight-tool default agent surface and a
  21-tool extended one (ADR-053), which
  now serve annotations and a generated `outputSchema` (`docs/mcp-tools.md`); Go client
  `pkg/client`; the Observatory console on app-kit (`cmd/fathom/console_*.go` over
  `internal/console` projections; `observatory*.go` renderers), plus
  opt-in loopback `theme-guide` over synthetic models (docs/app-kit.md). The guide is
  experimental, source-preserving, separate from daemon startup and not runtime settings.
- Store: pure-Go SQLite in WAL mode, the only on-disk backend; one shared fleet store
  served by one always-on loopback daemon (`serve-http`, `127.0.0.1:7575`) under launchd.
  Evidence: ADR-020, ADR-025, `Taskfile.yml` deploy.
- Harnesses: Claude Code (SessionStart, PreToolUse, PostToolUse, Stop, SessionEnd,
  PreCompact hooks) and Codex (AGENTS.md stanza, `fathom prime`, MCP) both verified live;
  Claude Code reads the AGENTS.md stanza natively (≥2.1.277, ADR-059).
  Under ADR-029 the harness is data in `internal/harness`: Gemini CLI ships `unverified`
  until a real session's beats verify it; Cursor and Copilot are data rows; tiers C/D are
  documented rows. Evidence: `docs/adoption/claude-code.md`, `docs/adoption/codex.md`,
  `docs/vision/25-harness-port.md`.
- Findings loop: an external review kit's findings are importable (`fathom findings
  import`, subject-bound, tier-capped by producer) and served at the edit alongside
  governing rules; fathom never approves, disputes, tailors, or closes one on its own
  authority — the review kit stays the organizational record. Evidence:
  `docs/vision/30-findings-loop.md`, ADR-040.
- Fleet: the repositories on this workstation, reconciled by `fathom fleet reconcile`
  (20 on 2026-09-02, 19 drifted on the dry run; nothing applied). Evidence:
  `CHANGELOG.md` 2026-08-13.
- Substrate: `agentic-kit` and `app-kit` as in-tree mirrors that are packages of fathom's one module (import paths rewritten, each pinned by its `.vendor-commit`). Evidence: ADR-009, ADR-019, ADR-070.
- Platform: macOS only in practice (launchd daemon, TCC, code signing); no CI runner
  exists (`scripts/ci.sh` is the CI helper, nothing invokes it).
- Index snapshots and environment daemons: designed and parked (`docs/design/index-snapshots.md`, ADR-069
  decisions 11 to 15). Today no index snapshot is exported, imported, or served from a lineup, and fathom serves one
  loopback daemon per workstation. The owner prioritizes the work; the earliest start is after war1 lands and
  RT-M1 reads. Phase start triggers and kills: `docs/vision/38-proof-layer-roadmap.md` section 9.4. The environment
  daemon (F74) also waits on the owner's answer to U1. Its goal, provisionally G38, is opened with the next free
  goal id when phase 1 starts.

## Provisional surfaces (LP-8 consumer helpers)

Not yet compatibility surface (CH-D5, CH-D6, `docs/design/consumer-helpers.md`). Each settles when the LP-8 readings pass and one release has shipped, and until then may change in a minor release. Surfaces added after ADR-121 (2026-12-23) declare one of three tiers in their schema, or a Go package in its package doc and API snapshot with experimental packages under an `x/` path (LV-D7): experimental (emitted only behind an explicit flag), provisional (may change in a minor release with a change note) and stable (a reading at its bar and two releases without a break, removal only by a contract major after one deprecated minor). The contract version is separate from the module version.

- `view.ReadTree`, its option, result and skip types, and `fathom-lang find` JSON Lines (`schema_version` 1) are provisional. Evidence: `TestLX4TreeOrderAndLimits`, `TestLX4FindJSONLinesGoldenAndLimits`, the published find schema and `TestLangAPISnapshot`.
- `pkg/lang/view` exported Go API and the `fathom-lang at` JSON (`schema_version` 1: `path`, `start`, `end`, `status`, `enclosing`, `touched`, `complete`, `error`), either may change in a minor release. Evidence: `TestLangAPISnapshot` (`view.txt`), `TestAtJSONGolden`, `TestViewClosure`.
- `view.Delta` and its types, and the `fathom-lang delta` JSON (`schema_version` 1), are provisional. Its exact entries carry changes in admitted Go and Python tokens or authored fingerprint context, and Markdown section levels and body text with an attested identity; repeated Markdown names use `heading_path` when the source-tiled path distinguishes them. A path change can reflect an ancestor edit rather than a change to the section's own text. Its residuals name the evidence that is unavailable. Evidence: `TestDeltaRingOneGoldens`, `TestDeltaExactPathsAndStdin`, `TestLangAPISnapshot` (`view.txt`), and the pinned LX-5a, LX-54d and LX-74d native replays.
- `view.Outline` and its types, the `fathom-lang outline` text form and JSON (`schema_version` 1: `files` of `path`, `error`, `outline`), and the JSON Schema `fathom-lang schema outline` prints and `docs/schema/fathom-lang/outline.schema.json` publishes; any may change in a minor release. Evidence: `TestOutlineTextGolden`, `TestOutlineJSONGolden`, `TestOutlineNestedGolden`, `TestSchemasCoverEveryJSONTag`, `TestLangAPISnapshot` (`view.txt`).
- `fathom-lang extract -rows` JSON Lines (`rows_version` 2: the `header`, `file`, `symbol`, `reference`, `unresolved`, `fact`, `note`, `site` and `syntax_error` rows and their fields), `view.Row`, `view.Rows`, `view.Header` and `view.WriteJSONLines`, and the JSON Schemas `fathom-lang schema extract|rows|at` prints and `docs/schema/fathom-lang/` publishes; any may change in a minor release. Evidence: `TestRowsJSONGolden`, `TestSchemaSubcommandGoldensAndPublishedCopies`, `TestSchemasCoverEveryJSONTag`, `TestRowsLosslessGoldens`, `TestLangAPISnapshot` (`view.txt`).
- `fathom-lang deps -rows` JSON Lines (`rows_version` 2: the `header`, `file`, `edge`, `unknown` and `skip` rows and their fields), `deps.Row`, `deps.Rows`, `deps.Header`, `view.WriteLines`, and the JSON Schemas `fathom-lang schema deps|deps-rows` prints and `docs/schema/fathom-lang/` publishes; any may change in a minor release. Skip rows follow all file rows and are identical to tree companion skips. The nested `deps` document stays compatibility surface and is unchanged. Evidence: `TestDepsRowsJSONGolden`, `TestDepsWithoutRowsUnchanged`, `TestDepsRowsLossless`, `TestRowsVersionPinned`, `TestDepsSchemasCoverEveryJSONTag`, `TestRowsCarryEveryJSONTag`, `TestLangAPISnapshot` (`deps.txt`, `view.txt`).
- `fathom-lang deps -tree` and its `deps-tree` companion JSON schema are provisional. The tree reads the plain repository once, binds the exact transport bytes, inventory, skips and `Reader.Dialects()` table, and records a caller commit only as asserted caller input. The inventory digest is dropped. Evidence: `TestDepsTreeMatchesExplicitValuesAndBindsCompanion`, `TestDepsTreeExportsEveryLimitSkip`, `TestDepsTreeRowsCarryCompanionSkipsAndRebuild`, `TestDepsTreeImportChangeChangesTransportDigest`, `TestSchemaSubcommandGoldensAndPublishedCopies`, `TestLangAPISnapshot` (`deps.txt`).
- `fathom-lang check` JSON (`schema_version` 1, one verdict per file) and its published JSON Schema may change in a minor release. Evidence: `TestCheckJSONGolden`, `TestCheckDiagnosticsAndStrictExit` and `TestSchemaSubcommandGoldensAndPublishedCopies`.
- `examples/lang/agenttools/tools.json` (`schema_version` 1: the `name`, `description`, `input_schema`, `command`, `output`, `exit_codes` and `example_input` of each agent tool definition) and the recipes of `docs/use-cases/library-agent-cookbook.md`; either may change in a minor release. Evidence: `TestAgentCookbook`.

## Provisional capability metadata (LX-1)

ADR-118 adds `lang.DialectInfo.Capabilities` and `fathom-lang capabilities`
JSON (`schema_version` 1). These describe standalone fact evidence, rollout
rings, view prerequisites and delivery, and may change in a minor release.
Each view's prerequisite state is computed independently of its delivery.
`TestCapabilitiesTableMatchesEvidence`, `TestCapabilitiesRegistryAndEvidence`,
`TestCapabilitiesDispatch` and `TestLangAPISnapshot` cover this surface.
