# LP2-19: the symbol address

`<path>#<key>[~<disambiguator>]`, spelled by `lang.FormatSymbolAddress`. The
disambiguator is the first 12 hex characters of the signature fingerprint, then
`.<n>` when several symbols of one key share that prefix. With no fingerprint a
symbol is bare, or reads the ordinal alone when several of its key have none.

## Corpus

The tracked Go, Python, TypeScript and JavaScript files of this repository at
030735418 that read complete. Addresses with a key, by form:

| Language | Files | Addresses | Bare | Fingerprint | Fingerprint and ordinal | Ordinal only | Files with an ordinal |
|---|---|---|---|---|---|---|---|
| Go | 5784 | 84670 | 31528 | 53140 | 2 | 0 | 1 |
| Python | 771 | 11253 | 2544 | 8450 | 63 | 196 | 52 |
| TypeScript | 64 | 238 | 104 | 134 | 0 | 0 | 0 |
| JavaScript | 56 | 548 | 96 | 452 | 0 | 0 | 0 |

An ordinal is the only part an insertion of a twin can renumber: 261 of 96709
addresses (0.27%). A bare address with no fingerprint also gains one when a
second symbol of its key with no fingerprint appears.

## Mutations

| Mutation | Files | Files where an existing address changed |
|---|---|---|
| Two blank lines prepended (files with `#!` left out) | 6416 | 0 |
| An unrelated function appended | 6675 | 0 |

The Python `<module>` symbol was left out of the second check.
`TestSymbolAddressUnderMutation` holds the same-file, other-file and
different-signature duplicate cases.

## Cost

A symbol with a fingerprint carries it even when its key is unique, so its
address changes when its signature changes. A bare form for unique keys would
change when a twin with another signature appeared.
