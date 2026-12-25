LP2-146 verdict: PASS

# CUE check and signatures against the cue tool

`fathom-lang check` and the CUE signatures were compared with `cue` v0.17.1.
The verdict of the tool is `cue fmt` on a lone copy of the file. It fails on parse errors only.
The labels come from the parser of CUE v0.17.1.
Every `.cue` file of each repository was taken, with no sampling.

| Repository | Commit |
|---|---|
| holos-run/holos | 8cdb6911f666e51f02f1103ae04d9ac3aba3b764 |
| linktimecloud/kubernetes-data-platform | f3a153aaad516f8b57db47ed340ee9e3a1a7b9ac |
| buildsec/frsca | ad834b166f43a965d79ed449e807d34173f3285b |

All three are Apache-2.0. No earlier CUE reading used them.

## Counts

| Measure | Count | Bar |
|---|---|---|
| `.cue` files | 744 | |
| Skipped by the library as generated, so not read | 386 | counted apart |
| Files the tool cannot judge alone | 0 | counted apart |
| Invalid as found, both read not clean | 2 | |
| Valid files read | 356 | |
| Valid files read not clean | 0 | 0 |
| Seeded broken files | 353 | at least 300 |
| Seeded broken files read not clean | 353 | at least 0.95 |
| Field signatures equal to the parser label | 19747 | all |
| Field signatures that differ | 0 | 0 |
| Fields with no signature, quoted label that is no identifier | 626 | |
| `module` fields with no signature, by design (LP2-145) | 3 | |

Seeds read not clean by kind: brace 83, colon 89, operator 88, string 93.
Three valid files had no edit that `cue fmt` refused.

## Limits

- The 386 skipped files get `checked: false`, `clean: false` and the reason `needs-tree-context`.
  They carry no syntax error. The reason names the tree, though the cause is the generated skip.
  This reading does not count them as valid files read not clean.
- The library links `cuelang.org/go` v0.16.1 and the tool is v0.17.1. No difference in verdict or label was seen.
- The corpus answers are recorded as totals per repository. The test reads the hand-written cases again, not the corpus.
- No file was read as `timoni`, so this says nothing about that dialect.

## Run

`python3 -I calibration/oracles/lang-library/lp2-146/record.py CUE FATHOM_LANG LABELS SCRATCH`
