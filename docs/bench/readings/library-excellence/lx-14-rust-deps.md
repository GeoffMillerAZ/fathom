MISS (inconclusive), 2026-12-02: 7 of 503 development-pool files read complete, under the 100 complete graded files B1 and B2 require; 0 module edges outside the source file's crate file set in 570 and 0 wrong pins in 330 external edges; B1 per-file soundness ungraded; a holdout reading is owed.

Count: plain forms decide 25.6 percent of 32,771 dependency sites (24.5 percent without D1); 33 of 503 files (6.6 percent) are syntax-clear and non-vacuous.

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
- D1 is not built. The result contract admits `runtime` edges for Go alone (`result.go` `addEdge`, and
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
