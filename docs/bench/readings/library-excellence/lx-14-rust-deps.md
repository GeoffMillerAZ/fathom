MISS (inconclusive), 2026-12-03, round 4b: 9 of 503 development-pool files read complete (round 4: 12; round 1: 7), under the 100 complete graded files B1 and B2 require; 0 module edges outside the source file's crate file set in 113 and 0 wrong pins in 146 external edges; B1 per-file soundness ungraded; a holdout reading is owed.

Count: plain forms decide 25.6 percent of 32,771 dependency sites (24.5 percent without D1); 33 of 503 files (6.6 percent) are syntax-clear and non-vacuous.

Sections 1 and 2 are round 1 as committed; its first line read: "MISS (inconclusive), 2026-12-02: 7 of 503 development-pool files read complete, under the 100 complete graded files B1 and B2 require; 0 module edges outside the source file's crate file set in 570 and 0 wrong pins in 330 external edges; B1 per-file soundness ungraded; a holdout reading is owed." Section 3 is the round 2
addendum, dated 2026-12-02, after an independent review of the round 1 reader; sections 4 and 5 are the round 3
and round 4 addenda, and section 5 ends with the round 4b narrowing commit. The round 4 first line read: "MISS
(inconclusive), 2026-12-02, round 4: 12 of 503 development-pool files read complete (round 1: 7), under the 100
complete graded files B1 and B2 require; 0 module edges outside the source file's crate file set in 213 and 0 wrong
pins in 146 external edges; B1 per-file soundness ungraded; a holdout reading is owed." The round 2 first line read: "MISS (inconclusive), 2026-12-02, round 2: 12 of 503
development-pool files read complete (round 1: 7), under the 100 complete graded files B1 and B2 require; 0 module
edges outside the source file's crate file set in 217 and 0 wrong pins in 146 external edges; B1 per-file soundness
ungraded; a holdout reading is owed."

## 1. Count before build

Taken before any reader code, with a scratch harness that is not committed. The harness parsed each `.rs`
file with the repository's pinned tree-sitter Rust grammar (`internal/extractor/tsengine`, blob `rust`) and read
each `Cargo.toml` as TOML. It ran no cargo, read no lock, and checked no file's existence beyond listing the pool.

Pool (ruling D4, `calibration/oracles/deps-rust/pins.json`): ripgrep 14.1.1 at
`4649aa9700619f94cf9c66876e9549d83420e16c` (98 files), clap v4.6.1 at `ac5fda6a799e4c640d671edd1111d4a5e723dc1a`
(329 files), itertools v0.15.0 at `37bd72aa6d58e594711d127b52418ca5e58b6091` (76 files, the newest release tag's
peeled commit). 503 files pooled. itertools is under the 100-file per-repository minimum the design note sets, so
any per-repository figure for it is inconclusive.

### Classes (K2)

Each construct gets at most one class. A file's set is the union over its constructs.

| Class | Rule | Files (pooled) | ripgrep | clap | itertools |
|---|---|---:|---:|---:|---:|
| `edition` | E1: edition not a literal in the package's own `[package]` (inherited or missing) | 329 | 0 | 329 | 0 |
| `macro` | E8: a macro outside the closed list, a scoped macro name, an item-position invocation, a non-listed macro inside a listed one's tokens, or a listed name in a package with `#[macro_use]` or a `macro_rules!` of that name | 282 | 59 | 161 | 62 |
| `runtime` | E4/D1: a path whose first segment is `std`, `core`, `alloc`, `proc_macro` or `test` and is bound by nothing else | 236 | 66 | 120 | 50 |
| `attr` | E8: an attribute outside the closed list, or `derive` naming a trait outside its list | 150 | 12 | 134 | 4 |
| `macro-colons` | E8: `::` in a listed macro's token tree | 89 | 6 | 83 | 0 |
| `glob` | E4: `use x::*` | 70 | 25 | 41 | 4 |
| `attr-colons` | E8: `::` in an attribute | 62 | 1 | 56 | 5 |
| `parse` | E9: a tree-sitter ERROR or MISSING node, or not UTF-8 | 13 | 0 | 13 | 0 |
| `mod-attr` | E2: a bodiless `mod` with an attribute other than `cfg` or `path` | 9 | 4 | 4 | 1 |
| `embed` | D2: `include!`, `include_str!`, `include_bytes!` | 6 | 5 | 0 | 1 |
| `extern-crate` | E4/L1: `extern crate` | 3 | 2 | 0 | 1 |
| `build-value` | E7: a `build` value other than `false` (on the package's target roots) | 2 | 2 | 0 | 0 |
| `bare` | E4(c): a first segment bound by nothing in the file, not a prelude, primitive, dependency key or member name | 1 | 0 | 1 | 0 |
| `path-attr`, `inline-mod`, `git-source`, `workspace-dep`, `member-glob` | E2, L2, E5(c), E5(d), E6 | 0 | 0 | 0 | 0 |

The `macro` class splits by first reason (files): listed name rebound in the package 131, a `macro_rules!` of the
file's own 127, any other unlisted name 80, a scoped name 57, nested 3, item position 1.

### Shares (K3, K4)

Files. Syntax-clear means no class; non-vacuous means at least one `mod`, `use` or multi-segment path. Syntax-clear
is an upper bound on `complete`.

| Pool | Files | Syntax-clear, D1 | Clear and non-vacuous, D1 | Clear and non-vacuous, without D1 |
|---|---:|---:|---:|---:|
| ripgrep | 98 | 21 (21.4%) | 20 (20.4%) | 7 (7.1%) |
| clap | 329 | 0 (0.0%) | 0 (0.0%) | 0 (0.0%) |
| itertools | 76 (under minimum) | 14 (18.4%) | 13 (17.1%) | 3 (3.9%) |
| Pooled | 503 | 35 (7.0%) | 33 (6.6%) | 10 (2.0%) |

Sites. A dependency site is each construct the exact core must decide: each bodiless `mod`, each first segment
of a `use` item or of a multi-segment path in code, each macro invocation, each attribute, each `extern crate`,
and the build-input of a target root with a `build` value. A site is decided when it carries no class, its file
carries no file-level class (`edition`, `parse`, `member-glob`), and, when its first segment is a candidate (not
`crate`, `self`, `super`, `Self` or a binding in the file), the file has no glob import.

| Pool | Sites | Decided, D1 | Decided, without D1 | Largest undecided reasons (D1) |
|---|---:|---:|---:|---|
| ripgrep | 8,766 | 5,776 (65.9%) | 5,566 (63.5%) | macro 2,330; candidate under a glob 498; `::` in a macro 52 |
| clap | 20,396 | 0 (0.0%) | 0 (0.0%) | inherited edition 20,396 |
| itertools | 3,609 | 2,626 (72.8%) | 2,456 (68.1%) | macro 927; candidate under a glob 24 |
| Pooled | 32,771 | 8,402 (25.6%) | 8,022 (24.5%) | inherited edition 20,396; macro 3,257; candidate under a glob 522 |

Files blocked by runtime names alone (D1's lever): ripgrep 13, clap 0, itertools 10.

### Levers (K5, D1 basis)

Single class removed, files that become clear and non-vacuous: `macro` 83 (ripgrep 31, itertools 52), `edition`
41 (all clap), `glob` 6, `attr` 2, `embed` 2, `attr-colons` 1, every other class 0.

Greedy cover (each step at least 2 percent of 503 files): `macro` +83 to 116 (23.1%), then `edition` +102 to 218
(43.3%), then `attr` +62 to 280 (55.7%). Per repository after three: ripgrep 54/98, clap 159/329, itertools 67/76.

### Instrument limits

- Bindings are the union over the whole file (items, `use` leaves and aliases, generic parameters, `extern crate`
  names, `macro_rules!` names), not per scope. That over-binds, so it can only raise syntax-clear.
- Single-segment names in types and expressions are not candidates in the count. Outside a glob or a macro they
  compile only when bound or in the prelude.
- A target table without `path` maps to its default location (a spec-fixed default, rule h).
- A package's own lib name counts as a member for every file of the package.
- Two harness bugs were fixed on its first run, before any share was computed: a `use` list holding an `as`
  clause, and the `auto*` switches (ripgrep sets `autotests = false`). The macro split and the site table were added
  after the file shares were seen. They change no class.

### Gate

The brief's decision gate counts sites: plain forms decide 25.6 percent pooled (24.5 percent without D1), at or
over 20 percent, so this lane builds the exact core. The design note's K4 file gate (20 percent of files, pooled
and per repository) is not met: 6.6 percent pooled, clap 0 percent, itertools under its file minimum. Where the
two conflict the brief's rules win. The file shares already bound the reading: at most 33 complete files on this
pool, under the 100-complete-file minimum B1 and B2 carry, so any bar reading on this pool is inconclusive.

## 2. Reader and bars

Built after the gate, in `pkg/lang/deps` (`rust.go`, `rust_cargo.go`, `rust_paths.go`), with no import of
`internal/fusion` (D5). It reads `.rs`, `Cargo.toml`, `Cargo.lock` and `.cargo/config*` bytes inside the root
and runs nothing (T1). Rust stays unmeasured: no admission is set, so every file also carries
`unmeasured-reader` unless the caller passes `TrustUnmeasured("rust")`. The reading below uses that option.

What it reads exactly, and what it leaves unknown:

- E1: the package's own literal edition (2018, 2021, 2024), literal target paths, default targets under the
  `auto*` switches, and a named target without `path` at its spec default. Anything else makes the package's
  files unknown.
- E2: a bodiless `mod` at a file's top level with no attribute but `cfg`, to exactly one of `x.rs` and `x/mod.rs`
  in the directory the file owns. A file's place in its crate is found by walking those declarations up to a
  target root. A file in no crate, in two crates, or in a package holding `#[path]` or `include!` reads unknown.
- E3: `use` paths and code paths through `crate`, `self`, `super`, a `mod` binding or a `use` binding, inline
  modules included. Scope is lexical up to the module boundary. Each module file entered is a file edge; the
  final segment adds nothing; a name not declared as a module stops the walk (re-exports add nothing).
- E4 to E6: an unbound first segment is unknown under a glob or a non-listed macro in scope; else a member's lib
  name (E6, the package's own lib for its non-lib targets) is a file edge to its root; else a dependency key is
  read per E5 (path dependency to its lib root, crates.io pin to `cargo:<package>` with the lock's single
  crates.io version, unpinned otherwise; git, registry, workspace, conflicting and patched keys unknown); else a
  prelude name for the edition or a primitive gives no edge; else unknown.
- D1 is not built in round 1 (round 2 builds it, section 3). The result contract admits `runtime` edges for Go alone (`result.go` `addEdge`, and
  `validEdge` checks the Go inventory), and this lane may not edit it. `std`, `core`, `alloc`, `proc_macro` and
  `test` therefore read `unsupported-construct`. The count's "without D1" column is the one this reader can reach.
- D2: an embed or `include!` in expression or item position reads unknown. Round 1 missed one place: an
  attribute value (`#![doc = include_str!("../README.md")]`) passed as a listed `doc` attribute and added neither
  an edge nor an unknown, and the package scan matched `include!` only. Round 2 (A1) reads any macro inside an
  attribute value as unknown and scans for all three include forms. E7: a target root of a package with a default `build.rs` has a
  `build-input` edge to it; `build = false` gives none; any other value is unknown. E8 and E9 as written.

### Bars

| Bar | Result | Sample |
|---|---|---|
| B1 zero oracle direct edges missing from complete files | Ungraded. dep-info gives each crate's module file set, not a file's own edges. | 7 complete files (minimum 100, 50 with edges): inconclusive |
| B2 zero wrong file targets among complete files | 0 wrong of 16 module edges | 7 complete files: inconclusive |
| B2 module targets, every file (not a bar) | 0 of 570 module-walk edges outside the source file's crate set (ripgrep 333, itertools 237). The oracle grades crate membership only: an edge to the wrong file inside the same crate would pass this check. | |
| B2 pins against O1 | 0 wrong of 330 pinned external edges (all ripgrep); 0 unmatched keys | 330 of 100: met |
| B3 byte-identical | Identical over two runs and a second checkout path, all 503 files | met |
| B4 complete share | 7 of 503 (1.4%): ripgrep 4/98, clap 0/329, itertools 3/76. Sound, low coverage cannot be claimed while B1 is ungraded. | |
| B5 | Not reached: no B1 or B2 miss was observed. | |
| Holdout | Not run in this lane (ruling D4). Owed. | |

Unknowns on the pool (code: occurrences, files): `unsupported-construct` 5,003 in 483 files;
`unbounded-glob` 206 in 29; `parse-error` 13 in 13 (all clap); `external-unpinned` 2 in 2 (itertools has no
lock). File-level causes: clap's inherited edition 316 files, ripgrep files in no plain crate 5, ripgrep's
`build = "build.rs"` 2 roots, itertools files in no plain crate 2.

Oracle recall proxy (not a bar): of the non-root module files dep-info lists, a reader file edge reaches 76 of 80
in ripgrep, 49 of 51 in itertools and 0 of 178 in clap.

### Instruments

- O1 and O2 run under `calibration/oracles/deps-rust/oracle.py` with rustc and cargo 1.98.1 installed by explicit
  version into a scratch `RUSTUP_HOME`, `RUSTUP_TOOLCHAIN=1.98.1`, an isolated `CARGO_HOME`, on scratch copies of
  the subjects. O1 ran on ripgrep only: clap's and itertools' readings carry no pinned external edge. The lock's
  sha256 was the same before and after. Both ripgrep and clap carry a `.cargo/config.toml` (`[target]` rustflags,
  `[resolver]`); neither changes resolution, and neither subject was excluded.
- O2 (D3): `rustc --emit=dep-info` per crate root cargo metadata names, no build script, no externs, run plain and
  with `--cfg test` plus every feature, unioned. Proven first on the reader fixture
  (`pkg/lang/deps/testdata/rust/ws`): it lists `src/main.rs`, `src/a.rs`, `src/b/mod.rs`, `src/b/inner.rs` and
  the `cfg(test)` child `src/t.rs`, the set the fixture was written to have. dep-info gives no file-to-file
  edges, so B1 stays ungraded; the fallback (rust-analyzer with build scripts and proc macros off) was not tried
  in this session.
- O3: `TestRustClosedListProbe` (opt-in, `FATHOM_LX14_RUSTC`) imports every prelude name per edition, every
  primitive and every listed macro unqualified under rustc 1.98.1, with negative controls. It passes. Attribute
  names are not probed.
- D5: `internal/fusion` `TestRustDepsDifferential` records 3 disagreements, all on the reader fixture and all
  reader-only: a member lib edge (E6), an expression path walking two modules (E3), and a `mod` child that
  defines nothing (the product has no anchor to draw to). The two product fixtures agree.

## 3. Round 2 addendum (2026-12-02)

The review found false-complete shapes in the round 1 reader. Round 2 fixes them (part A), then adds two rules the
count ranked (part B): ruling D1 and the inherited edition. The pool, its pins, the oracles and the bars are
unchanged; the reader is re-run on the same 503 files. The bars were fixed before round 1 and do not move.

### What changed

| Item | Change | Test |
|---|---|---|
| A1 | A macro inside an attribute value (`#![doc = include_str!(..)]`) reads unknown; the package scan matches `include!`, `include_str!` and `include_bytes!` | `TestRustSoundnessRound2` (three include and attribute cases) |
| A2 | Only type-namespace items (struct, enum, union, trait, type) bind a path head. rustc 1.98.1 resolves `hex::encode` to the crate past a `fn`, `const` or `static` named `hex`, and fails past a struct, enum, trait, type or union of that name. The item lookup also took a `fn`'s return type for its name, which round 1 hid | `TestRustSoundnessRound2` (A2 cases) |
| A3 | A `use` of the walked name, or any glob, in the walked module scope reads unknown | `TestRustSoundnessRound2` (A3 cases) |
| A4 | A `[lib]` or target table with its own `edition` reads its files unknown; another member's lib name binds only through a path dependency the importing package lists | `TestRustSoundnessRound2` (A4 cases) |
| A5 | This reading: the round 1 first line and the bars table now say the module check grades crate membership | — |
| (found in B) | A one-segment use leaf (`use x as y;`) resolved its head twice and lost the edge at `y::` paths | `TestRustOneSegmentUseLeaf` |
| B6 | D1: `std`, `core`, `alloc`, `proc_macro`, `test` read `runtime` (`rust:<name>`) against `pkg/lang/deps/internal/rustruntime` (pinned to rustc 1.98.1, checked against `lib/rustlib`), unless a dependency key, member, `extern crate` rename in the package or binding in scope has the name | `TestRustRuntimeNames`, `TestRustRuntimeEdgeAdmission`, opt-in `TestRustClosedListProbe` |
| B7 | `edition.workspace = true` reads the literal `[workspace.package]` edition of the root whose literal members list names the package | `TestRustInheritedEdition`; opt-in `TestRustEditionMatchesCargoMetadata` |

### Before and after

Round 1 is the committed round 1 reader; round 2 is the head of this round. Clear and non-vacuous here is the
reader's own: complete with at least one edge.

| Pool | Files | Complete, round 1 | Complete, round 2 | Complete with an edge, round 1 | Complete with an edge, round 2 |
|---|---:|---:|---:|---:|---:|
| ripgrep | 98 | 4 | 12 | 3 | 12 |
| clap | 329 | 0 | 0 | 0 | 0 |
| itertools | 76 (under minimum) | 3 | 0 | 1 | 0 |
| Pooled | 503 | 7 (1.4%) | 12 (2.4%) | 4 | 12 |

| Unknown code | Round 1 (occurrences, files) | Round 2 (occurrences, files) |
|---|---|---|
| `unsupported-construct` | 5,003 in 483 | 2,365 in 476 |
| `unbounded-glob` | 206 in 29 | 175 in 23 |
| `parse-error` | 13 in 13 (clap) | 13 in 13 (clap) |
| `external-unpinned` | 2 in 2 (itertools) | 0 |

Steps on the way, complete files pooled: round 1 7; after part A 3; after D1 12; after the inherited edition 12.

- Part A cost 4 files: ripgrep `tests/hay.rs` and three itertools files read unknown once the package scan matches
  `include_str!` and `include_bytes!` (itertools `examples/iris.rs`, ripgrep's `tests` and `crates/core`).
- D1 unlocked 9 ripgrep files and gives 220 `rust:std` edges (ripgrep 218, clap 2).
- The inherited edition decides clap's 8 packages, but the same include scan then holds 310 of clap's 329 files
  unknown (`src/lib.rs` carries `#![doc = include_str!("../examples/demo.rs")]`, and its tutorial and cookbook modules
  include example sources). No clap file reads complete.
- File-level unknowns after round 2: clap 310 plus 13 parse errors, itertools 76, ripgrep 33. Of these, the
  include scan accounts for clap 174, itertools 74 and ripgrep 28; the rest are files in no plain crate and the
  round 1 causes.

### Bars, round 2

| Bar | Result | Sample |
|---|---|---|
| B1 zero oracle direct edges missing from complete files | Ungraded, as in round 1: dep-info gives each crate's module file set, not a file's own edges. | 12 complete files (minimum 100, 50 with edges): inconclusive |
| B2 zero wrong file targets among complete files | 0 outside the crate file set of 29 module edges (all ripgrep). The oracle grades crate membership only: a wrong file inside the same crate would pass. | 12 complete files: inconclusive |
| B2 module targets, every file (not a bar) | 0 of 217 module-walk edges outside the source file's crate set (all ripgrep), same caveat | |
| B2 pins against O1 | 0 wrong of 146 pinned external edges (ripgrep 137, clap 9); 0 unmatched keys. O1 ran on clap this round. | 146 of 100: met |
| B3 byte-identical | Identical over two runs and a second checkout path, all 503 files | met |
| B4 complete share | 12 of 503 (2.4%): ripgrep 12/98, clap 0/329, itertools 0/76. "Sound, low coverage" cannot be claimed while B1 is ungraded. | |
| B5 | Not reached: no B1 or B2 miss was observed. | |
| Runtime edges (D1, not a bar) | 220 `rust:std` edges, no oracle grades them; the O3 probe checks every pinned name is under the 1.98.1 `lib/rustlib` and links as `extern crate` (except `test`) | |
| Inherited edition (item 7) | 0 of 19 packages differ from `cargo metadata --no-deps` (ripgrep 10, clap 8 inherited, itertools 1) | every package of the three subjects |
| Holdout | Not run (ruling D4). Owed. | |

### A counterfactual, not a claim

Taken after the numbers above, with the committed reader changed in a scratch tree only: if the package scan
matched `include!` alone (the attribute rule of A1 already reads a file's own `include_str!` and `include_bytes!`
unknown, and E8 reads them unknown elsewhere), the pool reads 45 complete files (ripgrep 13, clap 29, itertools
3), with 0 module edges outside the crate file set in 1,139 and 0 wrong pins in 460. The committed reader keeps the
scan the round 2 brief rules.

### Instruments, round 2

- Reader: a scratch harness (not committed) reads every `.rs` file of the three pinned subjects with
  `TrustUnmeasured("rust")` and writes the `oracle.py grade` JSONL.
- O1 and O2 as in round 1, rustc and cargo 1.98.1 by explicit version in a scratch `RUSTUP_HOME`. O1 ran on
  ripgrep and clap; each `Cargo.lock` sha256 was the same before and after.
- A2's rule was checked first against rustc 1.98.1 on a scratch crate named `hex` with each item kind.

## 4. Round 3 addendum (2026-12-02)

The round 2 review asked for two changes and no wider rule. No count changed in round 3 (round 4 changed the first line).

| Item | Change | Test |
|---|---|---|
| 1 | The dependency-edge schema admits runtime edges for `go` against `#GoRuntime` and for `rust` against `#RustRuntime` (`rust:` plus the five names of `pkg/lang/deps/internal/rustruntime/crates.txt`, generated by `rustruntime/schema.go`), for no other dialect | `TestDependencyEdgeSchema` (valid `rust:std`; invalid `go:fmt` on a Rust file, `rust:std` on a Go file, `rust:serde`), `TestRustRuntimeTargetSchemaMatchesPinnedInventory` |
| 2 | When the walked name has no `mod` declaration in the scope a path walks into, any `extern crate` in that scope reads the walk unknown (beside the round 2 checks there: a bare `macro_invocation`, a `use` leaf that does not parse, a glob, or a `use` leaf binding the walked name). A walked name with a `mod` declaration skipped every one of these checks; round 4 (section 5) closes that | `TestRustSoundnessRound3` (a renamed `pub extern crate regex as foo;` in `prelude.rs`, and `pub mod __private { pub extern crate core; }` reached from another file) |

The same harness re-read the same pinned pool with and without item 2: 12 of 503 files complete, 12 with an edge,
`unsupported-construct` 2,365 in 476 files, `unbounded-glob` 175 in 23, `parse-error` 13 in 13, identical both ways.
No pool file walks a path into a scope that holds an `extern crate`, so the oracles were not re-run.

## 5. Round 4 addendum (2026-12-02)

The round 3 review asked for two cuts in `childAt` (`pkg/lang/deps/rust_paths.go`), both making a module walk read
unknown, and no wider rule. Where the review allowed a narrower condition, the simpler one that cannot miss was
built.

| Item | Change | Test |
|---|---|---|
| 1 | The scan of the scope a path walks into now runs before the walked name's `mod` declarations are counted, for every count. The rule as built: the walk reads `unsupported-construct` when that scope holds any `extern crate`, any `macro_invocation`, any `expression_statement`, or any `use` declaration with a leaf that does not parse, a glob leaf, or a leaf binding the walked name (in either namespace). Otherwise the declaration count decides as before: none is a local item (no edge), one plain declaration (no attribute but `cfg`) is the module, anything else is unknown. A glob is not exempt beside a declared module, though the declaration shadows it | `TestRustSoundnessRound4`: a cfg-gated `pub mod foo { .. }` beside a cfg-gated `pub extern crate regex as foo;`, and beside `pub use regex as foo;` (both unknown); a declared module beside `pub use regex::*;` (unknown); control: a lone cfg-gated `mod foo` stays complete. `TestRustExactCore`: the fixture's `tests/smoke.rs` gains an unknown at line 8 (`helpers::go()` under `use app_glob::*;`) |
| 2 | An item scope holds an `expression_statement` only for an item-level `m!(...);` (tree-sitter-rust v0.24.2), so any `expression_statement` there counts as a macro invocation, whatever it holds | `TestRustSoundnessRound4`: `macro_rules! reexport { .. pub extern crate regex as foo; .. }` with `reexport!();` (unknown, failed before) and `reexport! {}` (unknown, held before) |

Before the fix, four of the six round 4 shapes read complete with no `cargo:regex` edge (both item 1 inputs, the
glob shape and `reexport!();`); the control and `reexport! {}` held.

### Before and after, round 4

The same scratch harness read the same 503 pinned files at the round 3 head (merged with main) and at the round 4
head. Output is byte-identical over two runs.

| Measure | Round 3 | Round 4 |
|---|---:|---:|
| Complete files (ripgrep, clap, itertools) | 12 (12, 0, 0) | 12 (12, 0, 0) |
| Complete with an edge | 12 | 12 |
| `unsupported-construct` (occurrences, files) | 2,365 in 476 | 2,369 in 476 |
| `unbounded-glob` | 175 in 23 | 175 in 23 |
| `parse-error` | 13 in 13 | 13 in 13 |
| Module-walk edges graded (B2, every file) | 217 | 213 |
| Pinned external edges | 146 | 146 |
| `rust:std` runtime edges | 220 | 220 |

Four walks changed, all in ripgrep files that already read unknown: `crates/cli/src/lib.rs` lines 139 and 140 and
`crates/cli/src/pattern.rs` line 5 walk into `escape` and `hostname` beside `pub use crate::{escape::{escape, ..},
hostname::hostname, ..}`, and `crates/matcher/src/lib.rs` line 39 walks into `interpolate` beside `use
crate::interpolate::interpolate;`. Each `use` leaf binds a function of the module's name, so the walk now reads
unknown. No edge was added: every round 4 edge is a round 3 edge with the same source, target and line.

### Bars, round 4

The oracles were not re-run. The complete files are the same 12, and the round 4 edges are a subset of the round 3
edges, which round 2's O1 and O2 graded with no miss. The grade is per edge, so the counts follow from the subset.

| Bar | Result | Sample |
|---|---|---|
| B1 | Ungraded, as before | 12 complete files: inconclusive |
| B2 zero wrong file targets among complete files | 0 outside the crate file set of 29 module edges. The oracle grades crate membership only: a wrong file inside the same crate would pass. | 12 complete files: inconclusive |
| B2 module targets, every file (not a bar) | 0 of 213 module-walk edges outside the source file's crate set, same caveat | |
| B2 pins against O1 | 0 wrong of 146 | 146 of 100: met |
| B3 byte-identical | Identical over two runs, all 503 files | met |
| B4 complete share | 12 of 503 (2.4%) | |
| B5 | Not reached | |
| Holdout | Not run (ruling D4). Owed. | |

### Round 4b, the narrowing commit (2026-12-03)

The fourth review found one remaining way to a false complete: an attribute or derive in the scope a path walks
into may be a procedural macro that writes `pub use regex as foo;`, and `childAt` never checked attributes. The
check that decides a file's own attributes is now a pure `rustAttrListed` in `pkg/lang/deps/rust.go`, which
`rustRead.attribute` calls. The scan of the walked scope in `childAt` reads the walk `unsupported-construct` when
it holds an `attribute_item` or `inner_attribute_item` that `rustAttrListed` rejects: no `attribute` node, `::`,
a macro in the value, a non-identifier head, a derive outside the closed derive list, or a name outside the closed
attribute list. `cfg` is listed, so a cfg-gated `mod` alone still walks.

| Input in `src/prelude.rs` | Test | Before | After |
|---|---|---|---|
| `#[go] pub fn h() {}` | `TestRustSoundnessRound4` | complete, no `cargo:regex` edge | unknown |
| `#[derive(Reexport)] pub struct S;` | `TestRustSoundnessRound4` | complete, no `cargo:regex` edge | unknown |
| cfg-gated `pub mod foo { .. }` and `#[go] pub fn h() {}` | `TestRustSoundnessRound4` | complete, no `cargo:regex` edge | unknown |
| `#[inline] pub fn h() {}` (control) | `TestRustSoundnessRound4` | complete | complete |
| `#[derive(Debug)] pub struct S;` (control) | `TestRustSoundnessRound4` | complete | complete |

The same scratch harness read the same 503 pinned files at the round 4 head (merged with main) and with this
commit. Output is byte-identical over two runs. O2 (`rustc --emit=dep-info`, 1.98.1) was re-run on ripgrep, the
only subject with graded module edges, and graded both readings; it reproduced the round 4 numbers.

| Measure | Round 4 | Round 4b |
|---|---:|---:|
| Complete files (ripgrep, clap, itertools) | 12 (12, 0, 0) | 9 (9, 0, 0) |
| Complete with an edge | 12 | 9 |
| `unsupported-construct` (occurrences, files) | 2,369 in 476 | 2,427 in 479 |
| `unbounded-glob` | 175 in 23 | 175 in 23 |
| `parse-error` | 13 in 13 | 13 in 13 |
| Module-walk edges graded (B2, every file) | 213 | 113 |
| Module-walk edges graded in complete files | 29 | 17 |
| Pinned external edges | 146 | 146 |
| `rust:std` runtime edges | 220 | 220 |

All 100 dropped edges are ripgrep module walks that pass through the crate root `crates/printer/src/lib.rs` or
`crates/searcher/src/lib.rs`, whose `#[macro_use]` (both roots) and `#![cfg_attr(docsrs, ..)]` (printer) sit
outside the closed attribute list. The only other unlisted attributes in those two crates are the `#[macro_export]`
items of their `macros.rs`, which no dropped walk enters. Three files that read complete in
round 4 now read unknown: `crates/printer/src/path.rs`, `crates/printer/src/stats.rs` and
`crates/searcher/src/sink.rs`. No edge was added: every round 4b edge is a round 4 edge with the same source,
target and line.

| Bar | Result | Sample |
|---|---|---|
| B1 | Ungraded, as before | 9 complete files: inconclusive |
| B2 zero wrong file targets among complete files | 0 outside the crate file set of 17 module edges. The oracle grades crate membership only: a wrong file inside the same crate would pass. | 9 complete files: inconclusive |
| B2 module targets, every file (not a bar) | 0 of 113 module-walk edges outside the source file's crate set, same caveat | |
| B2 pins against O1 | 0 wrong of 146 (O1 not re-run: the external edges are unchanged) | 146 of 100: met |
| B3 byte-identical | Identical over two runs, all 503 files | met |
| B4 complete share | 9 of 503 (1.8%) | |
| B5 | Not reached | |
| Holdout | Not run (ruling D4). Owed. | |
