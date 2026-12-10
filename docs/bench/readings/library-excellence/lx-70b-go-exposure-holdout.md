# LX-70b · A3 Go exposure holdout

**Campaign A3 passed** with **563 admitted file/provider-package importing pairs**,
above the fixed F113-R7 floor of **300**, with **zero different name sets**.
The reader admitted 573 of 594 raw pairs (96.46%). All 21 refusals had the
cause `alias-identifier-outside-selector`. No native arm could grade 10
admitted pairs from sqlc, so those pairs counted as neither agreement nor
difference. Sqlc supplied four graded pairs. The first native preflight was
INCONCLUSIVE at 69 pairs before F118 widened the cohort. In widened setup,
Go 1.26.0 rejected the syft module's Go version before fetching, and a later
Go 1.27.4 cache fetch was interrupted. Neither attempt ran a native arm or
the product. The ten reused native arms predate the F121-R5 cache guard.

| Subject | Raw pairs | Admitted | Refused | Native preflight supply | Graded admitted | Admitted without native truth | Different name sets |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| gopass | 65 | 64 | 1 | 65 | 64 | 0 | 0 |
| sqlc | 14 | 14 | 0 | 4 | 4 | 10 | 0 |
| syft | 440 | 420 | 20 | 440 | 420 | 0 | 0 |
| kwok | 75 | 75 | 0 | 75 | 75 | 0 | 0 |
| **Pooled** | **594** | **573** | **21** | **584** | **563** | **10** | **0** |

The independent operator ran one product process on the four-subject cohort
using LAND-173 commit `6f16c7fcdf6c3d47c264e25e6cb4bf48951d8f0d` and
tree `e23c4fd25d8038bd582727cc384134abae3da3e0`. The operator graded the
result once without a retry. Each graded name set matched every usable
native arm and variant. All 563 graded pairs appeared in the published
exposure. The 584 native preflight pairs measure supply before product
admission. F113-R7 sets a graded-pair floor and zero-difference bar, with
admission reported separately.

The [initial native preflight](lx-70b-go-exposure-native-preflight.md)
and [widened native preflight](lx-70b-go-exposure-a3-preflight.md) record
the supply and setup history. The [development reading](lx-70b-needs-go-exposure.md)
records the separate development results.

The [original public source manifest](../../../../calibration/oracles/lang-library/lx70b-holdout/_reference/testdata/lx70b-holdout-public/PUBLIC-SOURCES.sha256)
has SHA-256 `10b69a3f03bba5446f57437eef60b6808541f6cf8ffa2e8d6e59f95916890935`.
The [A3 public source manifest](../../../../calibration/oracles/lang-library/lx70b-holdout/_reference/testdata/f126-a3-public/PUBLIC-SHA256.txt)
has SHA-256 `1fd95b1bc81287ed0612b3658ff9b5b9dc2063cadadbce9939a8cb60322989dd`.
The two directories preserve the reviewed source and synthetic controls.
