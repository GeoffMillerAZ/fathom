# LX-54r Rust fingerprints, judged by rustc's lexer

`body_fingerprint`, `signature_fingerprint` and `context` for Rust hash rustc-style tokens of the symbol's node: comments that are not doc comments and all whitespace are dropped. The judge is rustc 1.97.0: a proc macro built by the replay asks rustc for the token stream of the same node on both sides of an edit, so the hashes are never compared with the scanner that made them.

## Subjects

Every tracked `.rs` file of the six LX-3r pins (clap, crossbeam, regex, ripgrep, serde, tokio): 1816 files. Every third file is also read after `rustfmt` (`max_width=60`) and after small edits inside up to six of its symbols: a split operator, a changed digit, a longer string, an added comment, a renamed binding, an added `!` and added line breaks. No subject code is committed. This is a development population: no Rust holdout was drawn. The replay is `lx-54r-rust-fingerprints/replay.py`.

## Coverage

Symbols with a signature value. A field or enum variant carries none, as in Go: its owner's body value covers it.

| Cohort | Eligible | Emitted |
|---|---:|---:|
| Rust pooled | 35837 | 43630 |

7276 of the symbols without a value are fields and variants.

## Agreement with rustc

14162 symbol pairs, each comparing body and signature together.

| Edit | Both equal | Both changed | Equal here, rustc differs only by trailing commas | Equal here, rustc differs | Changed here, rustc equal |
|---|---:|---:|---:|---:|---:|
| rustfmt | 7485 | 822 | 3229 | 0 | 0 |
| added comment | 1249 | 7 | 0 | 0 | 0 |
| added line breaks | 642 | 22 | 0 | 0 | 0 |
| split operator | 4 | 99 | 0 | 0 | 0 |
| changed digit | 2 | 170 | 0 | 0 | 0 |
| longer string | 1 | 96 | 0 | 0 | 0 |
| renamed binding | 0 | 207 | 0 | 0 | 0 |
| added `!` | 6 | 121 | 0 | 0 | 0 |

The third column is a deliberate rule, not an error of the hash: a comma before a closer is layout in Rust unless it makes a one-element tuple or a macro reads the group, and those two cases keep it.

## Limits

- `context` was not judged by this replay; hand-written tests cover it. It holds the item's attributes and doc comments, each enclosing block's header and every enclosing inner attribute. It does not hold `use` declarations, the manifest, features or `cfg` values, so an equal value does not mean equal behavior.
- Where it cannot tell that a `}` ends a neighbouring item, `context` takes in more than governs the symbol, so a neighbour's edit can change it.
- Equal values are equal tokens. A derive or attribute macro can see a dropped trailing comma; `line!`, `column!` and panic locations see layout.
- A file with a syntax error the grammar reports carries no values. A form rustc rejects that the grammar accepts (LX-3r) can carry one.
- `delta` does not yet compare Rust through these values: `pkg/lang/view` names its dialects and was out of this change's reach.
