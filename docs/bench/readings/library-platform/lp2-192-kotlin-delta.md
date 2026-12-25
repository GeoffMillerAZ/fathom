# LP2-192 Kotlin delta entries against the Kotlin compiler

Read 2026-12-25. Every mark of the row is met, so `delta` and `review` compare Kotlin.
The judge is the parser and lexer of `kotlin-compiler-embeddable` 2.3.20. The grader is
`calibration/oracles/lang-library/lp2-192`.

## Subjects

| Project | Pin |
|---|---|
| square/okio | `0ad572ba4029cafea4c29c9749337ee68e8c5ed6` |
| Kotlin/kotlinx.serialization | `99172ab9ff063e16466226bbeb9a5d00703bbf41` |
| InsertKoinIO/koin | `992804d6198c38d23115a558eb062ec73b66a948` |

## Fingerprint values

Every `.kt` file at the pin.

| Project | Files | Declarations | With a value | Token edits | Seen | Equal | No value after |
|---|---:|---:|---:|---:|---:|---:|---:|
| okio | 313 | 4,222 | 4,007 | 504 | 256 | 0 | 248 |
| kotlinx.serialization | 688 | 12,482 | 12,417 | 524 | 272 | 0 | 252 |
| koin | 505 | 7,549 | 7,512 | 506 | 278 | 0 | 228 |
| **Total** | **1,506** | **24,253** | **23,936** | **1,534** | **806** | **0** | **728** |

17,523 distinct signature and body pairs, and 0 pairs cover different compiler tokens, within
a file or across files and projects. The 317 declarations with no value read
`no-exact-node`. A token edit changes one name, number or operator of a declaration. The
sample is the first 600 declarations of each project by a digest of path, name and line.
An edit the lexer reads as no change is left out. After 728 edits the declaration has no
value, so they prove nothing either way.

## Delta entries

The sample is the newest 40 non-merge commits below each pin that touch a `.kt` file. Each
changed file is compared with its first parent, without rename detection.

| Project | Commits | Files | Entries | Wrong | Reformat | Changed declarations | Listed |
|---|---:|---:|---:|---:|---:|---:|---:|
| okio | 40 | 302 | 4,468 | 0 | 0 | 2,823 | 2,673 |
| kotlinx.serialization | 40 | 212 | 2,090 | 0 | 10 | 1,511 | 1,478 |
| koin | 40 | 117 | 2,071 | 0 | 0 | 1,826 | 1,823 |
| **Total** | **120** | **631** | **8,629** | **0** | **10** | **6,160** | **5,974 (0.970)** |

Marks: at least 5,000 values with no collision, 500 token edits, 100 commits, no wrong entry
and at least 0.90 of changed declarations listed.

## How the grader decides

A declaration is a class, object, function, secondary constructor, property (also a `val` or
`var` of a primary constructor), type alias or enum entry. It is changed when the other side
has none with its kind, name path and compiler tokens. An entry is wrong when the compiler
has no declaration of its name on its line, or finds its tokens, its enclosing headers, the
package and the imports equal on both sides. The `,` or `;` the parser keeps inside an enum
entry is not counted as a token of the entry.

A `Reformat` entry has equal tokens and headers with lines broken elsewhere. The row lets a
reformat read changed, so it is not counted as wrong.

## Limits

- 2,796 of the 8,629 entries are `changed` with no change in the declaration's own tokens.
  Its context changed: an import, the package or an enclosing header.
- 27 files are not compared, since the grammar reports a syntax error in a file the compiler
  accepts. okio lists 0.947 with them.
- The grammar hides `constructor`, `;`, `.`, unsigned suffixes and some comments. The reader
  reads exactly those where they stand. Any other byte in no leaf reads `untiled-bytes`.
  No declaration of the three projects does.
- The value check joins no declaration across commits, and no holdout was drawn.
