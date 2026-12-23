# LP2-21: resolve a symbol address

`fathom-lang resolve` gives the current span of an LP2-19 address or refuses it
as not-found, ambiguous, stale or unread. This reading covers Go, Python,
TypeScript, Java and Rust. The expected fingerprint is compared for Go and
Python only, the two of the five whose fingerprint capability reads proven.

## Mutations

The tracked files of this repository at 06414e06a that read complete with no syntax
error. The oracle is the symbol's line in the unchanged file, moved by the
lines put above it. The whole-file module symbol stays on line 1. The blank
line mutation leaves out files that start with `#!`.

| Language | Mutation | Asked | Found | Ambiguous | Unread | Wrong span |
|---|---|---|---|---|---|---|
| Go | Two blank lines above | 86463 | 86461 | 2 | 0 | 0 |
| Go | Unrelated declaration below | 86463 | 86461 | 2 | 0 | 0 |
| Go | A second copy below | 86463 | 28557 | 57632 | 274 | 0 |
| Python | Two blank lines above | 7403 | 7176 | 217 | 10 | 0 |
| Python | Unrelated declaration below | 11375 | 11099 | 266 | 10 | 0 |
| Python | A second copy below | 11375 | 770 | 10595 | 10 | 0 |
| TypeScript | Two blank lines above | 286 | 286 | 0 | 0 | 0 |
| TypeScript | Unrelated declaration below | 286 | 286 | 0 | 0 | 0 |
| TypeScript | A second copy below | 286 | 66 | 220 | 0 | 0 |
| Java | Two blank lines above | 514 | 508 | 6 | 0 | 0 |
| Java | Unrelated declaration below | 514 | 508 | 6 | 0 | 0 |
| Java | A second copy below | 514 | 0 | 514 | 0 | 0 |
| Rust | Two blank lines above | 249 | 223 | 26 | 0 | 0 |
| Rust | Unrelated declaration below | 249 | 223 | 26 | 0 | 0 |
| Rust | A second copy below | 249 | 0 | 249 | 0 | 0 |

The mutations were asked with no fingerprint, so every address with an ordinal
is ambiguous. So is a bare address whose key has another symbol. Seven Python
symbols here have no fingerprint and share their key with one that has.
`TestResolveMutationCorpus` runs the LP2-19 cases through the
verb, with and without a fingerprint.

## Stale preconditions

Every function body with a fingerprint was edited, then asked for with its old
fingerprint.

| Language | Asked | Refused as stale | Share |
|---|---|---|---|
| Go | 37677 | 37677 | 1.000 |
| Python | 6127 | 6127 | 1.000 |

## Formatting-only history

A commit counts when every changed source file of the five languages differs
in white space alone. The oracle for the span is its text with the white space
taken out. This repository has six such commits: 7ac02b4ef, 0637ab558,
ef6234696, f4ba713ec, 82a3a3133 and 45953ed38. All of them change Go files.

| Language | Files | Symbols | Same address and text | Ambiguous | Wrong span |
|---|---|---|---|---|---|
| Go | 8 | 182 | 182 | 0 | 0 |

`TestResolveAddressOnFormattingOnlyHistory` replays four of the files offline.

## Not proven

- Python, TypeScript, Java and Rust have no formatting-only commit here, so
  the history bar is read for Go alone.
- The TypeScript, Java and Rust files are few and mostly fixtures.
- Java overloads and other twins with no fingerprint stay ambiguous. A
  formatting-only commit does not make them resolvable.

## Rerun

`FATHOM_LP221_REPO` names a clean clone and `FATHOM_LP221_COMMITS` lists the
commits. Then `go test ./pkg/lang/view -run TestResolveCorpusReading -v`.
