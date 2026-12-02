LX-54 count: PASS (N_all 25766, N_elig 17099, ratio 0.664, floor 0.20)

# LX-54 fingerprint fact for Go symbols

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
