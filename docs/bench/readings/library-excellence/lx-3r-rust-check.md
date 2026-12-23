# LX-3r Rust syntax check, judged by rustc

The delivered `fathom-lang check` reads Rust with the pinned tree-sitter grammar. The judge is rustc 1.97.0's parser (`RUSTC_BOOTSTRAP=1 rustc -Z parse-crate-root-only`, each file alone, with the edition its crate declares). It loads no module, expands no macro and resolves no name.

## Subjects and method

Sixty files per repository, ranked by a seeded digest of the path, from:

- clap-rs/clap at 275db34ea9ac56b0f07bba784ab77a535bb492cc
- crossbeam-rs/crossbeam at 2a23da62714c3cc5a068941ca6cf7e5a73a1d03b
- rust-lang/regex at fde4946d4a3cb367338a21493ec91ec7106a12b4
- BurntSushi/ripgrep at 496a9db8afade4e21334133af92fabff15f7cf4e
- serde-rs/serde at 0233d417233589e5429d6235cacdb93d738d543a
- tokio-rs/tokio at dd77de25ced8055364479293555b3f9d306463b9

Each original gets up to two sites of each of four edits: closing-delimiter deletion, mid-token truncation, stray-token insertion and operator duplication. rustc decides what every mutant is. The replay is `lx-3r-rust-check/replay.py`; no subject code is committed. This is a development population: no Rust holdout was drawn.

## Result

<!-- lx3-syntax-table:begin -->
Replay population: 3240 cases, 3207 applicable, 33 with no edit site, 360 accepted originals, 0 rejected originals, 2572 rejected mutants.

| Dialect | Accepted originals | False alarms | Accepted mutants with an error | Raw detected / rejected mutants | Uncovered | State |
|---|---:|---:|---:|---:|---:|---|
| rust | 360 | 1 | 6 | 2555 / 2572 | 0 | partial |
<!-- lx3-syntax-table:end -->

Per-case receipt SHA-256 `96beb0631a72ab4510e60f149ac18b7b3eff0526046763c01e98f3d21d26b015`.
Count receipt SHA-256 `87bd527c9365bfd77598da09d3e29983f7c8461e738274e0fc5b75c3db76687f`.

## What is wrong or missed

- False alarm, one file: clap's `tests/builder/ignore_errors.rs`, where the grammar misreads raw strings inside a `str![[...]]` macro call. rustc accepts the file.
- Missed, 17 mutants: a stray `;` or `let` where rustc wants an item (the grammar takes an empty statement there), a doc comment with nothing to document, and an unclosed delimiter inside a large `macro_rules!` body in crossbeam's `select_macro.rs`. A clean verdict is therefore not proof that rustc parses the file.
- Reported but accepted by rustc, 6 mutants: five edits inside `macro_rules!` matchers, where rustc takes any token tree, and the file of the false alarm.
- A clean verdict says nothing about names, types, borrows or macro expansion.
