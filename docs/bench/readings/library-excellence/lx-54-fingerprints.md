LX-54 verdict: MISS (B2 reformat pool 16 of a 300-symbol minimum; B7 sealed move pool absent from the repository)

# LX-54 fingerprint fact for Go symbols

The Go exact core is built and seven of nine bars pass. B2 and B7 cannot
reach their minimum samples with what is pinned in the repository, so the
reading is MISS and the plan row stays open. No holdout was run; one is owed.

## Count before build

Taken before any product code, under ruling D5 (first recommendation): N_elig
is counted from the go/ast shape with no tokenizer. Rule 7's zero-token case
cannot occur for Go, so no token rule changes Go eligibility.

Subject: the Go entry of `calibration/corpus.yaml`, every `.go` file of each
pin (1391 files, none skipped by the door's gates).

| Pin | Ref | Commit read | N_all | N_elig |
|---|---|---|---:|---:|
| spf13/cobra | v1.9.1 | 40b5bc1437a564fc795d388b23835e84f54cd1d1 | 775 + embedded | 668 |
| cli/cli | v2.69.0 | 45ffa3c668f7105e92089220d42aa64c9acbd11c | 9107 + embedded | 5570 |
| prometheus/prometheus | v3.9.1 | 9ec59baffb547e24f1468a53eb82901e58feabd8 | 15692 + embedded | 10861 |

The corpus records the tag object for cobra and prometheus
(`a655097f…`, `64088ce2…`); the commit read is the tag's target.

N_all is the symbols the Go reader emits through the `pkg/lang` door
(`lang.New`, `Reader.Extract` per file). Each symbol is matched to its go/ast
declaration by line and bare name; 192 symbols matched no named declaration,
and all 192 are `GoField` symbols of embedded fields, which are ineligible
fields under rule 8. They are added to the field row below.

| Kind | N_all | N_elig | Ineligible reason |
|---|---:|---:|---|
| func | 7008 | 7008 | |
| method | 5537 | 5537 | |
| type | 2285 | 2285 | |
| var | 825 | 820 | 5 share a spec with another name |
| const | 1583 | 1449 | 134 implicit repetition (no own values) |
| field | 8528 | 0 | 8528 field symbols (D2), 192 of them embedded |
| **with fields** | **25766** | **17099** | ratio 0.664 |
| without fields | 17238 | 17099 | ratio 0.992 |

Floor: N_all 25766 is at least 200 and N_elig / N_all 0.664 is at least 0.20.
The count passes, so the Go reader is built.

Tool: a scratch counter outside the repository tree that imports `pkg/lang`
from this checkout; not committed.

## B2 pool registration (before grading)

Plain `gofmt` from the pinned toolchain (go1.27.3) changes none of the
1391 files of the three corpus pins, so the B2 pool is empty there. Under the
program's rule 5 the minimum (300 symbols) stays and the pool is enlarged
only with Go cohorts already pinned in the repository, registered here before
grading: the four Go subjects of `calibration/bench.d`, at their pinned
commits.

| Cohort | Commit |
|---|---|
| go-chi/chi | 9f8adb1aabaa8a91180a821111d3f8e668d1c0bf |
| gotenberg/gotenberg | 764c7f2c256af9100787d40d2306c2bd0d7b2990 |
| stretchr/testify | 87a7b9d57689f6579db2da795ab8deeab29cb724 |
| urfave/cli | 89ad11673146784b702fb14ce1e29f2b864e51c2 |

If gofmt changes too few of their symbols, B2 reads MISS on its minimum.

## Bars

Every bar was graded through the public door (`lang.New`, `Reader.Extract`)
at the lane's product commit, by a scratch harness outside the repository
tree that is not committed. Seeds are fixed (54). Toolchain go1.27.3.

| Bar | Minimum | Sample | Result | Verdict |
|---|---:|---:|---|---|
| B1 (a) prefix-free | 200 pairs | 200 pairs | 200/200 differ | PASS |
| B1 (b) random streams | 2000 pairs | 2000 streams, every pair | 0 collisions | PASS |
| B1 (c) scanned twice | 500 streams | 500 | 500/500 equal | PASS |
| B2 reformat (plain gofmt) | 300 symbols | 16 symbols | 16/16 equal | MISS (minimum) |
| B3 mutation M1 | 300 mutants | 1000 | 1000/1000 change their region's value; stream-equal 0 (0.00%) | PASS |
| B4 two declarations on one line | 50 fixtures | 50 | 50/50 | PASS |
| B5 `//line` directives | 200 symbols | 491 in 10 files, 200 insertions | 491/491 equal after insertion and removal | PASS |
| B6 block comments | 300 symbols | 300 symbols, 48076 insertions | 48076/48076 equal | PASS |
| B7 positions | 30 symbols | 0 | pool absent | MISS (pool) |
| B8 scip-go oracle | 300 symbols | 584 | lines 584/584, text 584/584 | PASS |
| B9 coverage | N_all 200, ratio 0.20 | 25766 | ratio 0.664 | PASS |

- B1 (a) and (b) are `TestGoFingerprintEncodingIsPrefixFree`
  (`internal/extractor`): 100 lengths, each giving two pairs whose unprefixed
  concatenations are equal (text split across tokens, and kind against text),
  and 2000 seeded random streams compared against every other one. B1 (c)
  takes 500 seeded function bodies from the corpus, writes each twice into
  one file at different offsets, and requires both values equal to each
  other and to the corpus value.
- B2: plain `gofmt` (no `-s`) changes no file of the three corpus pins and one
  file of the four registered cohorts (16 symbols with values, all equal).
  The bar's minimum of 300 cannot be reached from what is pinned: Go corpora
  are kept gofmt-clean. Supplementary, not graded:
  `TestGoFingerprintNormalization` covers re-indentation, comments and
  explicit separators.
- B3: 1000 seeded mutants, one per symbol, in a seeded choice of the
  signature or body region: 908 identifiers, 68 strings, 24 integers. No
  mutant failed to parse. Every mutant changes the region's token stream and
  its value.
- B4 is `TestGoFingerprintB4TwoDeclarationsOnOneLine`: 10 shapes (funcs,
  vars, consts, types, structs, methods, func literals, mixed) times five
  edits, each editing one of the two declarations.
- B5: 10 seeded files with at least 20 symbols with values, 20
  `//line generated_N.go:L` lines each at seeded line starts outside any
  multi-line token. Reported lines moved for 464 of 491 symbols, so the
  directives took effect; no value moved.
- B6: 300 seeded symbols; `/*c*/` inserted after every token of the node but
  the last, one insertion per read. A first run read 48071/48076: the five
  misses were harness construction errors, an insertion directly after a `/`
  operator forming `//`, a line comment. Those five insertions are spaced
  (` /*c*/`) and the rerun reads 48076/48076. No door read passed its
  deadline.
- B7 needs the 200-pair move pool sealed under T21-R5. It is not in the
  repository, and this lane may not open a sealed path, so the sample is 0
  and the bar fails on its minimum. Position independence is covered,
  ungraded, by B1 (c) (equal values at different offsets) and B5.
- B8: scip-go v0.2.7 (`calibration/oracles/scip-go`) over cobra at
  40b5bc14. A symbol is graded when exactly one scip definition has its bare
  name on its name line and carries an `enclosing_range`; 584 of cobra's
  symbols with a node qualify. The node's start and end lines equal the
  enclosing range's, and the node text begins with `func` for a function or
  method and with the declared name otherwise. Lines only, as the bar says.

## Decisions applied

D1 to D5 are ruled as their first recommendation:

- D1: the defined name stays in the signature; a rename changes it.
- D2: a type's body covers its whole type expression; field symbols carry
  `fingerprint_withheld: field` and no value.
- D3: LX-54 pairs nothing; a move or rename reads as removed plus added.
- D4: unkeyed SHA-256; the leakage class is stated on `lang.Symbol`.
- D5: N_elig is counted from the go/ast shape.

## Trust boundary as built

- Values are computed only on the door (`ExtractFingerprints`), never on
  `core.SymbolNode`, the store or the index.
- `node` is a `SourceRange` from `core.NewSourceIndex` over the raw bytes,
  built from byte offsets, never from line numbers. B5 was graded before the
  audit fix that makes Go `Symbol.Line` physical under `//line` reached this
  branch, so its "reported Line moved" count reads the old behavior; after
  the merge `Symbol.Line` and `node` lines agree and R3 no longer applies to
  Go. The values do not depend on that fix.
- Only the Go dialect carries values in this bundle. Every other dialect's
  symbols omit the four fields, which reads unknown, not withheld.
