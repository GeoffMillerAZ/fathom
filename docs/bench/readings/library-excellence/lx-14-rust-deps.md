LX-14 count, 2026-12-02: plain forms decide 25.6 percent of 32,771 dependency sites (24.5 percent without D1); 33 of 503 files (6.6 percent) are syntax-clear and non-vacuous. A holdout reading is owed.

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
