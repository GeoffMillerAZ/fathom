# LP2-157: Rust occurrences against the proc-macro2 lexer

Measured 2026-12-25. Native side: the `proc-macro2` 1.0.107 token stream with `span-locations`, built with rustc 1.101.0.
Groups are walked. Keywords of edition 2021 and lifetimes are left out. A `doc` identifier made from a doc comment is left out.

Every `.rs` file of these four crates was read, with no sampling.

| Crate | Tag | Commit | License | `.rs` files |
|---|---|---|---|---|
| clap-rs/clap | v4.5.38 | 6b12a81bafe7b9d013b06981f520ab4c70da5510 | MIT or Apache-2.0 | 321 |
| BurntSushi/ripgrep | 14.1.1 | 4649aa9700619f94cf9c66876e9549d83420e16c | MIT or Unlicense | 98 |
| serde-rs/serde | v1.0.219 | 49d098debdf8b5c38bfb6868f455c6ce542c422c | MIT or Apache-2.0 | 188 |
| tokio-rs/tokio | tokio-1.45.0 | 00754c8f9c8cd0c10fd54e5304cb9cb95a759d53 | MIT | 709 |

| Measure | Result | Bar |
|---|---|---|
| files | 1316 | at least 500 |
| files read | 1316 (1.000) | at least 0.95 |
| read files with exactly the native ranges | 1316 (1.000) | 1.000 |
| native identifier ranges | 420496 | |

## Limits

- The match is by spelling and claims no binding.
- A word that a later edition reserves, such as `gen`, is read as a name. `async`, `await`, `dyn` and `try` are keywords also in files of edition 2015.
- The reader does not check escapes or literal suffixes, so it may read a file that `proc-macro2` refuses. No file of these crates was refused by either side.

## Rerun

Build `calibration/oracles/lang-library/lp2-157`. Clone the four crates into an empty folder at the tags above. Then:

```sh
python3 -I calibration/oracles/lang-library/lp2-157/native.py BINARY CLAP RIPGREP SERDE TOKIO > rows.jsonl
FATHOM_LP2157_INPUT=rows.jsonl go test ./pkg/lang/view -run TestRustOccurrencesAgreeWithLexer -v
```

The folders are named `clap`, `ripgrep`, `serde` and `tokio`. The recorded digest of the rows is in `pkg/lang/view/testdata/rustoccurrences/pinned.json`.
